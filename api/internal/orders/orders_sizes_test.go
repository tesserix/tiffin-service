package orders_test

import (
	"context"
	"errors"
	"testing"

	"github.com/tesserix/tiffin-service/api/internal/menu"
	"github.com/tesserix/tiffin-service/api/internal/orders"
)

func sizedThali(t *testing.T, e *env) {
	t.Helper()
	in := func(size string, price, qty int) menu.SizeInput {
		s := menu.SizeInput{Size: size, PriceCents: price}
		s.Components = append(s.Components, struct {
			ItemID string `json:"item_id"`
			Qty    int    `json:"qty"`
		}{e.paneer.ID, qty})
		return s
	}
	if err := e.menu.SetSizes(context.Background(), e.thali.ID, []menu.SizeInput{in("small", 1200, 1), in("large", 1900, 2)}); err != nil {
		t.Fatal(err)
	}
}

func lineReq(e *env, size string, qty int) orders.CreateReq {
	return orders.CreateReq{PaymentMethod: "cod", Days: []orders.DayReq{{Date: "2026-12-21", Lines: []orders.LineReq{{ItemID: e.thali.ID, Size: size, Qty: qty}}}}}
}

func TestSizedThaliIsPricedAndNamedBySize(t *testing.T) {
	e := setup(t, "3121")
	sizedThali(t, e)
	ctx := context.Background()
	o, err := e.orders.Create(ctx, e.userID, orders.CreateReq{PaymentMethod: "cod", Days: []orders.DayReq{{Date: "2026-12-21", Lines: []orders.LineReq{
		{ItemID: e.thali.ID, Size: "small", Qty: 2}, {ItemID: e.thali.ID, Size: "large", Qty: 1}}}}})
	if err != nil {
		t.Fatal(err)
	}
	d := o.Days[0]
	if d.ItemsCents != 2*1200+1900 {
		t.Fatalf("items = %d, want 4300", d.ItemsCents)
	}
	names := map[string]int{}
	for _, l := range d.Lines {
		names[l.Name] = l.UnitPriceCents
	}
	if names["Dal thali (Small)"] != 1200 || names["Dal thali (Large)"] != 1900 {
		t.Fatalf("lines = %v, want size in the name and size price", names)
	}
}

func TestSizedThaliRequiresAValidSize(t *testing.T) {
	e := setup(t, "3121")
	sizedThali(t, e)
	ctx := context.Background()
	for _, size := range []string{"", "medium", "huge"} {
		if _, err := e.orders.Quote(ctx, e.userID, lineReq(e, size, 1)); !errors.Is(err, orders.ErrInvalid) {
			t.Errorf("size %q: err = %v, want ErrInvalid", size, err)
		}
	}
	paneer := orders.CreateReq{PaymentMethod: "cod", Days: []orders.DayReq{{Date: "2026-12-21", Lines: []orders.LineReq{{ItemID: e.paneer.ID, Size: "small", Qty: 1}}}}}
	if _, err := e.orders.Quote(ctx, e.userID, paneer); !errors.Is(err, orders.ErrInvalid) {
		t.Errorf("size on a single item: err = %v, want ErrInvalid", err)
	}
	dup := orders.CreateReq{PaymentMethod: "cod", Days: []orders.DayReq{{Date: "2026-12-21", Lines: []orders.LineReq{
		{ItemID: e.thali.ID, Size: "small", Qty: 1}, {ItemID: e.thali.ID, Size: "small", Qty: 1}}}}}
	if _, err := e.orders.Quote(ctx, e.userID, dup); !errors.Is(err, orders.ErrInvalid) {
		t.Errorf("same size twice: err = %v, want ErrInvalid", err)
	}
}

func TestPriceChangeDoesNotTouchPlacedSizedOrder(t *testing.T) {
	e := setup(t, "3121")
	sizedThali(t, e)
	ctx := context.Background()
	o, err := e.orders.Create(ctx, e.userID, lineReq(e, "large", 1))
	if err != nil {
		t.Fatal(err)
	}
	sizedThali := []menu.SizeInput{{Size: "large", PriceCents: 2500, Components: []struct {
		ItemID string `json:"item_id"`
		Qty    int    `json:"qty"`
	}{{e.paneer.ID, 2}}}}
	if err := e.menu.SetSizes(ctx, e.thali.ID, sizedThali); err != nil {
		t.Fatal(err)
	}
	list, err := e.orders.List(ctx, e.userID)
	if err != nil || len(list) != 1 || list[0].ID != o.ID || list[0].Days[0].ItemsCents != 1900 {
		t.Fatalf("placed order = %+v, %v; want it to stay 1900", list, err)
	}
}
