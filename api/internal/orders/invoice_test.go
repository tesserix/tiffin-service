package orders_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/tesserix/tiffin-service/api/internal/orders"
)

func TestConcurrentCheckoutAndInvoice(t *testing.T) {
	e := setup(t, "3101")
	ctx := t.Context()
	req := e.req("2026-12-21", "2026-12-22")
	req.RequestID = "fixture-checkout-1234"
	type result struct {
		o   orders.Order
		err error
	}
	results := make(chan result, 4)
	for range 4 {
		go func() {
			o, err := e.orders.Create(ctx, e.userID, req)
			results <- result{o, err}
		}()
	}
	var order orders.Order
	for range 4 {
		r := <-results
		if r.err != nil || (order.ID != "" && order.ID != r.o.ID) {
			t.Fatalf("checkout retry failed: %v", r.err)
		}
		order = r.o
	}
	req.Days[0].Lines[0].Qty++
	if _, err := e.orders.Create(ctx, e.userID, req); !errors.Is(err, orders.ErrRequestConflict) {
		t.Fatalf("changed basket: %v", err)
	}
	deliver := func(i int) {
		t.Helper()
		if _, err := e.pool.Exec(ctx, "update order_days set status='delivered' where id=$1", order.Days[i].ID); err != nil {
			t.Fatal(err)
		}
	}
	deliver(0)
	if _, err := e.orders.Invoice(ctx, e.userID, order.ID); !errors.Is(err, orders.ErrNotFound) {
		t.Fatal("partial order invoiced")
	}
	deliver(1)
	first, err := e.orders.Invoice(ctx, e.userID, order.ID)
	if err != nil || !bytes.HasPrefix(first, []byte("%PDF-")) {
		t.Fatalf("missing invoice: %v", err)
	}
	deliver(1)
	if _, err := e.pool.Exec(ctx, "update users set name='Changed' where id=$1", e.userID); err != nil {
		t.Fatal(err)
	}
	again, err := e.orders.Invoice(ctx, e.userID, order.ID)
	if err != nil || !bytes.Equal(first, again) {
		t.Fatal("invoice changed on retry")
	}
	if _, err := e.orders.Invoice(ctx, order.ID, order.ID); !errors.Is(err, orders.ErrNotFound) {
		t.Fatal("another customer can access invoice")
	}
	if dest := os.Getenv("INVOICE_FIXTURE"); dest != "" {
		if err := os.WriteFile(dest, first, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

type sink map[string]string

func (s sink) Put(_ context.Context, key, _ string, r io.Reader) error {
	b, err := io.ReadAll(r)
	s[key] = string(b)
	return err
}

func TestArchiveRetries(t *testing.T) {
	e := setup(t, "3101")
	ctx := t.Context()
	o, err := e.orders.Create(ctx, e.userID, e.req("2026-12-21"))
	if err != nil {
		t.Fatal(err)
	}
	out := sink{}
	if err := e.orders.Archive(ctx, out); err != nil || len(out) != 1 {
		t.Fatalf("order not archived: %v", err)
	}
	if _, err := e.pool.Exec(ctx, "update order_days set status='delivered' where order_id=$1", o.ID); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := e.orders.Archive(ctx, out); err != nil {
			t.Fatal(err)
		}
	}
	if len(out) != 3 || !strings.HasPrefix(out["orders/"+o.ID+"/invoice.pdf"], "%PDF") {
		t.Fatal("expected two revisions and one PDF")
	}
}

func TestCustomerNotificationEvents(t *testing.T) {
	e := setup(t, "3101")
	ctx := t.Context()
	req := e.req("2026-12-21", "2026-12-22")
	req.RequestID = "notification-fixture"
	o, err := e.orders.Create(ctx, e.userID, req)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.orders.Create(ctx, e.userID, req); err != nil {
		t.Fatal(err)
	}
	for _, status := range []string{"accepted", "accepted", "preparing", "ready", "out_for_delivery", "delivered"} {
		if _, err := e.pool.Exec(ctx, "update order_days set status=$2 where id=$1", o.Days[0].ID, status); err != nil {
			t.Fatal(err)
		}
	}
	var events string
	if err := e.pool.QueryRow(ctx, "select string_agg(payload->>'event',',' order by id) from delivery_outbox").Scan(&events); err != nil {
		t.Fatal(err)
	}
	if events != "placed,accepted,out_for_delivery,delivered" {
		t.Fatalf("incorrect events: %s", events)
	}
}
