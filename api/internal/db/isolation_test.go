//go:build productiondb

package db_test

import (
	"context"
	"os"
	"testing"

	"github.com/tesserix/tiffin-service/api/internal/chat"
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
	chats := chat.NewService(pool)
	var first string
	for i, user := range []customers.User{a, b} {
		request := db.WithActor(ctx, user.ID, user.Email, false)
		thread, err := chats.ThreadFor(request, user.ID)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			first = thread.ID
		} else if _, err := chats.Messages(request, first, 0, 0); err != chat.ErrNotFound {
			t.Fatalf("other customer's chat should be invisible: %v", err)
		}
		if _, _, err := chats.Send(request, thread.ID, user.ID, chat.Customer, "fixture1", "private"); err != nil {
			t.Fatal(err)
		}
		feed, err := chats.Feed(request, user.ID, false)
		if err != nil || feed.Position != i+1 || feed.Waiting != i+1 || len(feed.Events) != 1 {
			t.Fatalf("incorrect queue counts or notifications for customer %d: %v", i, err)
		}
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

func TestReferralIsolation(t *testing.T) {
	ctx := t.Context()
	pool, err := db.Connect(ctx, os.Getenv("ISOLATION_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	svc := customers.NewService(pool, settings.NewStore(pool), customers.DevGeocoder{})
	login := func(email, code string) customers.User {
		t.Helper()
		u, err := svc.SignIn(db.VerifiedLogin(ctx, email), email, "Fixture", code)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	inviter := login("invite@example.test", "")
	as := func(u customers.User) context.Context { return db.WithActor(ctx, u.ID, u.Email, false) }
	const code = "MD-1234-5678"
	if _, err := pool.Exec(as(inviter), "update users set loyalty_id=$1 where id=$2", code, inviter.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SignIn(db.VerifiedLogin(ctx, "new@example.test"), "new@example.test", "", "MD-0000-0000"); err != customers.ErrReferral {
		t.Fatalf("invalid invite: %v", err)
	}
	friend := login("new@example.test", code)
	other := login("unrelated@example.test", "")
	login(other.Email, code)
	login(inviter.Email, code)
	login(friend.Email, "MD-0000-0000")
	for _, u := range []customers.User{inviter, friend, other} {
		var count int
		want := 1
		if u.ID == other.ID {
			want = 0
		}
		if err := pool.QueryRow(as(u), "select count(*) from referrals").Scan(&count); err != nil || count != want {
			t.Fatalf("visible invitations = %d, want %d: %v", count, want, err)
		}
	}
	if _, err := pool.Exec(as(friend), "update referrals set inviter_points=300"); err == nil {
		t.Fatal("customer could modify referrals")
	}
}

func TestLambdaReleasesIdleSessionsBetweenInvocations(t *testing.T) {
	ctx := t.Context()
	pool, err := db.Connect(ctx, os.Getenv("ISOLATION_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	for i := 0; i < 3; i++ {
		var timeout string
		if err := pool.QueryRow(ctx, "show idle_session_timeout").Scan(&timeout); err != nil || timeout != "5min" {
			t.Fatal("missing per-role timeout", timeout, err)
		}
		db.ReleaseIdle(pool)
		if pool.Stat().TotalConns() != 0 {
			t.Fatal("frozen worker retained a connection")
		}
	}
}
