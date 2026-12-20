package orders_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/tesserix/tiffin-service/api/internal/availability"
	"github.com/tesserix/tiffin-service/api/internal/customers"
	"github.com/tesserix/tiffin-service/api/internal/loyalty"
	"github.com/tesserix/tiffin-service/api/internal/orders"
	"github.com/tesserix/tiffin-service/api/internal/settings"
)

func (e *env) configure(t *testing.T, mut func(c *settings.Config)) {
	t.Helper()
	st := settings.NewStore(e.pool)
	c, err := st.Get(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	mut(&c)
	if err := st.Put(context.Background(), c); err != nil {
		t.Fatal(err)
	}
}

func (e *env) newUser(t *testing.T, n int) string {
	t.Helper()
	ctx := context.Background()
	u, err := e.cust.Upsert(ctx, fmt.Sprintf("u%d@example.com", n), "U")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = e.cust.UpdateProfile(ctx, u.ID, "U", "0400000000")
	if _, err := e.cust.SetAddress(ctx, u.ID, customers.AddressInput{Line1: "1 Test St", Suburb: "X", Postcode: "3121"}); err != nil {
		t.Fatal(err)
	}
	return u.ID
}

func (e *env) givePoints(t *testing.T, userID string, n int) {
	t.Helper()
	if _, err := e.pool.Exec(context.Background(), `insert into points_ledger (user_id, delta, reason) values ($1,$2,'adjust')`, userID, n); err != nil {
		t.Fatal(err)
	}
}

func (e *env) balance(t *testing.T, userID string) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), `select coalesce(sum(delta),0)::int from points_ledger where user_id = $1`, userID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestOrderCutoffFollowsThatWeekdaysScheduleRule(t *testing.T) {
	e := setup(t, "3121")
	e.configure(t, func(c *settings.Config) {
		c.Schedule[time.Monday].CutoffDaysBefore = 1
		c.Schedule[time.Monday].CutoffTime = "20:00"
	})
	ctx := context.Background()
	e.now = time.Date(2026, 12, 20, 20, 0, 0, 0, aedt)
	if _, err := e.orders.Create(ctx, e.userID, e.req("2026-12-21")); err != nil {
		t.Fatalf("exactly at the cutoff should be accepted: %v", err)
	}
	e.now = time.Date(2026, 12, 20, 20, 1, 0, 0, aedt)
	if _, err := e.orders.Create(ctx, e.userID, e.req("2026-12-21")); !errors.Is(err, orders.ErrCutoff) {
		t.Fatalf("err = %v, want ErrCutoff", err)
	}
	if _, err := e.orders.Create(ctx, e.userID, e.req("2026-12-22")); err != nil {
		t.Fatalf("a different weekday keeps its own rule: %v", err)
	}
}

