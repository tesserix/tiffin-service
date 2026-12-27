package chat_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tesserix/tiffin-service/api/internal/chat"
	"github.com/tesserix/tiffin-service/api/internal/testdb"
)

type fx struct {
	svc          *chat.Service
	pool         *pgxpool.Pool
	asha, ravi   string
	owner        string
	ashaT, raviT string
}

func setup(t *testing.T) fx {
	t.Helper()
	pool := testdb.New(t)
	ctx := context.Background()
	user := func(email, name string) string {
		var id string
		if err := pool.QueryRow(ctx, `insert into users (email, name) values ($1,$2) returning id::text`, email, name).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	f := fx{svc: chat.NewService(pool), pool: pool, asha: user("asha@x.com", "Asha Kapoor"), ravi: user("ravi@x.com", "Ravi Menon"), owner: user("chef@x.com", "Chef")}
	var err error
	if f.ashaT, err = f.thread(ctx, f.asha); err != nil {
		t.Fatal(err)
	}
	if f.raviT, err = f.thread(ctx, f.ravi); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f fx) thread(ctx context.Context, user string) (string, error) {
	th, err := f.svc.ThreadFor(ctx, user)
	return th.ID, err
}

func mid(n int) string { return fmt.Sprintf("client-msg-%04d", n) }

func TestEachCustomerGetsOneStableThread(t *testing.T) {
	f := setup(t)
	again, _ := f.thread(context.Background(), f.asha)
	if again != f.ashaT || f.ashaT == f.raviT {
		t.Fatalf("threads: asha %s then %s, ravi %s", f.ashaT, again, f.raviT)
	}
}

func TestRetryWithTheSameClientIDStoresOnce(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	a, dupA, err := f.svc.Send(ctx, f.ashaT, f.asha, chat.Customer, mid(1), "Can I still order for today?")
	if err != nil || dupA {
		t.Fatalf("first send: %v dup=%v", err, dupA)
	}
	b, dupB, err := f.svc.Send(ctx, f.ashaT, f.asha, chat.Customer, mid(1), "Can I still order for today?")
	if err != nil || !dupB || b.Seq != a.Seq || b.ID != a.ID {
		t.Fatalf("retry: %+v dup=%v err=%v, want the original", b, dupB, err)
	}
	if _, _, err := f.svc.Send(ctx, f.ashaT, f.asha, chat.Customer, mid(1), "something else"); !errors.Is(err, chat.ErrConflict) {
		t.Fatalf("same id, different text: err = %v, want ErrConflict", err)
	}
	ms, _ := f.svc.Messages(ctx, f.ashaT, 0, 0)
	if len(ms) != 1 {
		t.Fatalf("stored %d messages, want 1", len(ms))
	}
}

func TestConcurrentRetriesStoreOnce(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	var wg sync.WaitGroup
	for range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, _, err := f.svc.Send(ctx, f.ashaT, f.asha, chat.Customer, mid(7), "double tap"); err != nil {
				t.Errorf("send: %v", err)
			}
		}()
	}
	wg.Wait()
	ms, _ := f.svc.Messages(ctx, f.ashaT, 0, 0)
	if len(ms) != 1 {
		t.Fatalf("stored %d, want 1", len(ms))
	}
}

func TestACustomerCanOnlyWriteToTheirOwnThread(t *testing.T) {
	f := setup(t)
	if _, _, err := f.svc.Send(context.Background(), f.ashaT, f.ravi, chat.Customer, mid(1), "hi"); !errors.Is(err, chat.ErrNotFound) {
		t.Fatalf("ravi into asha's thread: err = %v, want ErrNotFound", err)
	}
	if _, _, err := f.svc.Send(context.Background(), "00000000-0000-0000-0000-000000000000", f.owner, chat.Owner, mid(1), "hi"); !errors.Is(err, chat.ErrNotFound) {
		t.Fatalf("unknown thread: err = %v", err)
	}
}

