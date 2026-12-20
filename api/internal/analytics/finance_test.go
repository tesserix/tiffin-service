package analytics_test

import (
	"context"
	"testing"

	"github.com/tesserix/tiffin-service/api/internal/analytics"
	"github.com/tesserix/tiffin-service/api/internal/testdb"
)

func TestFinanceSeparatesSalesFeesCashAndPointsLiability(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	var uid, oid string
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(pool.QueryRow(ctx, `insert into users (email, owed_cents) values ('a@x.com', 500) returning id`).Scan(&uid))
	must(pool.QueryRow(ctx, `insert into orders (user_id, payment_method) values ($1,'cod') returning id`, uid).Scan(&oid))
	day := func(date, status string, items, fee, total, cancelFee int) {
		t.Helper()
		_, err := pool.Exec(ctx, `insert into order_days (order_id, day, deliver_at, status, items_cents, delivery_fee_cents, total_cents, cancel_fee_cents, address_text, distance_km)
			values ($1,$2::date,now(),$3,$4,$5,$6,$7,'x',1)`, oid, date, status, items, fee, total, cancelFee)
		must(err)
	}
	day("2026-12-18", "delivered", 2000, 350, 2350, 0)
	day("2026-12-19", "delivered", 1000, 0, 1000, 0)
	day("2026-12-19", "cancelled", 1800, 200, 2000, 500)
	day("2026-12-22", "placed", 1500, 0, 1500, 0)
	day("2026-12-30", "placed", 9999, 0, 9999, 0) // upcoming, outside the range
	for _, l := range []struct {
		delta  int
		reason string
	}{{169, "earn"}, {-400, "redeem"}, {400, "refund"}, {50, "adjust"}} {
		_, err := pool.Exec(ctx, `insert into points_ledger (user_id, delta, reason, created_at) values ($1,$2,$3,'2026-12-19 10:00+11')`, uid, l.delta, l.reason)
		must(err)
	}

	f, err := analytics.NewService(pool).Finance(ctx, "2026-12-15", "2026-12-25", 1)
	if err != nil {
		t.Fatal(err)
	}
	if f.DeliveredDays != 2 || f.FoodCents != 3000 || f.DeliveryFeeCents != 350 || f.SalesCents != 3350 {
		t.Fatalf("sales = %+v", f)
	}
	if f.CancelFeesCents != 500 || f.FeesOwedCents != 500 {
		t.Fatalf("fees = %+v", f)
	}
	if f.CashToCollectCents != 1500+9999 {
		t.Fatalf("cash to collect = %d, want every live day incl. upcoming (11499)", f.CashToCollectCents)
	}
	if f.PointsIssued != 169 || f.PointsAdjusted != 50 || f.PointsRedeemed != 400 || f.PointsRefunded != 400 || f.PointsOutstanding != 219 || f.PointsLiabilityCents != 219 {
		t.Fatalf("points = %+v", f)
	}
	if len(f.PerDay) != 2 || f.PerDay[0].Date != "2026-12-18" || f.PerDay[0].SalesCents != 2350 {
		t.Fatalf("per day = %+v", f.PerDay)
	}
}

func TestFinanceRejectsABadRange(t *testing.T) {
	if _, err := analytics.NewService(testdb.New(t)).Finance(context.Background(), "2026-12-25", "2026-12-15", 1); err == nil {
		t.Fatal("expected an error for from after to")
	}
}
