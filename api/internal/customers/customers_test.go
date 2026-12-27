package customers_test

import (
	"context"
	"errors"
	"testing"

	"github.com/tesserix/tiffin-service/api/internal/billing"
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

func TestRevealReturnsFullContactAndIsAudited(t *testing.T) {
	pool := testdb.New(t)
	svc := customers.NewService(pool, settings.NewStore(pool), customers.DevGeocoder{})
	ctx := context.Background()
	admin, _ := svc.Upsert(ctx, "owner@example.com", "Owner")
	u, _ := svc.Upsert(ctx, "asha@example.com", "Asha Kapoor")
	_, _ = svc.UpdateProfile(ctx, u.ID, "Asha Kapoor", "0400111222")
	_, _ = svc.SetAddress(ctx, u.ID, customers.AddressInput{Line1: "1 Swan St", Suburb: "Richmond", Postcode: "3121"})
	got, err := svc.Reveal(ctx, admin.ID, u.ID)
	if err != nil || got.Email != "asha@example.com" || got.Phone != "0400111222" || got.Address != "1 Swan St, Richmond 3121" {
		t.Fatalf("reveal = %+v, %v", got, err)
	}
	var n int
	_ = pool.QueryRow(ctx, `select count(*) from pii_access where subject_kind = 'customer' and subject_id::text = $1`, u.ID).Scan(&n)
	if n != 1 {
		t.Fatalf("audit rows = %d, want 1", n)
	}
	if _, err := svc.Reveal(ctx, admin.ID, "00000000-0000-0000-0000-000000000000"); !errors.Is(err, customers.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

type routedAddress struct{}

func (routedAddress) Locate(context.Context, string, string, string) (billing.Point, error) {
	return billing.Point{Lat: -37.814, Lng: 144.964}, nil
}

func (routedAddress) DriveKm(context.Context, billing.Point, billing.Point) (float64, error) {
	return 12.001, nil
}

func TestSaveUsesDrivingDistanceBeyondDemoPostcodes(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	s := customers.NewService(pool, settings.NewStore(pool), routedAddress{})
	u, err := s.Upsert(ctx, "drive@example.test", "Test")
	if err != nil {
		t.Fatal(err)
	}
	a, err := s.SetAddress(ctx, u.ID, customers.AddressInput{Line1: "1 Test Road", Suburb: "Box Hill", Postcode: "3128"})
	if err != nil || a.DistanceKm != 12.001 {
		t.Fatalf("expected 12.001 km by road, got %v, err=%v", a.DistanceKm, err)
	}
	saved, err := s.Address(ctx, u.ID)
	if err != nil || saved.DistanceKm != a.DistanceKm {
		t.Fatal("road distance did not persist")
	}
}
