//go:build productiondb

package db_test

import (
	"os"
	"testing"

	"github.com/tesserix/tiffin-service/api/internal/customers"
	"github.com/tesserix/tiffin-service/api/internal/db"
	"github.com/tesserix/tiffin-service/api/internal/settings"
)

func TestIsolationOnReusedConnection(t *testing.T) {
	ctx := t.Context()
	pool, err := db.Connect(ctx, os.Getenv("ISOLATION_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if pool.Config().MaxConns != 1 {
		t.Fatal("fixture must reuse one physical connection")
	}
	svc := customers.NewService(pool, settings.NewStore(pool), customers.DevGeocoder{})
	login := func(email string) customers.User {
		u, err := svc.Upsert(db.VerifiedLogin(ctx, email), email, "Fixture")
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	a, b, owner := login("a@example.test"), login("b@example.test"), login("owner@example.test")
	if !owner.IsAdmin || a.IsAdmin || b.IsAdmin || login(a.Email).ID != a.ID {
		t.Fatal("incorrect membership or returning login")
	}
	for _, tc := range []struct {
		user   customers.User
		vendor bool
		count  int
	}{
		{a, false, 1}, {b, false, 1}, {owner, true, 3}, {owner, false, 1}, {a, true, 1},
	} {
		request := db.WithActor(ctx, tc.user.ID, tc.user.Email, tc.vendor)
		var visible, own int
		err := pool.QueryRow(request, "SELECT count(*),count(*) FILTER (WHERE id=$1) FROM users", tc.user.ID).Scan(&visible, &own)
		if err != nil || visible != tc.count || own != 1 {
			t.Fatalf("unexpected visibility %d/%d: %v", visible, own, err)
		}
	}
	var visible int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM users").Scan(&visible); err != nil || visible != 0 {
		t.Fatalf("unscoped checkout inherited %d users: %v", visible, err)
	}
}
