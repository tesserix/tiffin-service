package httpapi_test

import "testing"

func TestSplitSeparatesPaidAndShareWithoutChangingProfit(t *testing.T) {
	a := newApp(t, true)
	owner := a.login("samyak.rout@gmail.com")
	buyer := a.login("buyer@example.test")
	userID := func(token string) string {
		return a.must("GET", "/api/v1/me", token, nil, 200)["user"].(map[string]any)["id"].(string)
	}
	payer, other := userID(owner), userID(buyer)
	const ledger = "/api/v1/admin/inventory"
	const id = "a1234567-1234-1234-1234-123456789012"
	report := func() map[string]any { return a.must("GET", ledger+"?period=2020", owner, nil, 200) }
	entry := map[string]any{"id": id, "kind": "expense", "label": "Fuel", "day": "2020-01-01", "cents": 1001}
	entry["shares"] = map[string]int{payer: 500, other: 500}
	a.must("POST", ledger, owner, entry, 400)
	entry["shares"] = map[string]int{payer: 501, "b1234567-1234-1234-1234-123456789012": 500}
	a.must("POST", ledger, owner, entry, 400)
	entry["shares"] = map[string]int{payer: 501, other: 500}
	a.must("POST", "/api/v1/me/expenses", buyer, entry, 400)
	for range 2 {
		a.must("POST", ledger, owner, entry, 204)
	}
	r := report()
	if r["profit"] != float64(-1001) || len(r["entries"].([]any)) != 1 {
		t.Fatal(r)
	}
	balances := r["balances"].([]any)
	if len(balances) != 2 {
		t.Fatal(balances)
	}
	for _, row := range balances {
		person := row.(map[string]any)
		if person["id"] == payer {
			if person["paid"] != float64(1001) || person["share"] != float64(501) || person["balance"] != float64(500) {
				t.Fatal(person)
			}
		} else if person["id"] != other || person["balance"] != float64(-500) {
			t.Fatal(person)
		}
	}
	mine := a.must("GET", "/api/v1/me/expenses", buyer, nil, 200)
	if mine["balance"].(map[string]any)["balance"] != float64(-500) || mine["balances"] != nil {
		t.Fatal("personal summary missing or group data disclosed")
	}
	entry["shares"] = map[string]int{payer: 100, other: 901}
	a.must("POST", ledger, owner, entry, 400)
	edit := map[string]any{"id": id, "kind": "split", "payer_id": payer, "revision": 1, "shares": map[string]int{payer: 301, other: 700}}
	a.must("POST", ledger, buyer, edit, 403)
	a.must("POST", ledger, owner, edit, 204)
	a.must("POST", ledger, owner, edit, 204)
	edit["shares"] = map[string]int{payer: 1, other: 1000}
	a.must("POST", ledger, owner, edit, 400)
	saved := report()["entries"].([]any)[0].(map[string]any)
	if saved["revision"] != float64(2) || saved["shares"].(map[string]any)[other] != float64(700) {
		t.Fatal(saved)
	}
	a.must("POST", ledger, owner, map[string]any{"id": id, "kind": "void", "note": "duplicate"}, 204)
	if len(report()["balances"].([]any)) != 0 {
		t.Fatal("voided shares still counted")
	}
}

func TestPartialSettlementCarriesForwardAndCannotExceedBalance(t *testing.T) {
	a := newApp(t, true)
	owner := a.login("samyak.rout@gmail.com")
	buyer := a.login("customer@example.test")
	from := a.must("GET", "/api/v1/me", buyer, nil, 200)["user"].(map[string]any)["id"]
	to := a.must("GET", "/api/v1/me", owner, nil, 200)["user"].(map[string]any)["id"]
	const ledger = "/api/v1/admin/inventory"
	a.must("POST", ledger, owner, map[string]any{
		"id": "a1234567-1234-1234-1234-123456789012", "kind": "expense", "label": "Fuel", "day": "2020-01-01",
		"cents": 1500, "shares": map[string]int{to.(string): 500, from.(string): 1000},
	}, 204)
	payment := map[string]any{"id": "b1234567-1234-1234-1234-123456789012", "kind": "settle", "from": from, "to": to, "cents": 600}
	a.must("POST", ledger, buyer, payment, 403)
	for range 2 {
		a.must("POST", ledger, owner, payment, 204)
	}
	payment["id"] = "c1234567-1234-1234-1234-123456789012"
	a.must("POST", ledger, owner, payment, 400)
	r := a.must("GET", ledger+"?period=2021", owner, nil, 200)
	if r["costs"] != float64(0) || len(r["balances"].([]any)) != 2 || len(r["settlements"].([]any)) != 1 {
		t.Fatal(r)
	}
	for _, row := range r["balances"].([]any) {
		person := row.(map[string]any)
		if person["id"] == to && person["balance"] != float64(400) {
			t.Fatal(person)
		}
	}
	payment["cents"] = 400
	a.must("POST", ledger, owner, payment, 204)
	if a.must("GET", ledger+"?period=2020", owner, nil, 200)["costs"] != float64(1500) {
		t.Fatal("settlement changed business expenses")
	}
}
