package menu_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tesserix/tiffin-service/api/internal/menu"
	"github.com/tesserix/tiffin-service/api/internal/testdb"
)

func TestDatabasePortions(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	for _, tc := range []struct{ name, display, label string }{
		{"Chicken Curry · 250 ml", "Chicken Curry · 250 ml", "2 chicken pieces"},
		{"Chicken Kasha · 500 ml", "Chicken Kasha · 500 ml", "3 chicken pieces"},
		{"Chicken Masala · 750 ml", "Chicken Masala · 750 ml", "5 chicken pieces"},
		{"Special Goat Curry · 750 ml", "Special Goat Curry · 750 ml", "5 goat pieces"},
		{"Chicken Dum Biryani · 350 g", "Chicken Dum Biryani · 350 g", "2 chicken pieces"},
		{"Chicken Dum Biryani · 500 g", "Chicken Dum Biryani · 500 g", "3 chicken pieces"},
		{"Goat Biriyani · 650 g", "Goat Biriyani · 650 g", "4 goat pieces"},
		{"Egg Curry · 2 eggs", "Egg Curry · 2 eggs", ""},
		{"Egg Masala · 4 eggs", "Egg Masala · 3 eggs", ""},
		{"Egg Curry · 6 eggs", "Egg Curry · 5 eggs", ""},
		{"Fish Curry · 250 ml", "Fish Curry · 250 ml", "1 fish piece"},
		{"Fish Curry · 500 ml", "Fish Curry · 500 ml", "3 fish pieces"},
		{"Fish Curry · 750 ml", "Fish Curry · 750 ml", "4 fish pieces"},
		{"Fish Fry · 500 ml", "Fish Fry · 500 ml", ""},
	} {
		var id, display, label string
		if err := pool.QueryRow(ctx, "insert into items(name,kind,price_cents) values ($1,'item',100) returning id", tc.name).Scan(&id); err != nil {
			t.Fatal(err)
		}
		err := pool.QueryRow(ctx, `select coalesce(p.display_name,i.name), coalesce(p.label,'')
			from items i left join menu_portions p on p.item_id=i.id where i.id=$1`, id).Scan(&display, &label)
		if err != nil || display != tc.display || label != tc.label {
			t.Errorf("%s: got %q, %q, %v", tc.name, display, label, err)
		}
	}
}

func TestConcurrentPortionEditsAndRetries(t *testing.T) {
	ctx := context.Background()
	// Every connection in the concurrent fixture must carry the cook's claims.
	cfg := testdb.New(t).Config()
	cfg.ConnConfig.RuntimeParams["md.scope"] = "fulfilment"
	cfg.ConnConfig.RuntimeParams["md.email"] = "cook@example.test"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	svc := menu.NewService(menu.NewStore(pool), nil, nil)
	var actor string
	if err := pool.QueryRow(ctx, "insert into users(email) values ('cook@example.test') returning id").Scan(&actor); err != nil {
		t.Fatal(err)
	}
	read := func(profile string) []menu.Serving {
		t.Helper()
		profiles, err := svc.Portions(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range profiles {
			if p.Profile == profile && len(p.Sizes) == 3 {
				return p.Sizes
			}
		}
		t.Fatalf("missing %s sizes", profile)
		return nil
	}
	egg := read("egg")
	if err := svc.UpdatePortions(ctx, actor, "egg", egg[:2]); !errors.Is(err, menu.ErrInvalid) {
		t.Fatalf("partial update: %v", err)
	}
	if err := svc.UpdatePortions(ctx, actor, "unknown", egg); !errors.Is(err, menu.ErrNotFound) {
		t.Fatalf("unknown profile: %v", err)
	}
	egg[0].Amount = new(int)
	if err := svc.UpdatePortions(ctx, actor, "egg", egg); !errors.Is(err, menu.ErrInvalid) {
		t.Fatalf("egg weight: %v", err)
	}
	invalid := read("fish")
	invalid[2].Amount = invalid[0].Amount
	if err := svc.UpdatePortions(ctx, actor, "fish", invalid); !errors.Is(err, menu.ErrInvalid) {
		t.Fatalf("inverted amounts: %v", err)
	}

	// Two people start from the same revision. One complete draft should win.
	drafts := [][]menu.Serving{read("fish"), read("fish")}
	for i, draft := range drafts {
		draft[0].Pieces += i + 1
		*draft[2].Amount += (i + 1) * 50
	}
	type result struct {
		index int
		err   error
	}
	start := make(chan struct{})
	results := make(chan result, len(drafts))
	for i, draft := range drafts {
		go func() {
			<-start
			results <- result{i, svc.UpdatePortions(ctx, actor, "fish", draft)}
		}()
	}
	close(start)
	winner, conflict := -1, false
	for range drafts {
		r := <-results
		switch {
		case r.err == nil:
			winner = r.index
		case errors.Is(r.err, menu.ErrPortionConflict):
			conflict = true
		default:
			t.Errorf("save: %v", r.err)
		}
	}
	if winner < 0 || !conflict {
		t.Fatalf("winner=%d conflict=%v", winner, conflict)
	}
	want := drafts[winner]
	if err := svc.UpdatePortions(ctx, actor, "fish", want); err != nil {
		t.Fatalf("retry: %v", err)
	}
	got := read("fish")
	if got[0].Pieces != want[0].Pieces || *got[2].Amount != *want[2].Amount ||
		got[0].Revision != 2 || got[1].Revision != 1 || got[2].Revision != 2 {
		t.Fatalf("mixed or repeated update: %+v", got)
	}
	var changes int
	if err := pool.QueryRow(ctx, "select count(*) from portion_changes where actor=$1", actor).Scan(&changes); err != nil || changes != 2 {
		t.Fatalf("expected two audited changes, got %d, %v", changes, err)
	}
}
