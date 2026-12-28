package delivery_test

import (
	"context"
	"testing"
	"time"

	"github.com/tesserix/tiffin-service/api/internal/customers"
	"github.com/tesserix/tiffin-service/api/internal/delivery"
	"github.com/tesserix/tiffin-service/api/internal/kitchen"
	"github.com/tesserix/tiffin-service/api/internal/menu"
	"github.com/tesserix/tiffin-service/api/internal/orders"
	"github.com/tesserix/tiffin-service/api/internal/settings"
	"github.com/tesserix/tiffin-service/api/internal/testdb"
)

var aedt = time.FixedZone("AEDT", 11*3600)

type fx struct {
	svc    *delivery.Service
	kit    *kitchen.Service
	now    time.Time
	dayIDs map[string]string // postcode -> order day id
}

func setup(t *testing.T, postcodes ...string) *fx {
	t.Helper()
	pool := testdb.New(t)
	f := &fx{now: time.Date(2026, 12, 22, 7, 0, 0, 0, aedt), dayIDs: map[string]string{}}
	clock := func() time.Time { return time.Date(2026, 12, 20, 8, 0, 0, 0, aedt) }
	st := settings.NewStore(pool)
	m := menu.NewService(menu.NewStore(pool), st, clock)
	c := customers.NewService(pool, st, customers.DevGeocoder{})
	o := orders.NewService(pool, st, clock)
	ctx := context.Background()
	thali, _ := m.CreateItem(ctx, menu.ItemInput{Name: "Dal thali", Kind: "thali", PriceCents: 1400, Active: true})
	_ = m.SetDay(ctx, "2026-12-22", []string{thali.ID})
	for i, pc := range postcodes {
		u, _ := c.Upsert(ctx, string(rune('a'+i))+"@x.com", "Cust"+pc)
		_, _ = c.UpdateProfile(ctx, u.ID, "Cust "+pc, "0400111222")
		if _, err := c.SetAddress(ctx, u.ID, customers.AddressInput{Line1: "1 St", Suburb: "X", Postcode: pc}); err != nil {
			t.Fatal(err)
		}
		qty := 1
		if pc == "3977" {
			qty = 8
		}
		ord, err := o.Create(ctx, u.ID, orders.CreateReq{PaymentMethod: "cod", Days: []orders.DayReq{{Date: "2026-12-22", Lines: []orders.LineReq{{ItemID: thali.ID, Qty: qty}}}}})
		if err != nil {
			t.Fatal(err)
		}
		f.dayIDs[pc] = ord.Days[0].ID
	}
	f.kit = kitchen.NewService(pool, st)
	f.svc = delivery.NewService(pool, st, f.kit, func() time.Time { return f.now })
	return f
}

func TestRunOrdersStopsNearestFirstFromTheKitchen(t *testing.T) {
	f := setup(t, "3977", "3000", "3121")
	run, err := f.svc.Run(context.Background(), "2026-12-22")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, s := range run.Stops {
		got = append(got, s.ID)
	}
	want := []string{f.dayIDs["3000"], f.dayIDs["3121"], f.dayIDs["3977"]}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("route = %v, want %v", got, want)
		}
	}
	if run.TotalKm < 40 || run.Stops[0].Seq != 1 || run.Stops[2].CumKm != run.TotalKm {
		t.Fatalf("run = %+v", run)
	}
}

func TestRunEstimatesArrivalsAndFlagsLateStops(t *testing.T) {
	f := setup(t, "3000", "3977")
	run, err := f.svc.Run(context.Background(), "2026-12-22")
	if err != nil {
		t.Fatal(err)
	}
	first, last := run.Stops[0], run.Stops[1]
	if first.EtaAt.Before(run.WindowStart) || !last.EtaAt.After(first.EtaAt) {
		t.Fatalf("etas out of order: %v then %v (window starts %v)", first.EtaAt, last.EtaAt, run.WindowStart)
	}
	if first.Late {
		t.Fatalf("the first stop is on time: %+v", first)
	}
	f.now = time.Date(2026, 12, 22, 12, 50, 0, 0, aedt) // leaving 10 min before the window closes
	late, _ := f.svc.Run(context.Background(), "2026-12-22")
	if !late.Stops[1].Late {
		t.Fatalf("a 50 km drop leaving at 12:50 must be late: %+v", late.Stops[1])
	}
}

func TestDeliveredStopsLeaveTheRouteAndPlanOnlyWhatRemains(t *testing.T) {
	f := setup(t, "3000", "3121", "3977")
	ctx := context.Background()
	for _, to := range []string{"accepted", "preparing", "ready", "out_for_delivery", "delivered"} {
		if err := f.kit.Advance(ctx, f.dayIDs["3000"], to); err != nil {
			t.Fatal(err)
		}
	}
	run, _ := f.svc.Run(ctx, "2026-12-22")
	if len(run.Stops) != 2 || len(run.Done) != 1 || run.Done[0].ID != f.dayIDs["3000"] {
		t.Fatalf("stops %d done %d", len(run.Stops), len(run.Done))
	}
	if run.Stops[0].Seq != 1 || run.Stops[0].ID != f.dayIDs["3121"] {
		t.Fatalf("next stop = %+v", run.Stops[0])
	}
	if run.CollectedCents != 1400+0 || run.RemainingCashCents <= 0 {
		t.Fatalf("cash collected %d remaining %d", run.CollectedCents, run.RemainingCashCents)
	}
}

func TestCancelledOrdersAreNotOnTheRoute(t *testing.T) {
	f := setup(t, "3000", "3121")
	if _, err := f.svc.Pool().Exec(context.Background(), `update order_days set status = 'cancelled' where id = $1`, f.dayIDs["3000"]); err != nil {
		t.Fatal(err)
	}
	run, _ := f.svc.Run(context.Background(), "2026-12-22")
	if len(run.Stops) != 1 || run.Stops[0].ID != f.dayIDs["3121"] {
		t.Fatalf("stops = %+v", run.Stops)
	}
}

func TestRunNeverCarriesRawContactDetails(t *testing.T) {
	f := setup(t, "3000")
	run, _ := f.svc.Run(context.Background(), "2026-12-22")
	s := run.Stops[0]
	if s.PhoneMasked == "0400111222" || s.CustomerName == "Cust 3000" {
		t.Fatalf("stop leaks contact details: %+v", s)
	}
}

func TestStartRunSendsEveryReadyOrderOut(t *testing.T) {
	f := setup(t, "3000", "3121")
	ctx := context.Background()
	for _, to := range []string{"accepted", "preparing", "ready"} {
		_ = f.kit.Advance(ctx, f.dayIDs["3000"], to)
	}
	var actor string
	if err := f.svc.Pool().QueryRow(ctx, "select id from users limit 1").Scan(&actor); err != nil {
		t.Fatal(err)
	}
	n, err := f.svc.StartRun(ctx, "2026-12-22", actor)
	if err != nil || n != 1 {
		t.Fatalf("started %d, %v", n, err)
	}
	run, _ := f.svc.Run(ctx, "2026-12-22")
	var logged int
	if err := f.svc.Pool().QueryRow(ctx, "select count(*) from kitchen_events where actor=$1 and action='out_for_delivery'", actor).Scan(&logged); err != nil || logged != 1 {
		t.Fatalf("dispatch history = %d, %v", logged, err)
	}
	statuses := map[string]string{}
	for _, s := range run.Stops {
		statuses[s.ID] = s.Status
	}
	if statuses[f.dayIDs["3000"]] != "out_for_delivery" || statuses[f.dayIDs["3121"]] != "placed" {
		t.Fatalf("statuses = %v", statuses)
	}
}
