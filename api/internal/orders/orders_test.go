package orders_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tesserix/tiffin-service/api/internal/billing"
	"github.com/tesserix/tiffin-service/api/internal/customers"
	"github.com/tesserix/tiffin-service/api/internal/menu"
	"github.com/tesserix/tiffin-service/api/internal/orders"
	"github.com/tesserix/tiffin-service/api/internal/settings"
	"github.com/tesserix/tiffin-service/api/internal/testdb"
)

var aedt = time.FixedZone("AEDT", 11*3600)

type env struct {
	pool   *pgxpool.Pool
	now    time.Time
	orders *orders.Service
	menu   *menu.Service
	cust   *customers.Service
	userID string
	thali  menu.Item
	paneer menu.Item
}

func setup(t *testing.T, postcode string) *env {
	t.Helper()
	pool := testdb.New(t)
	e := &env{pool: pool, now: time.Date(2026, 12, 20, 8, 0, 0, 0, aedt)}
	clock := func() time.Time { return e.now }
	st := settings.NewStore(pool)
	e.menu = menu.NewService(menu.NewStore(pool), st, clock)
	e.cust = customers.NewService(pool, st, customers.DevGeocoder{})
	e.orders = orders.NewService(pool, st, clock)
	ctx := context.Background()
	u, err := e.cust.Upsert(ctx, "asha@example.com", "Asha")
	if err != nil {
		t.Fatal(err)
	}
	e.userID = u.ID
	if _, err := e.cust.UpdateProfile(ctx, u.ID, "Asha", "0400000000"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.cust.SetAddress(ctx, u.ID, customers.AddressInput{Line1: "1 Test St", Suburb: "X", Postcode: postcode}); err != nil {
		t.Fatal(err)
	}
	e.thali, _ = e.menu.CreateItem(ctx, menu.ItemInput{Name: "Dal thali", Kind: "thali", PriceCents: 1400, Active: true})
	e.paneer, _ = e.menu.CreateItem(ctx, menu.ItemInput{Name: "Paneer", Kind: "item", PriceCents: 900, Active: true})
	for _, d := range []string{"2026-12-20", "2026-12-21", "2026-12-22", "2026-12-23", "2027-01-03", "2027-01-04"} {
		if err := e.menu.SetDay(ctx, d, []string{e.thali.ID, e.paneer.ID}); err != nil {
			t.Fatal(err)
		}
	}
	return e
}

func (e *env) req(dates ...string) orders.CreateReq {
	r := orders.CreateReq{PaymentMethod: "cod"}
	for _, d := range dates {
		r.Days = append(r.Days, orders.DayReq{Date: d, Lines: []orders.LineReq{{ItemID: e.thali.ID, Qty: 2}, {ItemID: e.paneer.ID, Qty: 1}}})
	}
	return r
}

func TestBulkOrderCreatesOneScheduledDayPerDateWithDeliveryFee(t *testing.T) {
	e := setup(t, "3101")
	ctx := context.Background()
	o, err := e.orders.Create(ctx, e.userID, e.req("2026-12-21", "2026-12-22", "2026-12-23"))
	if err != nil {
		t.Fatal(err)
	}
	if len(o.Days) != 3 {
		t.Fatalf("days = %d, want 3", len(o.Days))
	}
	for _, d := range o.Days {
		if d.ItemsCents != 3700 || d.DeliveryFeeCents != 350 || d.TotalCents != 4050 || d.Status != "placed" {
			t.Fatalf("day = %+v, want items 3700 + delivery 350 = 4050 placed", d)
		}
	}
	if !o.Days[0].DeliverAt.Equal(time.Date(2026, 12, 21, 12, 0, 0, 0, aedt)) {
		t.Fatalf("deliver_at = %v", o.Days[0].DeliverAt)
	}
}

func TestNearAddressPaysNoDeliveryFee(t *testing.T) {
	e := setup(t, "3121")
	q, err := e.orders.Quote(context.Background(), e.userID, e.req("2026-12-21"))
	if err != nil {
		t.Fatal(err)
	}
	if q.Days[0].DeliveryFeeCents != 0 || q.TotalCents != 3700 {
		t.Fatalf("quote = %+v, want free delivery and 3700", q)
	}
}

func TestQuoteMatchesCreatedTotal(t *testing.T) {
	e := setup(t, "3064")
	ctx := context.Background()
	req := e.req("2026-12-21", "2026-12-22")
	req.Days[0].Lines[0].Qty = 7
	if _, err := e.orders.Quote(ctx, e.userID, req); !errors.Is(err, orders.ErrInvalid) {
		t.Fatal("combined weekly spend bypassed the delivery minimum")
	}
	if _, err := e.orders.Create(ctx, e.userID, req); !errors.Is(err, orders.ErrInvalid) {
		t.Fatal("placed an undersized delivery")
	}
	req.Days[1].Lines[0].Qty = 7
	q, err := e.orders.Quote(ctx, e.userID, req)
	if err != nil {
		t.Fatal(err)
	}
	o, err := e.orders.Create(ctx, e.userID, req)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.orders.ModifyDay(ctx, e.userID, o.Days[0].ID, e.req("2026-12-21").Days[0].Lines); !errors.Is(err, orders.ErrInvalid) {
		t.Fatal("edit bypassed the delivery minimum")
	}
	sum := 0
	for _, d := range o.Days {
		sum += d.TotalCents
	}
	if q.TotalCents != sum || q.Days[0].DeliveryFeeCents != 1200 {
		t.Fatalf("quote total %d (fee %d) vs created %d", q.TotalCents, q.Days[0].DeliveryFeeCents, sum)
	}
}

func TestCreateRejections(t *testing.T) {
	e := setup(t, "3121")
	ctx := context.Background()
	other, _ := e.menu.CreateItem(ctx, menu.ItemInput{Name: "Off menu", Kind: "item", PriceCents: 500, Active: true})
	cases := map[string]struct {
		req  orders.CreateReq
		want error
	}{
		"beyond 14 day window": {e.req("2027-01-03"), orders.ErrOutsideWindow},
		"past day":             {e.req("2026-12-19"), orders.ErrOutsideWindow},
		"no days":              {orders.CreateReq{PaymentMethod: "cod"}, orders.ErrInvalid},
		"duplicate day":        {e.req("2026-12-21", "2026-12-21"), orders.ErrInvalid},
		"unpublished day":      {e.req("2026-12-27"), orders.ErrNotOnMenu},
		"stripe not enabled":   {func() orders.CreateReq { r := e.req("2026-12-21"); r.PaymentMethod = "stripe"; return r }(), orders.ErrPaymentUnavailable},
		"zero qty":             {orders.CreateReq{PaymentMethod: "cod", Days: []orders.DayReq{{Date: "2026-12-21", Lines: []orders.LineReq{{ItemID: e.thali.ID, Qty: 0}}}}}, orders.ErrInvalid},
		"item not on that day": {orders.CreateReq{PaymentMethod: "cod", Days: []orders.DayReq{{Date: "2026-12-21", Lines: []orders.LineReq{{ItemID: other.ID, Qty: 1}}}}}, orders.ErrNotOnMenu},
		"garbage item id":      {orders.CreateReq{PaymentMethod: "cod", Days: []orders.DayReq{{Date: "2026-12-21", Lines: []orders.LineReq{{ItemID: "nope", Qty: 1}}}}}, orders.ErrNotOnMenu},
	}
	for name, tc := range cases {
		if _, err := e.orders.Create(ctx, e.userID, tc.req); !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v, want %v", name, err, tc.want)
		}
	}
}

