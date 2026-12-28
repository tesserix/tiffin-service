package httpapi_test

import "testing"

func TestCatalogueChanges(t *testing.T) {
	a := newApp(t, true)
	owner := a.login("samyak.rout@gmail.com")
	customer := a.login("guest@example.test")
	const items = "/api/v1/admin/items"
	const day = "/api/v1/admin/menu/2026-12-22"
	rice := a.liveItem(owner, map[string]any{"name": "Rice", "kind": "item", "price_cents": 400, "active": true})["id"].(string)
	body := map[string]any{"name": "Lunch", "kind": "thali", "price_cents": 900, "active": true}
	id := a.liveItem(owner, body)["id"].(string)
	path := items + "/" + id
	size := map[string]any{"size": "small", "price_cents": 850, "components": []any{map[string]any{"item_id": rice, "qty": 1}}}
	a.must("PUT", path+"/sizes", owner, map[string]any{"sizes": []any{size}}, 204)
	body["name"] = "Rice lunch"
	edited := a.must("PUT", path, owner, body, 200)
	if edited["name"] != "Rice lunch" || edited["price_cents"] != float64(850) {
		t.Fatal(edited)
	}
	a.must("DELETE", items+"/"+rice, owner, nil, 409)
	publish := map[string]any{"item_ids": []string{id}}
	a.must("PUT", day, owner, publish, 204)
	a.must("PUT", day, owner, map[string]any{"item_ids": []string{}}, 204)
	if len(a.must("GET", "/api/v1/menu", "", nil, 200)["days"].([]any)) != 0 {
		t.Fatal("removed day still published")
	}
	a.must("PUT", day, owner, publish, 204)
	a.must("DELETE", path, customer, nil, 403)
	a.must("DELETE", path, owner, nil, 204)
	a.must("PUT", path, owner, body, 404)
	a.must("PUT", day, owner, publish, 400)
	a.must("DELETE", items+"/"+rice, owner, nil, 204)
	if len(a.must("GET", items, owner, nil, 200)["items"].([]any)) != 0 ||
		len(a.must("GET", "/api/v1/admin/menu", owner, nil, 200)["days"].([]any)) != 0 {
		t.Fatal("deleted items still listed")
	}
}

func TestSharedRecipe(t *testing.T) {
	a := newApp(t, true)
	owner := a.login("samyak.rout@gmail.com")
	chef := a.login("chef@example.test")
	customer := a.login("guest@example.test")
	a.must("PUT", "/api/v1/admin/team", owner, map[string]any{"email": "chef@example.test", "chef": true}, 204)
	id := a.liveItem(owner, map[string]any{"name": "Dal", "kind": "item", "price_cents": 500, "active": true})["id"].(string)
	const recipes = "/api/v1/admin/recipes"
	path := recipes + "/" + id
	body := map[string]any{"servings": 4, "ingredients": "200 g lentils", "steps": "Rinse\nSimmer 25 min", "revision": 0}
	a.must("GET", recipes, customer, nil, 403)
	a.must("PUT", path, chef, body, 403)
	a.must("PUT", path, owner, body, 204)
	a.must("PUT", path, owner, body, 409)
	body["revision"] = 1
	body["steps"] = "   "
	a.must("PUT", path, owner, body, 400)
	body["steps"] = "Rinse\nSimmer 30 min"
	a.must("PUT", path, owner, body, 204)
	got := a.must("GET", recipes, chef, nil, 200)["recipes"].([]any)[0].(map[string]any)
	if got["steps"] != body["steps"] || got["ingredients"] != body["ingredients"] || got["revision"] != float64(2) {
		t.Fatal(got)
	}
}

func TestRemovingMenuKeepsPlacedOrder(t *testing.T) {
	a := newApp(t, true)
	owner := a.login("samyak.rout@gmail.com")
	dayID, _ := a.placeOrderAs(owner, "guest@example.test")
	item := a.must("GET", "/api/v1/admin/items", owner, nil, 200)["items"].([]any)[0].(map[string]any)
	a.must("PUT", "/api/v1/admin/menu/2026-12-22", owner, map[string]any{"item_ids": []string{}}, 204)
	a.must("DELETE", "/api/v1/admin/items/"+item["id"].(string), owner, nil, 204)
	customer := a.login("guest@example.test")
	order := a.must("GET", "/api/v1/orders", customer, nil, 200)["orders"].([]any)[0].(map[string]any)
	day := order["days"].([]any)[0].(map[string]any)
	line := day["lines"].([]any)[0].(map[string]any)
	if day["id"] != dayID || day["status"] != "placed" || line["name"] != "Dal thali" || day["total_cents"] != float64(1400) {
		t.Fatal(day)
	}
}
