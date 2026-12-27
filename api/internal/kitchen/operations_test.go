package kitchen_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/tesserix/tiffin-service/api/internal/kitchen"
)

func TestOneChefPerLine(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	day := f.dayIDs["Asha"]
	var line string
	if err := f.pool.QueryRow(ctx, "select id from order_lines where order_day_id=$1", day).Scan(&line); err != nil {
		t.Fatal(err)
	}
	if err := f.k.Advance(ctx, day, "accepted"); err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 2)
	for _, actor := range f.userIDs {
		go func() { result <- f.k.Work(ctx, actor, day, line, "claim") }()
	}
	success := 0
	for range 2 {
		if err := <-result; err == nil {
			success++
		} else if !errors.Is(err, kitchen.ErrBadTransition) {
			t.Fatal(err)
		}
	}
	if success != 1 || !errors.Is(f.k.Advance(ctx, day, "ready"), kitchen.ErrBadTransition) {
		t.Fatal("assignment race or early packing")
	}
	var chef string
	if err := f.pool.QueryRow(ctx, "select actor from kitchen_events where line_id=$1", line).Scan(&chef); err != nil {
		t.Fatal(err)
	}
	for _, actor := range f.userIDs {
		if actor != chef && !errors.Is(f.k.Work(ctx, actor, day, line, "finish"), kitchen.ErrBadTransition) {
			t.Fatal("another chef finished this line")
		}
	}
	if err := f.k.Work(ctx, chef, day, line, "finish"); err != nil {
		t.Fatal(err)
	}
	cards, err := f.k.Queue(ctx, "2026-12-22")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cards {
		if c.ID == day && (c.Status != "ready" || len(c.History) < 2) {
			t.Fatal("missing completion or audit")
		}
	}
}

func TestLedgerRetryAndProfit(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	actor := f.userIDs["Ben"]
	e := kitchen.Entry{ID: actor, Day: "2020-12-22", Kind: "purchase", Label: "Rice", Unit: "kg", Milli: 2000, Cents: 725}
	for range 2 {
		if err := f.k.Record(ctx, actor, e); err != nil {
			t.Fatal(err)
		}
	}
	e.ID, e.Kind, e.Cents, e.Milli = f.userIDs["Asha"], "use", 0, 2100
	if !errors.Is(f.k.Record(ctx, actor, e), kitchen.ErrLedger) {
		t.Fatal("negative stock allowed")
	}
	for _, period := range []string{"2020-12-22", "2020-12", "2020"} {
		raw, err := f.k.Statement(ctx, period)
		var report struct {
			Profit int
			Sales  int
		}
		if err != nil || json.Unmarshal(raw, &report) != nil || report.Profit != -725 || report.Sales != 0 {
			t.Fatalf("%s: %s %v", period, raw, err)
		}
	}
}

func TestOrderRefreshRooms(t *testing.T) {
	f := setup(t)
	var staff, customer int
	err := f.pool.QueryRow(context.Background(), `select count(*) filter(where payload->>'room'='kitchen'),
		count(*) filter(where payload->>'room'='orders-'||$1::text)
		from delivery_outbox where payload->>'kind'='refresh'`, f.userIDs["Asha"]).Scan(&staff, &customer)
	if err != nil || staff != 2 || customer != 1 {
		t.Fatalf("refresh audience %d/%d: %v", staff, customer, err)
	}
}