func TestSameDayOrderClosesThreeHoursBeforeDelivery(t *testing.T) {
	e := setup(t, "3121")
	ctx := context.Background()
	e.now = time.Date(2026, 12, 20, 9, 0, 0, 0, aedt)
	if _, err := e.orders.Create(ctx, e.userID, e.req("2026-12-20")); err != nil {
		t.Fatalf("exactly 3h before should be accepted: %v", err)
	}
	e.now = time.Date(2026, 12, 20, 9, 1, 0, 0, aedt)
	if _, err := e.orders.Create(ctx, e.userID, e.req("2026-12-20")); !errors.Is(err, orders.ErrCutoff) {
		t.Fatalf("err = %v, want ErrCutoff", err)
	}
}

func TestOrderNeedsAddressAndPhone(t *testing.T) {
	e := setup(t, "3121")
	ctx := context.Background()
	u, _ := e.cust.Upsert(ctx, "new@example.com", "New")
	if _, err := e.orders.Create(ctx, u.ID, e.req("2026-12-21")); !errors.Is(err, orders.ErrProfileIncomplete) {
		t.Fatalf("err = %v, want ErrProfileIncomplete", err)
	}
}

func TestPriceChangeAfterOrderDoesNotChangeOrder(t *testing.T) {
	e := setup(t, "3121")
	ctx := context.Background()
	o, _ := e.orders.Create(ctx, e.userID, e.req("2026-12-21"))
	_ = e.menu.SetImages(ctx, e.thali.ID, []string{"thali.png"})
	if _, err := e.menu.UpdateItem(ctx, e.thali.ID, menu.ItemInput{Name: "Dal thali", Kind: "thali", PriceCents: 2500, Active: true}); err != nil {
		t.Fatal(err)
	}
	got, err := e.orders.List(ctx, e.userID)
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Days[0].TotalCents != o.Days[0].TotalCents || got[0].Days[0].ItemsCents != 3700 {
		t.Fatalf("order changed after price edit: %+v", got[0].Days[0])
	}
}