func TestMessageValidation(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	cases := map[string]struct{ id, body string }{
		"empty":       {mid(1), ""},
		"blank":       {mid(2), "   \n "},
		"too long":    {mid(3), strings.Repeat("x", chat.MaxBody+1)},
		"short id":    {"abc", "hello"},
		"overlong id": {strings.Repeat("a", 65), "hello"},
	}
	for name, c := range cases {
		if _, _, err := f.svc.Send(ctx, f.ashaT, f.asha, chat.Customer, c.id, c.body); !errors.Is(err, chat.ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
	m, _, err := f.svc.Send(ctx, f.ashaT, f.asha, chat.Customer, mid(9), strings.Repeat("é", chat.MaxBody))
	if err != nil || len([]rune(m.Body)) != chat.MaxBody {
		t.Fatalf("2000 multi-byte characters should fit: %v", err)
	}
}

func TestMessagesAreOrderedAndCursorSkipsSeen(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	for i, who := range []string{chat.Customer, chat.Owner, chat.Customer} {
		sender := f.asha
		if who == chat.Owner {
			sender = f.owner
			if err := f.svc.Transition(ctx, f.ashaT, f.owner, 1, true); err != nil {
				t.Fatal(err)
			}
		}
		if _, _, err := f.svc.Send(ctx, f.ashaT, sender, who, mid(i+1), fmt.Sprintf("m%d", i+1)); err != nil {
			t.Fatal(err)
		}
	}
	all, _ := f.svc.Messages(ctx, f.ashaT, 0, 0)
	if len(all) != 3 || all[0].Body != "m1" || all[1].From != chat.Owner || all[2].Body != "m3" {
		t.Fatalf("all = %+v", all)
	}
	rest, _ := f.svc.Messages(ctx, f.ashaT, all[0].Seq, 0)
	if len(rest) != 2 || rest[0].Body != "m2" {
		t.Fatalf("after first = %+v", rest)
	}
	if other, _ := f.svc.Messages(ctx, f.raviT, 0, 0); len(other) != 0 {
		t.Fatalf("ravi sees %d of asha's messages", len(other))
	}
}

func TestLongPollWakesOnANewMessageAndTimesOutEmpty(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	start := time.Now()
	if ms, err := f.svc.Messages(ctx, f.ashaT, 0, 150*time.Millisecond); err != nil || len(ms) != 0 || time.Since(start) < 140*time.Millisecond {
		t.Fatalf("empty poll: %v %v after %v", ms, err, time.Since(start))
	}
	_, _, _ = f.svc.Send(ctx, f.ashaT, f.asha, chat.Customer, mid(0), "hi")
	if err := f.svc.Transition(ctx, f.ashaT, f.owner, 1, true); err != nil {
		t.Fatal(err)
	}
	got := make(chan []chat.Message, 1)
	go func() {
		ms, _ := f.svc.Messages(ctx, f.ashaT, 1, 5*time.Second)
		got <- ms
	}()
	time.Sleep(100 * time.Millisecond)
	if _, _, err := f.svc.Send(ctx, f.ashaT, f.owner, chat.Owner, mid(1), "Yes, we can fit one more"); err != nil {
		t.Fatal(err)
	}
	select {
	case ms := <-got:
		if len(ms) != 1 || ms[0].Body != "Yes, we can fit one more" {
			t.Fatalf("woke with %+v", ms)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the waiting reader was not woken by the new message")
	}
}

func TestLongPollStopsWhenTheClientGoesAway(t *testing.T) {
	f := setup(t)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, err := f.svc.Messages(ctx, f.ashaT, 0, 5*time.Second); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want the context error", err)
	}
}

func TestUnreadCountsAndMarkReadNeverMovesBackwards(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	_, _, _ = f.svc.Send(ctx, f.ashaT, f.asha, chat.Customer, mid(0), "hi")
	if err := f.svc.Transition(ctx, f.ashaT, f.owner, 1, true); err != nil {
		t.Fatal(err)
	}
	_ = f.svc.MarkRead(ctx, f.ashaT, chat.Owner, 1)
	var last chat.Message
	for i := 1; i <= 3; i++ {
		last, _, _ = f.svc.Send(ctx, f.ashaT, f.owner, chat.Owner, mid(i), fmt.Sprintf("reply %d", i))
	}
	_, _, _ = f.svc.Send(ctx, f.ashaT, f.asha, chat.Customer, mid(9), "thanks")
	if n, _ := f.svc.Unread(ctx, f.ashaT, chat.Customer); n != 3 {
		t.Fatalf("customer unread = %d, want 3", n)
	}
	if n, _ := f.svc.Unread(ctx, f.ashaT, chat.Owner); n != 1 {
		t.Fatalf("owner unread = %d, want 1", n)
	}
	_ = f.svc.MarkRead(ctx, f.ashaT, chat.Customer, last.Seq)
	_ = f.svc.MarkRead(ctx, f.ashaT, chat.Customer, 1)
	if n, _ := f.svc.Unread(ctx, f.ashaT, chat.Customer); n != 0 {
		t.Fatalf("after read = %d, want 0", n)
	}
	_ = f.svc.MarkRead(ctx, f.ashaT, chat.Customer, 1<<40)
	_, _, _ = f.svc.Send(ctx, f.ashaT, f.owner, chat.Owner, mid(10), "new one")
	if n, _ := f.svc.Unread(ctx, f.ashaT, chat.Customer); n != 1 {
		t.Fatalf("reading past the end must not hide a later message: unread = %d", n)
	}
	if err := f.svc.MarkRead(ctx, "00000000-0000-0000-0000-000000000000", chat.Owner, 1); !errors.Is(err, chat.ErrNotFound) {
		t.Fatalf("unknown thread: %v", err)
	}
}

func TestSendingIsRateLimited(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	for i := 0; i < chat.RatePerMin; i++ {
		if _, _, err := f.svc.Send(ctx, f.ashaT, f.asha, chat.Customer, mid(i), "spam"); err != nil {
			t.Fatalf("message %d: %v", i, err)
		}
	}
	if _, _, err := f.svc.Send(ctx, f.ashaT, f.asha, chat.Customer, mid(999), "one more"); !errors.Is(err, chat.ErrRateLimited) {
		t.Fatalf("err = %v, want ErrRateLimited", err)
	}
	if _, dup, err := f.svc.Send(ctx, f.ashaT, f.asha, chat.Customer, mid(3), "spam"); err != nil || !dup {
		t.Fatalf("a retry of an accepted message is not new traffic: dup=%v err=%v", dup, err)
	}
	if _, _, err := f.svc.Send(ctx, f.raviT, f.ravi, chat.Customer, mid(1), "hi"); err != nil {
		t.Fatalf("another customer is unaffected: %v", err)
	}
}

func TestOwnerInboxListsThreadsFirstComeFirstServedWithUnreadAndWaits(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	if in, _ := f.svc.Inbox(ctx, 0, 0); len(in.Threads) != 0 {
		t.Fatalf("a thread with no messages should not appear: %+v", in.Threads)
	}
	_, _, _ = f.svc.Send(ctx, f.ashaT, f.asha, chat.Customer, mid(1), "first from asha")
	_, _, _ = f.svc.Send(ctx, f.raviT, f.ravi, chat.Customer, mid(1), "then ravi")
	in, err := f.svc.Inbox(ctx, 0, 0)
	if err != nil || len(in.Threads) != 2 || in.Threads[0].UserID != f.asha || in.Threads[0].Unread != 1 || in.Threads[0].Preview != "first from asha" {
		t.Fatalf("inbox = %+v, %v", in, err)
	}
	same, _ := f.svc.Inbox(ctx, in.Token, 100*time.Millisecond)
	if same.Token != in.Token {
		t.Fatalf("token changed without activity")
	}
	woke := make(chan chat.Inbox, 1)
	go func() {
		v, _ := f.svc.Inbox(ctx, in.Token, 5*time.Second)
		woke <- v
	}()
	time.Sleep(100 * time.Millisecond)
	_ = f.svc.MarkRead(ctx, f.raviT, chat.Owner, 1<<40)
	select {
	case v := <-woke:
		if v.Token == in.Token || v.Threads[1].Unread != 0 {
			t.Fatalf("woken inbox = %+v", v)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("inbox waiter was not woken by mark-read")
	}
}

func TestCompetingAgentsAndReopenedThread(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	send := func(n int) chat.Message {
		m, _, err := f.svc.Send(ctx, f.ashaT, f.asha, chat.Customer, mid(n), "Question")
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	old := send(1)
	var second string
	if err := f.pool.QueryRow(ctx, `insert into users(email) values ('second@example.test') returning id`).Scan(&second); err != nil {
		t.Fatal(err)
	}
	results := make(chan string, 2)
	for _, agent := range []string{second, f.owner} {
		go func() {
			err := f.svc.Transition(ctx, f.ashaT, agent, old.Seq, true)
			if err != nil {
				if !errors.Is(err, chat.ErrQueue) {
					t.Error(err)
				}
				results <- ""
				return
			}
			results <- agent
		}()
	}
	a, b := <-results, <-results
	if (a == "") == (b == "") {
		t.Fatal("expected one winner")
	}
	winner := a + b
	loser := second
	if winner == second {
		loser = f.owner
	}
	if _, _, err := f.svc.Send(ctx, f.ashaT, loser, chat.Owner, mid(2), "wrong agent"); !errors.Is(err, chat.ErrQueue) {
		t.Fatal(err)
	}
	if err := f.svc.Transition(ctx, f.ashaT, loser, old.Seq, false); !errors.Is(err, chat.ErrQueue) {
		t.Fatal(err)
	}
	if err := f.svc.Transition(ctx, f.ashaT, winner, old.Seq, false); err != nil {
		t.Fatal(err)
	}
	if m := send(1); m.ID != old.ID {
		t.Fatal("retry duplicated the closed request")
	}
	if feed, err := f.svc.Feed(ctx, f.asha, false); err != nil || feed.State != "ended" {
		t.Fatal(feed, err)
	}
	current := send(3)
	if err := f.svc.Transition(ctx, f.ashaT, winner, current.Seq, true); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Transition(ctx, f.ashaT, winner, old.Seq, false); !errors.Is(err, chat.ErrQueue) {
		t.Fatal("stale end accepted")
	}
	ms, err := f.svc.Messages(ctx, f.ashaT, 0, 0)
	if err != nil || len(ms) != 2 || ms[0].ID != old.ID || ms[1].ID != current.ID {
		t.Fatal(ms, err)
	}
}

func TestOnlyUnansweredKitchenMessagesExpire(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	send := func(i int, role, user string) chat.Message {
		m, _, err := f.svc.Send(ctx, f.ashaT, user, role, mid(i), "hello")
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	state := func(at time.Time, want string) {
		if err := f.svc.Expire(ctx, at); err != nil {
			t.Fatal(err)
		}
		feed, err := f.svc.Feed(ctx, f.asha, false)
		if err != nil || feed.State != want {
			t.Fatalf("got %s want %s: %v", feed.State, want, err)
		}
	}
	first := send(1, chat.Customer, f.asha)
	state(first.CreatedAt.Add(time.Hour), "waiting")
	if err := f.svc.Transition(ctx, f.ashaT, f.owner, first.Seq, true); err != nil {
		t.Fatal(err)
	}
	state(first.CreatedAt.Add(time.Hour), "active")
	send(2, chat.Owner, f.owner)
	reply := send(3, chat.Customer, f.asha)
	state(reply.CreatedAt.Add(time.Hour), "active")
	question := send(4, chat.Owner, f.owner)
	send(5, chat.Owner, f.owner)
	state(question.CreatedAt.Add(30*time.Minute-time.Microsecond), "active")
	state(question.CreatedAt.Add(30*time.Minute), "ended")
	state(question.CreatedAt.Add(time.Hour), "ended")
	send(6, chat.Customer, f.asha)
	state(question.CreatedAt.Add(time.Hour), "waiting")
	ms, err := f.svc.Messages(ctx, f.ashaT, 0, 0)
	if err != nil || len(ms) != 6 {
		t.Fatal(ms, err)
	}
}

func TestDeliveryReceiptIsSeparateFromRead(t *testing.T) {
	f := setup(t)
	ctx := t.Context()
	m, _, err := f.svc.Send(ctx, f.ashaT, f.asha, chat.Customer, mid(1), "hello")
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.MarkDelivered(ctx, f.ashaT, chat.Owner, m.Seq+100); err != nil {
		t.Fatal(err)
	}
	receipt, err := f.svc.PeerReceipt(ctx, f.ashaT, chat.Customer)
	if err != nil || receipt.Delivered != m.Seq || receipt.Read != 0 {
		t.Fatalf("incorrect receipt %+v %v", receipt, err)
	}
	if err := f.svc.MarkRead(ctx, f.ashaT, chat.Owner, m.Seq); err != nil {
		t.Fatal(err)
	}
	receipt, err = f.svc.PeerReceipt(ctx, f.ashaT, chat.Customer)
	if err != nil || receipt.Read != m.Seq {
		t.Fatal("missing read receipt")
	}
}
