package menu_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/tesserix/tiffin-service/api/internal/menu"
	"github.com/tesserix/tiffin-service/api/internal/settings"
	"github.com/tesserix/tiffin-service/api/internal/testdb"
)

var now = time.Date(2026, 12, 20, 9, 0, 0, 0, time.FixedZone("AEDT", 11*3600))

func setup(t *testing.T) (*menu.Service, string) {
	t.Helper()
	pool := testdb.New(t)
	svc := menu.NewService(menu.NewStore(pool), settings.NewStore(pool), func() time.Time { return now })
	item, err := svc.CreateItem(context.Background(), menu.ItemInput{Name: "Dal thali", Kind: "thali", PriceCents: 1400, Active: true})
	if err != nil {
		t.Fatalf("create item: %v", err)
	}
	return svc, item.ID
}

func TestCustomerSeesOnlyFourteenDaysFromToday(t *testing.T) {
	svc, id := setup(t)
	ctx := context.Background()
	for _, day := range []string{"2026-12-20", "2026-12-21", "2027-01-02", "2027-01-03", "2027-01-18"} {
		if err := svc.SetDay(ctx, day, []string{id}); err != nil {
			t.Fatalf("publish %s: %v", day, err)
		}
	}
	got, err := svc.CustomerMenu(ctx)
	if err != nil {
		t.Fatalf("customer menu: %v", err)
	}
	var days []string
	for _, d := range got {
		days = append(days, d.Date)
	}
	want := []string{"2026-12-20", "2026-12-21", "2027-01-02"}
	if len(days) != len(want) {
		t.Fatalf("days = %v, want %v", days, want)
	}
	for i := range want {
		if days[i] != want[i] {
			t.Fatalf("days = %v, want %v", days, want)
		}
	}
}

func TestOwnerCannotPublishPastOrBeyondThirtyDays(t *testing.T) {
	svc, id := setup(t)
	ctx := context.Background()
	if err := svc.SetDay(ctx, "2026-12-19", []string{id}); !errors.Is(err, menu.ErrOutsideHorizon) {
		t.Fatalf("yesterday: err = %v, want ErrOutsideHorizon", err)
	}
	if err := svc.SetDay(ctx, "2027-01-19", []string{id}); !errors.Is(err, menu.ErrOutsideHorizon) {
		t.Fatalf("day 30: err = %v, want ErrOutsideHorizon", err)
	}
	if err := svc.SetDay(ctx, "2027-01-18", []string{id}); err != nil {
		t.Fatalf("day 29 should publish: %v", err)
	}
}

func TestInactiveItemsHiddenFromCustomersAndPriceChangeShows(t *testing.T) {
	svc, id := setup(t)
	ctx := context.Background()
	other, err := svc.CreateItem(ctx, menu.ItemInput{Name: "Paneer", Kind: "item", PriceCents: 900, Active: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SetDay(ctx, "2026-12-21", []string{id, other.ID}); err != nil {
		t.Fatal(err)
	}
	_ = svc.SetImages(ctx, id, []string{"dal.png"})
	if _, err := svc.UpdateItem(ctx, id, menu.ItemInput{Name: "Dal thali", Kind: "thali", PriceCents: 1550, Active: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateItem(ctx, other.ID, menu.ItemInput{Name: "Paneer", Kind: "item", PriceCents: 900, Active: false}); err != nil {
		t.Fatal(err)
	}
	got, err := svc.CustomerMenu(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || len(got[0].Items) != 1 {
		t.Fatalf("menu = %+v, want one day with one item", got)
	}
	if got[0].Items[0].PriceCents != 1550 {
		t.Fatalf("price = %d, want 1550", got[0].Items[0].PriceCents)
	}
}

func TestSetDayRejectsUnknownItem(t *testing.T) {
	svc, _ := setup(t)
	err := svc.SetDay(context.Background(), "2026-12-21", []string{"00000000-0000-0000-0000-000000000000"})
	if !errors.Is(err, menu.ErrUnknownItem) {
		t.Fatalf("err = %v, want ErrUnknownItem", err)
	}
}

func TestSetDayReplacesPreviousSelection(t *testing.T) {
	svc, id := setup(t)
	ctx := context.Background()
	if err := svc.SetDay(ctx, "2026-12-21", []string{id}); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetDay(ctx, "2026-12-21", nil); err != nil {
		t.Fatal(err)
	}
	got, err := svc.CustomerMenu(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("menu = %+v, want empty after clearing the day", got)
	}
}

func TestItemValidation(t *testing.T) {
	svc, _ := setup(t)
	for name, in := range map[string]menu.ItemInput{
		"blank name":     {Name: " ", Kind: "item", PriceCents: 100},
		"bad kind":       {Name: "x", Kind: "combo", PriceCents: 100},
		"negative price": {Name: "x", Kind: "item", PriceCents: -1},
	} {
		if _, err := svc.CreateItem(context.Background(), in); !errors.Is(err, menu.ErrInvalid) {
			t.Fatalf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
}

func TestPublicPhotoNamespace(t *testing.T) {
	for _, key := range []string{"private/payid/fixture.png", "..", "private%2Ffixture", "a\\b"} {
		if menu.PublicPhotoKey(key) {
			t.Fatal("private or ambiguous photo key allowed")
		}
	}
}
