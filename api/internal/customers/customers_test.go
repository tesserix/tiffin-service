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

type countingLocation struct {
	routedAddress
	lookups, drives int
}

func (c *countingLocation) Locate(ctx context.Context, line, suburb, postcode string) (billing.Point, error) {
	c.lookups++
	return c.routedAddress.Locate(ctx, line, suburb, postcode)
}

func (c *countingLocation) DriveKm(ctx context.Context, from, to billing.Point) (float64, error) {
	c.drives++
	return c.routedAddress.DriveKm(ctx, from, to)
}

func TestSavedLocationReuse(t *testing.T) {
	ctx := t.Context()
	pool := testdb.New(t)
	store := settings.NewStore(pool)
	geo := &countingLocation{}
	svc := customers.NewService(pool, store, geo)
	user, err := svc.Upsert(ctx, "repeat@example.test", "Fixture")
	if err != nil {
		t.Fatal(err)
	}
	in := customers.AddressInput{Line1: "1 Test Road", Suburb: "Box Hill", Postcode: "3128"}
	if _, err := svc.SetAddress(ctx, user.ID, in); err != nil {
		t.Fatal(err)
	}
	geo = &countingLocation{}
	svc = customers.NewService(pool, store, geo)
	in.Instructions = "Door"
	if _, err := svc.SetAddress(ctx, user.ID, in); err != nil || geo.lookups != 0 || geo.drives != 0 {
		t.Fatal("repeated lookup after restarting or editing instructions", err)
	}
	cfg := settings.Default()
	cfg.Bands[2].Cents = 750
	if err := store.Put(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	if a, err := svc.Estimate(ctx, user.ID, in); err != nil || a.Fee != 750 || geo.drives != 0 {
		t.Fatal("cached price instead of route", err)
	}
	cfg.Kitchen.Lat += 0.01
	if err := store.Put(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Estimate(ctx, user.ID, in); err != nil || geo.drives != 1 || geo.lookups != 0 {
		t.Fatal("kitchen move did not refresh the route", err)
	}
	other, err := svc.Upsert(ctx, "another@example.test", "Other")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Estimate(ctx, other.ID, in); err != nil || geo.lookups != 1 {
		t.Fatal("another customer inherited the saved address", err)
	}
	in.Line1 = "2 Test Road"
	if _, err := svc.SetAddress(ctx, user.ID, in); err != nil || geo.lookups != 2 {
		t.Fatal("new street reused old location", err)
	}
}
