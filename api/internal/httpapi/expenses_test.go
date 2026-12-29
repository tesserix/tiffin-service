package httpapi_test

import "testing"

func TestExpensesRequireOwnerReviewAndKeepPayerSeparate(t *testing.T) {
	a := newApp(t, true)
	owner := a.login("samyak.rout@gmail.com")
	customer := a.login("buyer@example.test")
	chef := a.login("chef@example.test")
	a.must("PUT", "/api/v1/admin/team", owner, map[string]any{"email": "chef@example.test", "chef": true}, 204)
	const mine = "/api/v1/me/expenses"
	const inbox = "/api/v1/admin/expenses"
	a.must("GET", inbox, chef, nil, 403)
	a.must("GET", inbox, customer, nil, 403)
	const ledger = "/api/v1/admin/inventory"
	report := func() map[string]any { return a.must("GET", ledger+"?period=2020", owner, nil, 200) }
	entry := map[string]any{"id": "ab123456-1234-1234-1234-123456789012", "day": "2020-01-01", "kind": "expense", "label": "Fuel", "cents": 1250}
	a.must("POST", mine, "", entry, 401)
	a.must("POST", ledger, customer, entry, 403)
	for range 2 {
		a.must("POST", mine, customer, entry, 204)
	}
	if len(a.must("GET", mine, chef, nil, 200)["expenses"].([]any)) != 0 {
		t.Fatal("another user's expenses visible")
	}
	r := report()
	pending := a.must("GET", inbox, owner, nil, 200)["pending"].([]any)
	if len(pending) != 1 || r["costs"] != float64(0) {
		t.Fatal(r)
	}
	id := pending[0].(map[string]any)["id"]
	decision := map[string]any{"kind": "approve", "id": id}
	a.must("POST", ledger, chef, decision, 403)
	a.must("POST", ledger, owner, decision, 204)
	a.must("POST", ledger, owner, decision, 204)
	r = report()
	saved := r["entries"].([]any)[0].(map[string]any)
	if saved["payer"] != "buyer@example.test" || saved["author"] == saved["payer"] || r["costs"] != float64(1250) {
		t.Fatal(r)
	}
	entry["payer_id"] = saved["payer_id"]
	a.must("POST", mine, chef, entry, 400)
	a.must("POST", ledger, owner, entry, 204)
	delete(entry, "payer_id")
	a.must("POST", ledger, owner, entry, 400)
	entry["kind"], entry["unit"], entry["milli"] = "purchase", "each", 1000
	a.must("POST", mine, chef, entry, 204)
	decision["id"] = a.must("GET", inbox, owner, nil, 200)["pending"].([]any)[0].(map[string]any)["id"]
	decision["kind"] = "decline"
	a.must("POST", ledger, owner, decision, 204)
	if a.must("GET", mine, chef, nil, 200)["expenses"].([]any)[0].(map[string]any)["status"] != "declined" || report()["costs"] != float64(2500) {
		t.Fatal("declined purchase affected ledger or missing status")
	}
}

func TestStockConflictKeepsChefPurchasePending(t *testing.T) {
	a := newApp(t, true)
	owner := a.login("samyak.rout@gmail.com")
	chef := a.login("chef@example.test")
	a.must("PUT", "/api/v1/admin/team", owner, map[string]any{"email": "chef@example.test", "chef": true}, 204)
	const ledger = "/api/v1/admin/inventory"
	entry := map[string]any{
		"id": "d2345678-1234-1234-1234-123456789012", "day": "2020-01-02",
		"kind": "purchase", "label": "Rice", "unit": "kg", "milli": 1000, "cents": 400,
	}
	a.must("POST", ledger, owner, entry, 204)
	entry["unit"] = "each"
	a.must("POST", "/api/v1/me/expenses", chef, entry, 204)
	inbox := a.must("GET", "/api/v1/admin/expenses", owner, nil, 200)
	request := inbox["pending"].([]any)[0].(map[string]any)
	if request["role"] != "Chef" || request["payer"] != "chef@example.test" {
		t.Fatal(request)
	}
	a.must("POST", ledger, owner, map[string]any{"kind": "approve", "id": request["id"]}, 400)
	mine := a.must("GET", "/api/v1/me/expenses", chef, nil, 200)
	report := a.must("GET", ledger+"?period=2020", owner, nil, 200)
	if mine["expenses"].([]any)[0].(map[string]any)["status"] != "pending" || report["costs"] != float64(400) {
		t.Fatal("stock conflict did not roll back the decision")
	}
}
