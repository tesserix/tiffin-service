package menu_test

import (
	"context"
	"errors"
	"testing"

	"github.com/tesserix/tiffin-service/api/internal/menu"
)

func TestItemKeepsBetweenOneAndFiveImagesInOrder(t *testing.T) {
	svc, id := setup(t)
	ctx := context.Background()
	for n := 1; n <= 5; n++ {
		keys := make([]string, n)
		for i := range keys {
			keys[i] = string(rune('a'+i)) + ".png"
		}
		if err := svc.SetImages(ctx, id, keys); err != nil {
			t.Fatalf("%d images: %v", n, err)
		}
	}
	items, _ := svc.Items(ctx)
	if got := items[0]; len(got.Photos) != 5 || got.Photos[0] != "a.png" || got.Photos[4] != "e.png" || got.PhotoKey != "a.png" {
		t.Fatalf("item = %+v, want five images in order with the first as cover", got)
	}
	if err := svc.SetImages(ctx, id, []string{"c.png", "a.png"}); err != nil {
		t.Fatal(err)
	}
	items, _ = svc.Items(ctx)
	if items[0].PhotoKey != "c.png" || len(items[0].Photos) != 2 {
		t.Fatalf("reordering did not change the cover: %+v", items[0])
	}
}

func TestImageRulesRejectBadSets(t *testing.T) {
	svc, id := setup(t) // the item is active
	ctx := context.Background()
	six := []string{"1.png", "2.png", "3.png", "4.png", "5.png", "6.png"}
	cases := map[string]struct {
		keys []string
		want error
	}{
		"six images":          {six, menu.ErrTooManyImages},
		"none on active item": {nil, menu.ErrNeedsImage},
		"duplicate":           {[]string{"a.png", "a.png"}, menu.ErrInvalid},
		"path traversal":      {[]string{"../x.png"}, menu.ErrInvalid},
		"empty key":           {[]string{""}, menu.ErrInvalid},
	}
	for name, tc := range cases {
		if err := svc.SetImages(ctx, id, tc.keys); !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v, want %v", name, err, tc.want)
		}
	}
	if err := svc.SetImages(ctx, "00000000-0000-0000-0000-000000000000", []string{"a.png"}); !errors.Is(err, menu.ErrNotFound) {
		t.Errorf("unknown item: err = %v", err)
	}
}

func TestInactiveItemMayHaveNoImagesYet(t *testing.T) {
	svc, _ := setup(t)
	ctx := context.Background()
	draft, _ := svc.CreateItem(ctx, menu.ItemInput{Name: "Draft", Kind: "item", PriceCents: 500, Active: false})
	if err := svc.SetImages(ctx, draft.ID, nil); err != nil {
		t.Fatalf("a draft can be saved without images: %v", err)
	}
	if err := menu.CheckImageCount(0, true); !errors.Is(err, menu.ErrNeedsImage) {
		t.Fatalf("an item for sale needs an image: %v", err)
	}
	if err := menu.CheckImageCount(6, false); !errors.Is(err, menu.ErrTooManyImages) {
		t.Fatalf("six is too many even for a draft: %v", err)
	}
}

func TestCustomerMenuCarriesEveryImage(t *testing.T) {
	svc, id := setup(t)
	ctx := context.Background()
	_ = svc.SetImages(ctx, id, []string{"a.png", "b.png"})
	_ = svc.SetDay(ctx, "2026-12-21", []string{id})
	days, err := svc.CustomerMenu(ctx)
	if err != nil || len(days) != 1 || len(days[0].Items[0].Photos) != 2 || days[0].Items[0].PhotoKey != "a.png" {
		t.Fatalf("menu = %+v, %v", days, err)
	}
}
