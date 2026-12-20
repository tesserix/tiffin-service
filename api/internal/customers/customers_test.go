package customers_test

import (
	"context"
	"errors"
	"testing"

	"github.com/tesserix/tiffin-service/api/internal/customers"
	"github.com/tesserix/tiffin-service/api/internal/settings"
	"github.com/tesserix/tiffin-service/api/internal/testdb"
)

func newSvc(t *testing.T) *customers.Service {
	t.Helper()
	pool := testdb.New(t)
	return customers.NewService(pool, settings.NewStore(pool), customers.DevGeocoder{})
}

func TestUpsertIsIdempotentAndKeepsOneUserPerEmail(t *testing.T) {
	svc := newSvc(t)
	ctx := context.Background()
	a, err := svc.Upsert(ctx, "Asha@Example.com", "Asha")
	if err != nil {
		t.Fatal(err)
	}
	b, err := svc.Upsert(ctx, "asha@example.com", "Asha K")
	if err != nil {
		t.Fatal(err)
	}
	if a.ID != b.ID || b.Email != "asha@example.com" {
		t.Fatalf("got %+v and %+v, want one user with lower-cased email", a, b)
	}
}

func TestSetAddressStoresDistanceFromKitchen(t *testing.T) {
	svc := newSvc(t)
	ctx := context.Background()
	u, _ := svc.Upsert(ctx, "a@example.com", "A")
	addr, err := svc.SetAddress(ctx, u.ID, customers.AddressInput{Line1: "1 Swan St", Suburb: "Richmond", Postcode: "3121"})
	if err != nil {
		t.Fatal(err)
	}
	if addr.DistanceKm < 1 || addr.DistanceKm > 6 {
		t.Fatalf("richmond distance = %.2f km, want 1-6", addr.DistanceKm)
	}
	far, err := svc.SetAddress(ctx, u.ID, customers.AddressInput{Line1: "2 High St", Suburb: "Cranbourne", Postcode: "3977"})
	if err != nil {
		t.Fatal(err)
	}
	if far.DistanceKm <= 20 {
		t.Fatalf("cranbourne distance = %.2f km, want > 20", far.DistanceKm)
	}
}

func TestSetAddressRejectsUnknownPostcodeAndBlankLine(t *testing.T) {
	svc := newSvc(t)
	ctx := context.Background()
	u, _ := svc.Upsert(ctx, "a@example.com", "A")
	if _, err := svc.SetAddress(ctx, u.ID, customers.AddressInput{Line1: "1 X St", Suburb: "Nowhere", Postcode: "0000"}); !errors.Is(err, customers.ErrUnserviceable) {
		t.Fatalf("err = %v, want ErrUnserviceable", err)
	}
	if _, err := svc.SetAddress(ctx, u.ID, customers.AddressInput{Line1: " ", Suburb: "Richmond", Postcode: "3121"}); !errors.Is(err, customers.ErrInvalid) {
		t.Fatalf("err = %v, want ErrInvalid", err)
	}
}

func TestAdminAllowlist(t *testing.T) {
	svc := newSvc(t)
	ctx := context.Background()
	if err := svc.EnsureAdmins(ctx, []string{"Samyak.Rout@gmail.com"}); err != nil {
		t.Fatal(err)
	}
	if ok, _ := svc.IsAdmin(ctx, "samyak.rout@gmail.com"); !ok {
		t.Fatal("allowlisted email should be admin")
	}
	if ok, _ := svc.IsAdmin(ctx, "other@gmail.com"); ok {
		t.Fatal("other email must not be admin")
	}
}
