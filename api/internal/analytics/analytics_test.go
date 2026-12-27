package analytics_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/tesserix/tiffin-service/api/internal/analytics"
	"github.com/tesserix/tiffin-service/api/internal/customers"
	"github.com/tesserix/tiffin-service/api/internal/menu"
	"github.com/tesserix/tiffin-service/api/internal/orders"
	"github.com/tesserix/tiffin-service/api/internal/settings"
	"github.com/tesserix/tiffin-service/api/internal/testdb"
)

func TestOverviewCustomerAuditAndReviews(t *testing.T) {
	pool := testdb.New(t)
	now := time.Date(2026, 12, 20, 8, 0, 0, 0, time.FixedZone("AEDT", 11*3600))
	clock := func() time.Time { return now }
	st := settings.NewStore(pool)
	m := menu.NewService(menu.NewStore(pool), st, clock)
	c := customers.NewService(pool, st, customers.DevGeocoder{})
	o := orders.NewService(pool, st, clock)
	a := analytics.NewService(pool)
	ctx := context.Background()

	thali, _ := m.CreateItem(ctx, menu.ItemInput{Name: "Dal thali", Kind: "thali", PriceCents: 1000, Active: true})
	paneer, _ := m.CreateItem(ctx, menu.ItemInput{Name: "Paneer", Kind: "item", PriceCents: 500, Active: true})
	for _, d := range []string{"2026-12-21", "2026-12-22", "2026-12-23"} {
		_ = m.SetDay(ctx, d, []string{thali.ID, paneer.ID})
	}
	place := func(email string, item menu.Item, dates ...string) orders.Order {
		u, _ := c.Upsert(ctx, email, email)
		_, _ = c.UpdateProfile(ctx, u.ID, email, "0400555123")
		_, _ = c.SetAddress(ctx, u.ID, customers.AddressInput{Line1: "1", Suburb: "X", Postcode: "3121"})
		req := orders.CreateReq{PaymentMethod: "cod"}
		for _, d := range dates {
			req.Days = append(req.Days, orders.DayReq{Date: d, Lines: []orders.LineReq{{ItemID: item.ID, Qty: 1}}})
		}
		ord, err := o.Create(ctx, u.ID, req)
		if err != nil {
			t.Fatal(err)
		}
		return ord
	}
	asha := place("asha@x.com", thali, "2026-12-21", "2026-12-22", "2026-12-23")
	ben := place("ben@x.com", thali, "2026-12-21")
	place("cy@x.com", paneer, "2026-12-22")

	now = time.Date(2026, 12, 21, 7, 0, 0, 0, time.FixedZone("AEDT", 11*3600))
	benUser, _ := c.Upsert(ctx, "ben@x.com", "")
	if _, err := o.CancelDay(ctx, benUser.ID, ben.Days[0].ID); err != nil {
		t.Fatal(err)
	}
	ashaUser, _ := c.Upsert(ctx, "asha@x.com", "")
	if _, err := pool.Exec(ctx, `update order_days set status = 'delivered' where id = $1`, asha.Days[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := o.Review(ctx, ashaUser.ID, asha.Days[0].ID, thali.ID, 4, "tasty"); err != nil {
		t.Fatal(err)
	}

	ov, err := a.Overview(ctx, "2026-12-21", "2026-12-23")
	if err != nil {
		t.Fatal(err)
	}
	if ov.Orders != 4 || ov.Customers != 2 || ov.CancelledDays != 1 || ov.CancelFeeCents != 500 {
		t.Fatalf("overview = %+v", ov)
	}
	if ov.NewCustomers != 2 || ov.ReturningCustomers != 0 {
		t.Fatalf("new/returning = %d/%d, want 2/0", ov.NewCustomers, ov.ReturningCustomers)
	}
	if len(ov.PerDay) != 3 || ov.PerDay[0].Date != "2026-12-21" || ov.PerDay[0].Orders != 1 {
		t.Fatalf("per day = %+v", ov.PerDay)
	}
	var top analytics.ItemStat
	for _, it := range ov.TopItems {
		if it.Name == "Dal thali" {
			top = it
		}
	}
	if top.Orders != 3 || top.Customers != 1 || top.Reorders != 2 || top.Reviews != 1 || top.AvgRating != 4 {
		t.Fatalf("dal thali stat = %+v, want 3 orders by 1 customer (2 reorders) rated 4", top)
	}

	audit, err := a.Customers(ctx)
	if err != nil || len(audit) != 3 {
		t.Fatalf("audit = %d, %v", len(audit), err)
	}
	for _, row := range audit {
		if row.EmailMasked == "b***@x***.com" && (row.Cancelled != 1 || row.OwedCents != 500) {
			t.Fatalf("ben audit = %+v", row)
		}
		if row.EmailMasked == "a***@x***.com" && (row.Orders != 3 || row.SpentCents != 3000) {
			t.Fatalf("asha audit = %+v", row)
		}
	}
	raw, _ := json.Marshal(audit)
	for _, leak := range []string{"asha@x.com", "ben@x.com", "cy@x.com", "0400"} {
		if strings.Contains(string(raw), leak) {
			t.Fatalf("customer audit leaks %q: %s", leak, raw)
		}
	}
	revs, err := a.Reviews(ctx)
	if err != nil || len(revs) != 1 || revs[0].Comment != "tasty" || revs[0].ItemName != "Dal thali" {
		t.Fatalf("reviews = %+v, %v", revs, err)
	}
}