func TestKitchenClosuresRejectNewOrders(t *testing.T) {
	e := setup(t, "3121")
	ctx := context.Background()
	e.configure(t, func(c *settings.Config) { c.Schedule[time.Tuesday].Open = false })
	if _, err := e.orders.Create(ctx, e.userID, e.req("2026-12-22")); !errors.Is(err, availability.ErrClosedDay) {
		t.Fatalf("closed weekday: err = %v", err)
	}
	av := availability.NewService(e.pool, func() time.Time { return e.now })
	if err := av.SetOverride(ctx, "2026-12-23", availability.Override{Closed: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.orders.Create(ctx, e.userID, e.req("2026-12-23")); !errors.Is(err, availability.ErrClosedDay) {
		t.Fatalf("closed date: err = %v", err)
	}
	e.configure(t, func(c *settings.Config) { c.PauseOrders = true })
	if _, err := e.orders.Create(ctx, e.userID, e.req("2026-12-21")); !errors.Is(err, availability.ErrPaused) {
		t.Fatalf("paused: err = %v", err)
	}
	if _, err := e.orders.Quote(ctx, e.userID, e.req("2026-12-21")); !errors.Is(err, availability.ErrPaused) {
		t.Fatalf("a quote must not promise what an order cannot deliver: %v", err)
	}
}

func TestDailyMealCapStopsOvercommitting(t *testing.T) {
	e := setup(t, "3121")
	ctx := context.Background()
	e.configure(t, func(c *settings.Config) { c.MaxMealsPerDay = 5 })
	other := e.newUser(t, 2)
	if _, err := e.orders.Create(ctx, e.userID, e.req("2026-12-21")); err != nil { // 3 meals
		t.Fatal(err)
	}
	if _, err := e.orders.Create(ctx, other, e.req("2026-12-21")); !errors.Is(err, availability.ErrSoldOut) {
		t.Fatalf("3 more meals do not fit in the 2 left: err = %v", err)
	}
	small := orders.CreateReq{PaymentMethod: "cod", Days: []orders.DayReq{{Date: "2026-12-21", Lines: []orders.LineReq{{ItemID: e.paneer.ID, Qty: 2}}}}}
	o, err := e.orders.Create(ctx, other, small)
	if err != nil {
		t.Fatalf("exactly the remaining 2 meals fit: %v", err)
	}
	if _, err := e.orders.Create(ctx, other, small); !errors.Is(err, availability.ErrSoldOut) {
		t.Fatalf("day is full: err = %v", err)
	}
	if _, err := e.orders.CancelDay(ctx, other, o.Days[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.orders.Create(ctx, other, small); err != nil {
		t.Fatalf("cancelling frees the meals again: %v", err)
	}
}

func TestModifyCannotRaiseADayPastTheCap(t *testing.T) {
	e := setup(t, "3121")
	ctx := context.Background()
	e.configure(t, func(c *settings.Config) { c.MaxMealsPerDay = 4 })
	o, err := e.orders.Create(ctx, e.userID, e.req("2026-12-22")) // 3 meals
	if err != nil {
		t.Fatal(err)
	}
	up := []orders.LineReq{{ItemID: e.thali.ID, Qty: 5}}
	if _, err := e.orders.ModifyDay(ctx, e.userID, o.Days[0].ID, up); !errors.Is(err, availability.ErrSoldOut) {
		t.Fatalf("raising to 5 with cap 4: err = %v", err)
	}
	if _, err := e.orders.ModifyDay(ctx, e.userID, o.Days[0].ID, []orders.LineReq{{ItemID: e.thali.ID, Qty: 4}}); err != nil {
		t.Fatalf("raising to exactly the cap is fine (own meals do not count twice): %v", err)
	}
}

func TestConcurrentOrdersNeverExceedTheCap(t *testing.T) {
	e := setup(t, "3121")
	ctx := context.Background()
	e.configure(t, func(c *settings.Config) { c.MaxMealsPerDay = 6 })
	var users []string
	for i := 0; i < 6; i++ {
		users = append(users, e.newUser(t, 10+i))
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok := 0
	for _, u := range users {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := e.orders.Create(ctx, u, e.req("2026-12-21")) // 3 meals each
			if err == nil {
				mu.Lock()
				ok++
				mu.Unlock()
			} else if !errors.Is(err, availability.ErrSoldOut) {
				t.Errorf("unexpected error: %v", err)
			}
		}()
	}
	wg.Wait()
	if ok != 2 {
		t.Fatalf("%d orders accepted, want exactly 2 (6 meals cap, 3 meals each)", ok)
	}
}

func TestRewardsAreRedeemedWithTheOrderAndRefundedOnCancel(t *testing.T) {
	e := setup(t, "3121")
	ctx := context.Background()
	ls := loyalty.NewService(e.pool, settings.NewStore(e.pool))
	gj, err := ls.CreateReward(ctx, loyalty.RewardInput{Name: "Gulab Jamun x2", PointsCost: 400, Active: true})
	if err != nil {
		t.Fatal(err)
	}
	e.givePoints(t, e.userID, 1000)
	req := e.req("2026-12-22")
	req.Days[0].Rewards = []loyalty.RewardReq{{RewardID: gj.ID, Qty: 2}}

	q, err := e.orders.Quote(ctx, e.userID, req)
	if err != nil {
		t.Fatal(err)
	}
	if q.PointsSpend != 800 || q.PointsBalance != 1000 || q.PointsEarn != 185 || q.TotalCents != 4050-350+0 {
		t.Fatalf("quote = %+v, want spend 800 of 1000, earn 185 on $37 food, money unchanged", q)
	}
	if e.balance(t, e.userID) != 1000 {
		t.Fatal("a quote must not spend points")
	}

	o, err := e.orders.Create(ctx, e.userID, req)
	if err != nil {
		t.Fatal(err)
	}
	if got := e.balance(t, e.userID); got != 200 {
		t.Fatalf("balance after order = %d, want 200", got)
	}
	if len(o.Days[0].Rewards) != 1 || o.Days[0].Rewards[0].Name != "Gulab Jamun x2" || o.Days[0].PointsSpent != 800 {
		t.Fatalf("day rewards = %+v spent %d", o.Days[0].Rewards, o.Days[0].PointsSpent)
	}
	if _, err := e.orders.CancelDay(ctx, e.userID, o.Days[0].ID); err != nil {
		t.Fatal(err)
	}
	if got := e.balance(t, e.userID); got != 1000 {
		t.Fatalf("balance after cancel = %d, want all 800 points back (1000)", got)
	}
}

func TestOrderWithTooFewPointsIsRejectedWholeAndSpendsNothing(t *testing.T) {
	e := setup(t, "3121")
	ctx := context.Background()
	ls := loyalty.NewService(e.pool, settings.NewStore(e.pool))
	r, _ := ls.CreateReward(ctx, loyalty.RewardInput{Name: "Lassi", PointsCost: 300, Active: true})
	e.givePoints(t, e.userID, 250)
	req := e.req("2026-12-21", "2026-12-22")
	req.Days[1].Rewards = []loyalty.RewardReq{{RewardID: r.ID, Qty: 1}}
	if _, err := e.orders.Create(ctx, e.userID, req); !errors.Is(err, loyalty.ErrInsufficient) {
		t.Fatalf("err = %v, want ErrInsufficient", err)
	}
	var n int
	_ = e.pool.QueryRow(ctx, `select count(*) from orders`).Scan(&n)
	if n != 0 || e.balance(t, e.userID) != 250 {
		t.Fatalf("a rejected order left %d orders and balance %d", n, e.balance(t, e.userID))
	}
}

func TestPointsAcrossDaysCannotTotalMoreThanTheBalance(t *testing.T) {
	e := setup(t, "3121")
	ctx := context.Background()
	ls := loyalty.NewService(e.pool, settings.NewStore(e.pool))
	r, _ := ls.CreateReward(ctx, loyalty.RewardInput{Name: "Lassi", PointsCost: 300, Active: true})
	e.givePoints(t, e.userID, 500)
	req := e.req("2026-12-21", "2026-12-22")
	for i := range req.Days {
		req.Days[i].Rewards = []loyalty.RewardReq{{RewardID: r.ID, Qty: 1}}
	}
	if _, err := e.orders.Create(ctx, e.userID, req); !errors.Is(err, loyalty.ErrInsufficient) {
		t.Fatalf("300 + 300 > 500: err = %v", err)
	}
	if e.balance(t, e.userID) != 500 {
		t.Fatal("balance changed")
	}
}