func TestModifyAllowedMoreThan24hAndRecalculates(t *testing.T) {
	e := setup(t, "3101")
	ctx := context.Background()
	o, _ := e.orders.Create(ctx, e.userID, e.req("2026-12-22"))
	d, err := e.orders.ModifyDay(ctx, e.userID, o.Days[0].ID, []orders.LineReq{{ItemID: e.paneer.ID, Qty: 3}})
	if err != nil {
		t.Fatal(err)
	}
	if d.ItemsCents != 2700 || d.TotalCents != 3050 || len(d.Lines) != 1 {
		t.Fatalf("modified day = %+v, want items 2700 total 3050", d)
	}
}

func TestModifyLockedWithin24h(t *testing.T) {
	e := setup(t, "3121")
	ctx := context.Background()
	o, _ := e.orders.Create(ctx, e.userID, e.req("2026-12-21"))
	e.now = time.Date(2026, 12, 20, 12, 0, 0, 0, aedt)
	_, err := e.orders.ModifyDay(ctx, e.userID, o.Days[0].ID, []orders.LineReq{{ItemID: e.paneer.ID, Qty: 1}})
	if !errors.Is(err, orders.ErrLocked) {
		t.Fatalf("err = %v, want ErrLocked at exactly 24h", err)
	}
}

func TestCancelFeeTiersAndOnlyThatDayIsCancelled(t *testing.T) {
	cases := []struct {
		name    string
		now     time.Time
		wantFee int
	}{
		{"2 days ahead is free", time.Date(2026, 12, 19, 12, 0, 0, 0, aedt), 0},
		{"20h ahead pays small fee", time.Date(2026, 12, 20, 16, 0, 0, 0, aedt), 370},
		{"5h ahead pays half", time.Date(2026, 12, 21, 7, 0, 0, 0, aedt), 1850},
		{"1h ahead pays all", time.Date(2026, 12, 21, 11, 0, 0, 0, aedt), 3700},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := setup(t, "3121")
			ctx := context.Background()
			o, _ := e.orders.Create(ctx, e.userID, e.req("2026-12-21", "2026-12-22"))
			e.now = tc.now
			res, err := e.orders.CancelDay(ctx, e.userID, o.Days[0].ID)
			if err != nil {
				t.Fatal(err)
			}
			if res.FeeCents != tc.wantFee || res.RefundCents != 3700-tc.wantFee {
				t.Fatalf("result = %+v, want fee %d", res, tc.wantFee)
			}
			got, _ := e.orders.List(ctx, e.userID)
			if got[0].Days[0].Status != "cancelled" || got[0].Days[1].Status != "placed" {
				t.Fatalf("statuses = %s, %s", got[0].Days[0].Status, got[0].Days[1].Status)
			}
		})
	}
}

