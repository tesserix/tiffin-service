package kitchen_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tesserix/tiffin-service/api/internal/customers"
	"github.com/tesserix/tiffin-service/api/internal/kitchen"
	"github.com/tesserix/tiffin-service/api/internal/menu"
	"github.com/tesserix/tiffin-service/api/internal/orders"
	"github.com/tesserix/tiffin-service/api/internal/settings"
	"github.com/tesserix/tiffin-service/api/internal/testdb"
)

type fixture struct {
	pool    *pgxpool.Pool
	c       *customers.Service
	k       *kitchen.Service
	o       *orders.Service
	dayIDs  map[string]string
	userIDs map[string]string
}

func setup(t *testing.T) *fixture {
	t.Helper()
	pool := testdb.New(t)
	now := time.Date(2026, 12, 20, 8, 0, 0, 0, time.FixedZone("AEDT", 11*3600))
	clock := func() time.Time { return now }
	st := settings.NewStore(pool)
	m := menu.NewService(menu.NewStore(pool), st, clock)
	c := customers.NewService(pool, st, customers.DevGeocoder{})
	o := orders.NewService(pool, st, clock)
	ctx := context.Background()
	thali, _ := m.CreateItem(ctx, menu.ItemInput{Name: "Dal thali", Kind: "thali", PriceCents: 1400, Active: true})
	_ = m.SetDay(ctx, "2026-12-22", []string{thali.ID})
	f := &fixture{pool: pool, c: c, k: kitchen.NewService(pool, st), o: o, dayIDs: map[string]string{}, userIDs: map[string]string{}}
	for _, who := range []struct {
		email, name string
		qty         int
	}{{"a@x.com", "Asha", 2}, {"b@x.com", "Ben", 3}} {
		u, _ := c.Upsert(ctx, who.email, who.name)
		_, _ = c.UpdateProfile(ctx, u.ID, who.name, "0400111222")
		_, _ = c.SetAddress(ctx, u.ID, customers.AddressInput{Line1: "1 St", Suburb: "X", Postcode: "3121", Instructions: "gate code 42"})
		ord, err := o.Create(ctx, u.ID, orders.CreateReq{PaymentMethod: "cod", Days: []orders.DayReq{{Date: "2026-12-22", Lines: []orders.LineReq{{ItemID: thali.ID, Qty: who.qty}}}}})
		if err != nil {
			t.Fatal(err)
		}
		f.dayIDs[who.name] = ord.Days[0].ID
		f.userIDs[who.name] = u.ID
	}
	return f
}

func TestQueueShowsCustomerDeliveryAndCashToCollect(t *testing.T) {
	f := setup(t)
	cards, err := f.k.Queue(context.Background(), "2026-12-22")
	if err != nil || len(cards) != 2 {
		t.Fatalf("queue = %d cards, %v", len(cards), err)
	}
	c := cards[0]
	if c.CollectCents != c.TotalCents || len(c.Lines) != 1 || !c.HasNotes || c.Area != "X 3121" {
		t.Fatalf("card = %+v", c)
	}
}

func TestQueueNeverCarriesRawContactDetails(t *testing.T) {
	f := setup(t)
	cards, _ := f.k.Queue(context.Background(), "2026-12-22")
	raw, _ := json.Marshal(cards)
	for _, leak := range []string{"0400111222", "a@x.com", "b@x.com", "1 St", "gate code 42"} {
		if strings.Contains(string(raw), leak) {
			t.Fatalf("queue payload leaks %q: %s", leak, raw)
		}
	}
	if cards[0].CustomerName != "Asha" && cards[0].CustomerName != "Ben" {
		t.Fatalf("name = %q", cards[0].CustomerName)
	}
}

func TestContactRevealReturnsDetailsAndLeavesAnAuditRow(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	admin, _ := f.c.Upsert(ctx, "owner@x.com", "Owner")
	got, err := f.k.Contact(ctx, admin.ID, f.dayIDs["Asha"])
	if err != nil {
		t.Fatal(err)
	}
	if got.Phone != "0400111222" || got.Address != "1 St, X 3121" || got.Instructions != "gate code 42" {
		t.Fatalf("contact = %+v", got)
	}
	var n int
	if err := f.pool.QueryRow(ctx, `select count(*) from pii_access where admin_user_id = $1 and subject_id::text = $2`, admin.ID, f.dayIDs["Asha"]).Scan(&n); err != nil || n != 1 {
		t.Fatalf("audit rows = %d, %v", n, err)
	}
	if _, err := f.k.Contact(ctx, admin.ID, "00000000-0000-0000-0000-000000000000"); !errors.Is(err, kitchen.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestPrepTotalsQuantitiesAndSkipsCancelled(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	prep, _ := f.k.Prep(ctx, "2026-12-22")
	if len(prep) != 1 || prep[0].Qty != 5 {
		t.Fatalf("prep = %+v, want 5 dal thalis", prep)
	}
	if _, err := f.o.CancelDay(ctx, f.userIDs["Asha"], f.dayIDs["Asha"]); err != nil {
		t.Fatal(err)
	}
	prep, _ = f.k.Prep(ctx, "2026-12-22")
	if prep[0].Qty != 3 {
		t.Fatalf("prep after cancel = %+v, want 3", prep)
	}
}

func TestAdvanceFollowsTheFlowOneStepAtATime(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	id := f.dayIDs["Asha"]
	if err := f.k.Advance(ctx, id, "preparing"); !errors.Is(err, kitchen.ErrBadTransition) {
		t.Fatalf("skipping accepted: err = %v, want ErrBadTransition", err)
	}
	for _, to := range []string{"accepted", "preparing", "ready", "out_for_delivery", "delivered"} {
		if err := f.k.Advance(ctx, id, to); err != nil {
			t.Fatalf("advance to %s: %v", to, err)
		}
	}
	if err := f.k.Advance(ctx, id, "accepted"); !errors.Is(err, kitchen.ErrBadTransition) {
		t.Fatalf("after delivered: err = %v, want ErrBadTransition", err)
	}
	if err := f.k.Advance(ctx, "00000000-0000-0000-0000-000000000000", "accepted"); !errors.Is(err, kitchen.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestDeliveringAnOrderCreditsLoyaltyPointsOnFoodSpendOnce(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	id := f.dayIDs["Asha"] // 2 thalis at $14 = $28 food
	for _, to := range []string{"accepted", "preparing", "ready", "out_for_delivery", "delivered"} {
		if err := f.k.Advance(ctx, id, to); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.k.Advance(ctx, id, "delivered"); !errors.Is(err, kitchen.ErrBadTransition) {
		t.Fatalf("a delivered order cannot be delivered again: %v", err)
	}
	var pts int
	if err := f.pool.QueryRow(ctx, `select coalesce(sum(delta),0)::int from points_ledger where user_id = $1`, f.userIDs["Asha"]).Scan(&pts); err != nil {
		t.Fatal(err)
	}
	if pts != 140 {
		t.Fatalf("points = %d, want 140 (5 per dollar on $28 of food, delivery excluded)", pts)
	}
}

func TestAreaDoesNotIncludeStreetAfterUnit(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	if _, err := f.pool.Exec(ctx, "update order_days set address_text='Unit 5, 42 Private St, Richmond 3121'"); err != nil {
		t.Fatal(err)
	}
	cards, err := f.k.Queue(ctx, "2026-12-22")
	if err != nil || len(cards) != 2 || cards[0].Area != "Richmond 3121" {
		t.Fatal("queue exposed part of the street address")
	}
}
