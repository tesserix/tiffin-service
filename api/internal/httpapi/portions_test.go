package httpapi_test

import "testing"

func TestPortionEditing(t *testing.T) {
	a := newApp(t, true)
	owner := a.login("samyak.rout@gmail.com")
	chef := a.login("cook@example.test")
	driver := a.login("driver@example.test")
	customer := a.login("customer@example.test")
	a.must("PUT", "/api/v1/admin/team", owner, map[string]any{"email": "cook@example.test", "chef": true}, 204)
	a.must("PUT", "/api/v1/admin/team", owner, map[string]any{"email": "driver@example.test", "driver": true}, 204)
	item := a.liveItem(owner, map[string]any{"name": "Chicken Curry · 250 ml", "kind": "item", "price_cents": 900, "active": true})
	a.must("PUT", "/api/v1/admin/menu/2026-12-22", owner, map[string]any{"item_ids": []any{item["id"]}}, 204)
	const path = "/api/v1/admin/portions"
	const edit = path + "/chicken"
	for _, token := range []string{driver, customer} {
		a.must("GET", path, token, nil, 403)
		a.must("PUT", edit, token, map[string]any{}, 403)
	}
	read := func(token string) []any {
		t.Helper()
		for _, raw := range a.must("GET", path, token, nil, 200)["profiles"].([]any) {
			p := raw.(map[string]any)
			if p["profile"] == "chicken" {
				return p["sizes"].([]any)
			}
		}
		t.Fatal("missing profile")
		return nil
	}
	sizes := read(chef)
	small := sizes[0].(map[string]any)
	small["pieces"], small["amount"] = 4, 275
	body := map[string]any{"sizes": sizes}
	a.must("PUT", edit, chef, body, 204)
	a.must("PUT", edit, chef, body, 204)
	small["pieces"] = 6
	a.must("PUT", edit, owner, body, 409)
	sizes = read(owner)
	large := sizes[2].(map[string]any)
	sizes[0].(map[string]any)["pieces"] = 5
	large["amount"] = 0
	a.must("PUT", edit, owner, map[string]any{"sizes": sizes}, 400)
	day := a.must("GET", "/api/v1/menu", "", nil, 200)["days"].([]any)[0].(map[string]any)
	dish := day["items"].([]any)[0].(map[string]any)
	if dish["portion"] != "4 chicken pieces" || dish["name"] != "Chicken Curry · 275 ml" || dish["price_cents"] != float64(900) {
		t.Fatal(dish)
	}
	large["amount"] = 800
	a.must("PUT", edit, owner, map[string]any{"sizes": sizes}, 204)
	a.must("PUT", "/api/v1/admin/team", owner, map[string]any{"email": "cook@example.test"}, 204)
	a.must("PUT", edit, chef, body, 403)
}
