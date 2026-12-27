package menu_test

import (
	"context"
	"testing"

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
