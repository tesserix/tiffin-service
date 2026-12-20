// Package chat is one private thread per customer between that customer and the kitchen team.
package chat

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	Customer = "customer"
	Owner    = "owner"

	MaxBody     = 2000
	MaxWait     = 25 * time.Second
	PageSize    = 100
	RatePerMin  = 30
	idMin, idMx = 8, 64
)

var (
	ErrInvalid     = errors.New("invalid message")
	ErrNotFound    = errors.New("thread not found")
	ErrConflict    = errors.New("that message id was already used for different text")
	ErrRateLimited = errors.New("too many messages, slow down")
)

type Message struct {
	Seq       int64     `json:"seq"`
	ID        string    `json:"id"`
	From      string    `json:"from"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
}

type Thread struct {
	ID     string `json:"id"`
	Unread int    `json:"unread"`
}

type Service struct {
	pool *pgxpool.Pool
	hub  *hub
}

func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool, hub: newHub()} }

func threadKey(id string) string { return "thread:" + id }

const inboxKey = "inbox"

// ThreadFor returns the customer's own thread, creating it on first use.
func (s *Service) ThreadFor(ctx context.Context, userID string) (Thread, error) {
	var id string
	err := s.pool.QueryRow(ctx, `insert into chat_threads (user_id) values ($1::uuid)
		on conflict (user_id) do update set user_id = excluded.user_id returning id::text`, userID).Scan(&id)
	if err != nil {
		return Thread{}, fmt.Errorf("get thread: %w", err)
	}
	n, err := s.Unread(ctx, id, Customer)
	return Thread{ID: id, Unread: n}, err
}

func (s *Service) Unread(ctx context.Context, threadID, role string) (int, error) {
	other, col := Owner, "customer_read_seq"
	if role == Owner {
		other, col = Customer, "owner_read_seq"
	}
	var n int
	err := s.pool.QueryRow(ctx, `select count(*)::int from chat_messages m join chat_threads t on t.id = m.thread_id
		where t.id::text = $1 and m.sender_role = $2 and m.seq > t.`+col, threadID, other).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count unread: %w", err)
	}
	return n, nil
}

func validBody(b string) (string, error) {
	b = strings.TrimSpace(b)
	if b == "" || utf8.RuneCountInString(b) > MaxBody {
		return "", fmt.Errorf("%w: write 1 to %d characters", ErrInvalid, MaxBody)
	}
	return b, nil
}

// Send stores a message once per (thread, sender, clientMsgID): a retry returns the original and dup=true.
func (s *Service) Send(ctx context.Context, threadID, senderID, role, clientMsgID, body string) (Message, bool, error) {
	body, err := validBody(body)
	if err != nil {
		return Message{}, false, err
	}
	if n := len(clientMsgID); n < idMin || n > idMx {
		return Message{}, false, fmt.Errorf("%w: client_msg_id must be %d-%d characters", ErrInvalid, idMin, idMx)
	}
	var m Message
	dup := false
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var ownerID, agent string
		err := tx.QueryRow(ctx, `select user_id::text, coalesce(agent::text,'') from chat_threads where id::text = $1 for update`, threadID).Scan(&ownerID, &agent)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("lock thread: %w", err)
		}
		if role == Customer && ownerID != senderID {
			return ErrNotFound
		}

		err = tx.QueryRow(ctx, `select seq, id::text, sender_role, body, created_at from chat_messages
			where thread_id = $1 and sender_id = $2 and client_msg_id = $3`, threadID, senderID, clientMsgID).
			Scan(&m.Seq, &m.ID, &m.From, &m.Body, &m.CreatedAt)
		if err == nil {
			if m.Body != body {
				return ErrConflict
			}
			dup = true
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("find prior message: %w", err)
		}
		if role == Owner && agent != senderID {
			return ErrQueue
		}
		var recent int
		if err := tx.QueryRow(ctx, `select count(*)::int from chat_messages where sender_id = $1 and created_at > now() - interval '1 minute'`, senderID).Scan(&recent); err != nil {
			return fmt.Errorf("count recent: %w", err)
		}
		if recent >= RatePerMin {
			return ErrRateLimited
		}
		err = tx.QueryRow(ctx, `insert into chat_messages (thread_id, sender_role, sender_id, body, client_msg_id)
			values ($1::uuid, $2, $3::uuid, $4, $5) returning seq, id::text, sender_role, body, created_at`,
			threadID, role, senderID, body, clientMsgID).Scan(&m.Seq, &m.ID, &m.From, &m.Body, &m.CreatedAt)
		if err != nil {
			return fmt.Errorf("insert message: %w", err)
		}
		_, err = tx.Exec(ctx, `update chat_threads set last_seq = $2,
 ticket=case when state in ('idle','ended') then $2 else ticket end,
 state=case when state in ('idle','ended') then 'waiting' else state end where id::text = $1`, threadID, m.Seq)
		return err
	})
	if err != nil {
		return Message{}, false, err
	}
	if !dup {
		s.hub.notify(threadKey(threadID), inboxKey)
	}
	return m, dup, nil
}

func (s *Service) messages(ctx context.Context, threadID string, after int64) ([]Message, error) {
	rows, err := s.pool.Query(ctx, `select seq, id::text, sender_role, body, created_at from chat_messages
		where thread_id = $1 and seq > $2 order by seq limit $3`, threadID, after, PageSize)
	if err != nil {
		return nil, fmt.Errorf("list messages: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Message, error) {
		var m Message
		return m, r.Scan(&m.Seq, &m.ID, &m.From, &m.Body, &m.CreatedAt)
	})
	if err != nil {
		return nil, fmt.Errorf("read messages: %w", err)
	}
	return out, nil
}

// Messages returns messages after the cursor, waiting up to wait for a new one when there are none.
func (s *Service) Messages(ctx context.Context, threadID string, after int64, wait time.Duration) ([]Message, error) {
	var exists bool
	if err := s.pool.QueryRow(ctx, `select exists(select 1 from chat_threads where id::text = $1)`, threadID).Scan(&exists); err != nil {
		return nil, fmt.Errorf("check thread: %w", err)
	}
	if !exists {
		return nil, ErrNotFound
	}
	return poll(ctx, s.hub, threadKey(threadID), min(wait, MaxWait), func() ([]Message, bool, error) {
		ms, err := s.messages(ctx, threadID, after)
		return ms, len(ms) > 0, err
	})
}

// MarkRead records that a side has seen everything up to seq; it never moves backwards.
func (s *Service) MarkRead(ctx context.Context, threadID, role string, upTo int64) error {
	col := "customer_read_seq"
	if role == Owner {
		col = "owner_read_seq"
	}
	tag, err := s.pool.Exec(ctx, `update chat_threads set `+col+` = greatest(`+col+`, least($2, last_seq)) where id::text = $1`, threadID, upTo)
	if err != nil {
		return fmt.Errorf("mark read: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	s.hub.notify(inboxKey)
	return nil
}

type InboxRow struct {
	Ticket    int64     `json:"ticket"`
	State     string    `json:"state"`
	Agent     string    `json:"agent"`
	ThreadID  string    `json:"thread_id"`
	UserID    string    `json:"user_id"`
	Name      string    `json:"name"`
	Preview   string    `json:"preview"`
	From      string    `json:"from"`
	Unread    int       `json:"unread"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Inbox struct {
	Threads []InboxRow `json:"threads"`
	Token   int64      `json:"token"`
}

func (s *Service) inbox(ctx context.Context) (Inbox, error) {
	var token int64
	if err := s.pool.QueryRow(ctx, `select 1+coalesce(sum(last_seq+owner_read_seq+revision),0)::bigint from chat_threads`).Scan(&token); err != nil {
		return Inbox{}, err
	}
	rows, err := s.pool.Query(ctx, `select t.id::text, u.id::text, u.name, u.email,t.ticket,t.state,coalesce(t.agent::text,''), m.body, m.sender_role, m.created_at,
			(select count(*)::int from chat_messages x where x.thread_id = t.id and x.sender_role = 'customer' and x.seq > t.owner_read_seq)
		from chat_threads t join users u on u.id = t.user_id
		join chat_messages m on m.seq = t.last_seq
		order by case t.state when 'waiting' then 1 when 'active' then 2 else 3 end,
 case when t.state='waiting' then t.ticket end,t.last_seq desc`)
	if err != nil {
		return Inbox{}, fmt.Errorf("list inbox: %w", err)
	}
	defer rows.Close()
	in := Inbox{Threads: []InboxRow{}}
	for rows.Next() {
		var r InboxRow
		var email string
		if err := rows.Scan(&r.ThreadID, &r.UserID, &r.Name, &email, &r.Ticket, &r.State, &r.Agent, &r.Preview, &r.From, &r.UpdatedAt, &r.Unread); err != nil {
			return Inbox{}, fmt.Errorf("scan inbox: %w", err)
		}
		if r.Name == "" {
			r.Name = email
		}
		in.Threads = append(in.Threads, r)
	}
	if err := rows.Err(); err != nil {
		return Inbox{}, err
	}
	in.Token = token
	return in, err
}

// Inbox lists threads with messages, waiting first; with a token it waits until something changed.
func (s *Service) Inbox(ctx context.Context, since int64, wait time.Duration) (Inbox, error) {
	return poll(ctx, s.hub, inboxKey, min(wait, MaxWait), func() (Inbox, bool, error) {
		in, err := s.inbox(ctx)
		return in, since == 0 || in.Token != since, err
	})
}

// CustomerName records owner access without exposing contact details or email-based login names.
func (s *Service) CustomerName(ctx context.Context, threadID, actor string) (string, error) {
	var name string
	err := s.pool.QueryRow(ctx, `with customer as (
 select u.id,u.name from users u join chat_threads t on t.user_id=u.id where t.id::text=$1
 ), audit as (
 insert into pii_access(admin_user_id,subject_kind,subject_id) select $2,'customer',id from customer returning subject_id
 ) select name from customer join audit on id=subject_id`, threadID, actor).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if strings.Contains(name, "@") {
		name = ""
	}
	return name, err
}
