package menu

import "testing"

func TestPortions(t *testing.T) {
	for dish, want := range map[string][3]string{
		"Chicken Curry":   {"2 chicken pieces", "3 chicken pieces", "5 chicken pieces"},
		"Special Goat":    {"2 goat pieces", "3 goat pieces", "5 goat pieces"},
		"Egg Masala":      {"2 eggs", "3 eggs", "5 eggs"},
		"Fish Curry":      {"1 fish piece", "3 fish pieces", "4 fish pieces"},
		"Chicken Biryani": {"2 chicken pieces", "3 chicken pieces", "4 chicken pieces"},
		"Goat Biriyani":   {"2 goat pieces", "3 goat pieces", "4 goat pieces"},
		"Chicken Biriani": {"2 chicken pieces", "3 chicken pieces", "4 chicken pieces"},
		"Eggplant Curry":  {},
		"Vegetable Thali": {},
		"Fish Fry":        {},
	} {
		for size, i := range sizeOrder {
			if got := portion(dish, size); got != want[i] {
				t.Errorf("%s %s: got %q, want %q", dish, size, got, want[i])
			}
		}
	}
}

func TestCustomerPortions(t *testing.T) {
	items := []Item{
		{Name: "Chicken Curry · 250 ml"},
		{Name: "Egg Curry · 500ml"},
		{Name: "Goat Biryani · 750 ml"},
		{Name: "Chicken Curry · 1250 ml"},
		{Name: "Mixed Thali", Sizes: []Size{{Size: "large", Components: []Component{
			{Name: "Fish Curry · 250 ml"}, {Name: "Egg Masala"}, {Name: "Rice"},
		}}}},
	}
	addPortions(items)
	addPortions(items)
	for i, want := range []string{"2 chicken pieces", "3 eggs", "4 goat pieces", ""} {
		if items[i].Portion != want {
			t.Errorf("%s: got %q", items[i].Name, items[i].Portion)
		}
	}
	if got := items[4].Sizes[0].Portion; got != "4 fish pieces, 5 eggs" {
		t.Errorf("mixed thali: %q", got)
	}
}

func TestCatalogueServings(t *testing.T) {
	for _, tc := range []struct{ name, want string }{
		{"Chicken Dum Biryani · 350 g", "Chicken Dum Biryani · 350 g · 2 chicken pieces"},
		{"Chicken Dum Biryani · 500 g", "Chicken Dum Biryani · 500 g · 3 chicken pieces"},
		{"Goat Dum Biryani · 650 g", "Goat Dum Biryani · 650 g · 4 goat pieces"},
		{"Egg Curry · 2 eggs", "Egg Curry · 2 eggs"},
		{"Egg Masala · 4 eggs", "Egg Masala · 3 eggs"},
		{"Egg Curry · 6 eggs", "Egg Curry · 5 eggs"},
		{"Rice · 500 g", "Rice · 500 g"},
	} {
		if got := OrderName(tc.name, ""); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
	items := []Item{{Name: "Egg Curry Thali", Sizes: []Size{{Size: "large", Components: []Component{{Name: "Egg Curry · 4 eggs"}}}}}}
	addPortions(items)
	if items[0].Sizes[0].Components[0].Name != "Egg Curry · 5 eggs" {
		t.Fatal("conflicting egg count on large thali")
	}
}
