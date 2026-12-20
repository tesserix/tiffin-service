package menu_test

import (
	"context"
	"errors"
	"testing"

	"github.com/tesserix/tiffin-service/api/internal/menu"
)

func sizeIn(size string, price int, comps ...[2]any) menu.SizeInput {
	in := menu.SizeInput{Size: size, PriceCents: price}
	for _, c := range comps {
		in.Components = append(in.Components, struct {
			ItemID string `json:"item_id"`
			Qty    int    `json:"qty"`
		}{c[0].(string), c[1].(int)})
	}
	return in
}

func TestThaliSizesStoreComponentsAndKeepFromPrice(t *testing.T) {
	svc, thali := setup(t)
	ctx := context.Background()
	roti, _ := svc.CreateItem(ctx, menu.ItemInput{Name: "Roti", Kind: "item", PriceCents: 100, Active: true})
	dal, _ := svc.CreateItem(ctx, menu.ItemInput{Name: "Dal", Kind: "item", PriceCents: 500, Active: true})
	err := svc.SetSizes(ctx, thali, []menu.SizeInput{
		sizeIn("large", 1800, [2]any{roti.ID, 4}, [2]any{dal.ID, 2}),
		sizeIn("small", 1200, [2]any{roti.ID, 2}, [2]any{dal.ID, 1}),
	})
	if err != nil {
		t.Fatal(err)
	}
	items, _ := svc.Items(ctx)
	var got menu.Item
	for _, it := range items {
		if it.ID == thali {
			got = it
		}
	}
	if got.PriceCents != 1200 || len(got.Sizes) != 2 || got.Sizes[0].Size != "small" || got.Sizes[1].Size != "large" {
		t.Fatalf("thali = %+v, want from-price 1200 and sizes small then large", got)
	}
	if c := got.Sizes[1].Components; len(c) != 2 || c[0].Name != "Dal" || c[0].Qty != 2 || c[1].Name != "Roti" || c[1].Qty != 4 {
		t.Fatalf("large components = %+v", c)
	}
	if err := svc.SetSizes(ctx, thali, []menu.SizeInput{sizeIn("medium", 1500, [2]any{roti.ID, 3})}); err != nil {
		t.Fatalf("replace: %v", err)
	}
	items, _ = svc.Items(ctx)
	for _, it := range items {
		if it.ID == thali && (len(it.Sizes) != 1 || it.PriceCents != 1500) {
			t.Fatalf("sizes were not replaced: %+v", it)
		}
	}
}

func TestThaliSizeRules(t *testing.T) {
	svc, thali := setup(t)
	ctx := context.Background()
	roti, _ := svc.CreateItem(ctx, menu.ItemInput{Name: "Roti", Kind: "item", PriceCents: 100, Active: true})
	other, _ := svc.CreateItem(ctx, menu.ItemInput{Name: "Other thali", Kind: "thali", PriceCents: 900, Active: true})
	bad := map[string][]menu.SizeInput{
		"no sizes":       nil,
		"unknown size":   {sizeIn("huge", 1000, [2]any{roti.ID, 1})},
		"duplicate size": {sizeIn("small", 1000, [2]any{roti.ID, 1}), sizeIn("small", 1100, [2]any{roti.ID, 1})},
		"no components":  {sizeIn("small", 1000)},
		"zero qty":       {sizeIn("small", 1000, [2]any{roti.ID, 0})},
		"qty over 20":    {sizeIn("small", 1000, [2]any{roti.ID, 21})},
		"negative price": {sizeIn("small", -1, [2]any{roti.ID, 1})},
		"repeated item":  {sizeIn("small", 1000, [2]any{roti.ID, 1}, [2]any{roti.ID, 2})},
		"itself":         {sizeIn("small", 1000, [2]any{thali, 1})},
		"thali as part":  {sizeIn("small", 1000, [2]any{other.ID, 1})},
		"unknown item":   {sizeIn("small", 1000, [2]any{"00000000-0000-0000-0000-000000000000", 1})},
	}
	for name, in := range bad {
		if err := svc.SetSizes(ctx, thali, in); !errors.Is(err, menu.ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
	if err := svc.SetSizes(ctx, roti.ID, []menu.SizeInput{sizeIn("small", 1000, [2]any{other.ID, 1})}); !errors.Is(err, menu.ErrInvalid) {
		t.Errorf("sizes on a single item: err = %v", err)
	}
	if err := svc.SetSizes(ctx, "00000000-0000-0000-0000-000000000000", []menu.SizeInput{sizeIn("small", 1000, [2]any{roti.ID, 1})}); !errors.Is(err, menu.ErrNotFound) {
		t.Errorf("unknown thali: err = %v", err)
	}
}

func TestChangingAThaliToASingleItemDropsItsSizes(t *testing.T) {
	svc, thali := setup(t)
	ctx := context.Background()
	roti, _ := svc.CreateItem(ctx, menu.ItemInput{Name: "Roti", Kind: "item", PriceCents: 100, Active: true})
	if err := svc.SetSizes(ctx, thali, []menu.SizeInput{sizeIn("small", 1200, [2]any{roti.ID, 2})}); err != nil {
		t.Fatal(err)
	}
	_ = svc.SetImages(ctx, thali, []string{"a.png"})
	if _, err := svc.UpdateItem(ctx, thali, menu.ItemInput{Name: "Dal", Kind: "item", PriceCents: 900, Active: true}); err != nil {
		t.Fatal(err)
	}
	items, _ := svc.Items(ctx)
	for _, it := range items {
		if it.ID == thali && len(it.Sizes) != 0 {
			t.Fatalf("sizes survived the kind change: %+v", it.Sizes)
		}
	}
}

func TestEveryDayCarriesTheThaliSizes(t *testing.T) {
	svc, thali := setup(t)
	ctx := context.Background()
	roti, _ := svc.CreateItem(ctx, menu.ItemInput{Name: "Roti", Kind: "item", PriceCents: 100, Active: true})
	if err := svc.SetSizes(ctx, thali, []menu.SizeInput{sizeIn("small", 1200, [2]any{roti.ID, 2})}); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"2026-12-21", "2026-12-22", "2026-12-23"} {
		if err := svc.SetDay(ctx, d, []string{thali}); err != nil {
			t.Fatal(err)
		}
	}
	days, err := svc.CustomerMenu(ctx)
	if err != nil || len(days) != 3 {
		t.Fatalf("menu = %v, %v", days, err)
	}
	for _, d := range days {
		if len(d.Items[0].Sizes) != 1 || d.Items[0].Sizes[0].Components[0].Qty != 2 {
			t.Fatalf("%s: sizes = %+v, want the thali's sizes on every day", d.Date, d.Items[0].Sizes)
		}
	}
}