func TestCancelTooLateAndDoubleCancel(t *testing.T) {
	e := setup(t, "3121")
	ctx := context.Background()
	o, _ := e.orders.Create(ctx, e.userID, e.req("2026-12-21", "2026-12-22"))
	e.now = time.Date(2026, 12, 21, 11, 50, 0, 0, aedt)
	if _, err := e.orders.CancelDay(ctx, e.userID, o.Days[0].ID); !errors.Is(err, billing.ErrTooLate) {
		t.Fatalf("err = %v, want ErrTooLate", err)
	}
	e.now = time.Date(2026, 12, 19, 9, 0, 0, 0, aedt)
	if _, err := e.orders.CancelDay(ctx, e.userID, o.Days[1].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.orders.CancelDay(ctx, e.userID, o.Days[1].ID); !errors.Is(err, orders.ErrNotCancellable) {
		t.Fatalf("err = %v, want ErrNotCancellable", err)
	}
}

func TestOtherCustomersDayIsNotFound(t *testing.T) {
	e := setup(t, "3121")
	ctx := context.Background()
	o, _ := e.orders.Create(ctx, e.userID, e.req("2026-12-22"))
	stranger, _ := e.cust.Upsert(ctx, "mallory@example.com", "M")
	if _, err := e.orders.CancelDay(ctx, stranger.ID, o.Days[0].ID); !errors.Is(err, orders.ErrNotFound) {
		t.Fatalf("cancel: err = %v, want ErrNotFound", err)
	}
	if _, err := e.orders.ModifyDay(ctx, stranger.ID, o.Days[0].ID, []orders.LineReq{{ItemID: e.thali.ID, Qty: 1}}); !errors.Is(err, orders.ErrNotFound) {
		t.Fatalf("modify: err = %v, want ErrNotFound", err)
	}
}

func TestCodCancellationFeeIsOwedAndAppliedToNextOrderOnce(t *testing.T) {
	e := setup(t, "3121")
	ctx := context.Background()
	o, _ := e.orders.Create(ctx, e.userID, e.req("2026-12-21"))
	e.now = time.Date(2026, 12, 21, 7, 0, 0, 0, aedt)
	res, err := e.orders.CancelDay(ctx, e.userID, o.Days[0].ID)
	if err != nil || res.FeeCents != 1850 {
		t.Fatalf("cancel = %+v, %v", res, err)
	}
	u, _ := e.cust.Get(ctx, e.userID)
	if u.OwedCents != 1850 {
		t.Fatalf("owed = %d, want 1850", u.OwedCents)
	}
	q, _ := e.orders.Quote(ctx, e.userID, e.req("2026-12-23"))
	if q.OwedCents != 1850 || q.TotalCents != 3700+1850 {
		t.Fatalf("quote = %+v, want owed 1850 included", q)
	}
	next, err := e.orders.Create(ctx, e.userID, e.req("2026-12-23"))
	if err != nil || next.OwedAppliedCents != 1850 {
		t.Fatalf("create = %+v, %v", next, err)
	}
	u, _ = e.cust.Get(ctx, e.userID)
	if u.OwedCents != 0 {
		t.Fatalf("owed after order = %d, want 0", u.OwedCents)
	}
	again, _ := e.orders.Create(ctx, e.userID, e.req("2026-12-22"))
	if again.OwedAppliedCents != 0 {
		t.Fatalf("owed applied twice: %d", again.OwedAppliedCents)
	}
}

func TestListFlagsWhatTheCustomerCanStillDo(t *testing.T) {
	e := setup(t, "3121")
	ctx := context.Background()
	e.orders.Create(ctx, e.userID, e.req("2026-12-23"))
	e.now = time.Date(2026, 12, 23, 5, 0, 0, 0, aedt)
	got, _ := e.orders.List(ctx, e.userID)
	d := got[0].Days[0]
	if d.CanModify || !d.CanCancel || d.CancelFeeNowCents != 370 {
		t.Fatalf("day flags = modify %v cancel %v fee %d, want false/true/370", d.CanModify, d.CanCancel, d.CancelFeeNowCents)
	}
}

func TestReviewOnlyAfterDeliveryOnceAndForOrderedItem(t *testing.T) {
	e := setup(t, "3121")
	ctx := context.Background()
	o, _ := e.orders.Create(ctx, e.userID, e.req("2026-12-21"))
	dayID := o.Days[0].ID
	if err := e.orders.Review(ctx, e.userID, dayID, e.thali.ID, 5, "great"); !errors.Is(err, orders.ErrNotDelivered) {
		t.Fatalf("before delivery: err = %v, want ErrNotDelivered", err)
	}
	if _, err := e.pool.Exec(ctx, `update order_days set status='delivered' where id=$1`, dayID); err != nil {
		t.Fatal(err)
	}
	if err := e.orders.Review(ctx, e.userID, dayID, e.thali.ID, 5, "great"); err != nil {
		t.Fatal(err)
	}
	if err := e.orders.Review(ctx, e.userID, dayID, e.thali.ID, 4, "again"); !errors.Is(err, orders.ErrInvalid) {
		t.Fatalf("duplicate: err = %v, want ErrInvalid", err)
	}
	other, _ := e.menu.CreateItem(ctx, menu.ItemInput{Name: "Never ordered", Kind: "item", PriceCents: 100, Active: true})
	if err := e.orders.Review(ctx, e.userID, dayID, other.ID, 3, ""); !errors.Is(err, orders.ErrInvalid) {
		t.Fatalf("unordered item: err = %v, want ErrInvalid", err)
	}
	if err := e.orders.Review(ctx, e.userID, dayID, e.paneer.ID, 9, ""); !errors.Is(err, orders.ErrInvalid) {
		t.Fatalf("bad rating: err = %v, want ErrInvalid", err)
	}
}

func TestCancellingEveryDayRestoresCarriedOwedFee(t *testing.T) {
	e := setup(t, "3121")
	ctx := context.Background()
	first, _ := e.orders.Create(ctx, e.userID, e.req("2026-12-21"))
	e.now = time.Date(2026, 12, 21, 7, 0, 0, 0, aedt)
	if _, err := e.orders.CancelDay(ctx, e.userID, first.Days[0].ID); err != nil {
		t.Fatal(err)
	}
	next, err := e.orders.Create(ctx, e.userID, e.req("2026-12-22", "2026-12-23"))
	if err != nil || next.OwedAppliedCents != 1850 {
		t.Fatalf("create = %+v, %v", next, err)
	}
	if _, err := e.orders.CancelDay(ctx, e.userID, next.Days[0].ID); err != nil {
		t.Fatal(err)
	}
	if u, _ := e.cust.Get(ctx, e.userID); u.OwedCents != 0 {
		t.Fatalf("owed = %d while a day of the order is still live, want 0", u.OwedCents)
	}
	if _, err := e.orders.CancelDay(ctx, e.userID, next.Days[1].ID); err != nil {
		t.Fatal(err)
	}
	if u, _ := e.cust.Get(ctx, e.userID); u.OwedCents != 1850 {
		t.Fatalf("owed = %d after the whole order was cancelled, want 1850 restored", u.OwedCents)
	}
}

type routeFixture struct{ km float64 }

func (r *routeFixture) DriveKm(context.Context, billing.Point, billing.Point) (float64, error) {
	return r.km, nil
}

func TestRoadFeeQuotedPerDayAndCheckedBeforePlacement(t *testing.T) {
	ctx := context.Background()
	e := setup(t, "3121")
	st := settings.NewStore(e.pool)
	cfg := settings.Default()
	cfg.Bands[0].MaxKm = 5
	if err := st.Put(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	r := &routeFixture{km: 5}
	e.orders.Router = r
	req := e.req("2026-12-21", "2026-12-22")
	req.RequestID = "road-fee-test-1"
	if _, err := e.orders.Quote(ctx, e.userID, req); !errors.Is(err, customers.ErrVerifyAddress) {
		t.Fatal("accepted legacy postcode coordinates")
	}
	if _, err := e.pool.Exec(ctx, "update addresses set lat=-37.825, lng=144.993 where user_id=$1", e.userID); err != nil {
		t.Fatal(err)
	}
	q, err := e.orders.Quote(ctx, e.userID, req)
	if err != nil || q.TotalCents != 7400 {
		t.Fatal("expected free delivery at 5 km")
	}
	req.ExpectedDelivery = &q.Days[0].DeliveryFeeCents
	expire := func() {
		t.Helper()
		if _, err := e.pool.Exec(ctx, "update addresses set route_checked_at=now()-interval '8 days' where user_id=$1", e.userID); err != nil {
			t.Fatal(err)
		}
	}
	r.km = 5.001
	if cached, err := e.orders.Quote(ctx, e.userID, req); err != nil || cached.TotalCents != 7400 {
		t.Fatal("repeat quote did not use stored driving distance")
	}
	expire()
	if _, err := e.orders.Create(ctx, e.userID, req); !errors.Is(err, orders.ErrDeliveryChanged) {
		t.Fatal("changed delivery charge accepted without review")
	}
	q, err = e.orders.Quote(ctx, e.userID, req)
	if err != nil || q.TotalCents != 8100 {
		t.Fatal("expected two delivery fees")
	}
	req.ExpectedDelivery = &q.Days[0].DeliveryFeeCents
	o, err := e.orders.Create(ctx, e.userID, req)
	if err != nil || len(o.Days) != 2 || o.Days[0].DeliveryFeeCents != 350 || o.Days[1].DeliveryFeeCents != 350 {
		t.Fatal("placed fees differ from quote")
	}
	expire()
	r.km = 15
	if _, err := e.orders.Quote(ctx, e.userID, req); err != nil {
		t.Fatal("minimum applied at exactly 15 km")
	}
	expire()
	r.km = 15.001
	if _, err := e.orders.Quote(ctx, e.userID, req); !errors.Is(err, orders.ErrInvalid) {
		t.Fatal("minimum must use the driving route")
	}
	r.km = 21
	if again, err := e.orders.Create(ctx, e.userID, req); err != nil || again.ID != o.ID {
		t.Fatal("retry repriced an existing order")
	}
}
