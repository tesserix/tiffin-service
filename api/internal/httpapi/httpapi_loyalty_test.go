package httpapi_test

import (
	"strings"
	"testing"
	"time"
)

func (a *app) menuDay(owner string, date string) string {
	a.t.Helper()
	item := a.liveItem(owner, map[string]any{"name": "Dal thali", "kind": "thali", "price_cents": 2000, "active": true})
	id := item["id"].(string)
	a.must("PUT", "/api/v1/admin/menu/"+date, owner, map[string]any{"item_ids": []string{id}}, 204)
	return id
}

func (a *app) readyCustomer(email string) string {
	a.t.Helper()
	tok := a.login(email)
	a.must("PUT", "/api/v1/me", tok, map[string]any{"name": "Asha Kapoor", "phone": "0400111222"}, 200)
	a.must("PUT", "/api/v1/me/address", tok, map[string]any{"line1": "1 Swan St", "suburb": "Richmond", "postcode": "3121"}, 200)
	return tok
}

func TestPublicConfigShowsScheduleAndLoyaltyRules(t *testing.T) {
	a := newApp(t, true)
	cfg := a.must("GET", "/api/v1/config", "", nil, 200)
	if _, ok := cfg["schedule"].([]any); !ok || len(cfg["schedule"].([]any)) != 7 {
		t.Fatalf("schedule = %v", cfg["schedule"])
	}
	l := cfg["loyalty"].(map[string]any)
	if l["enabled"] != true || l["point_value_cents"].(float64) != 1 || l["points_per_dollar"].(float64) != 5 {
		t.Fatalf("loyalty = %v", l)
	}
}

func TestMenuReportsWhyADayIsClosedAndHowManyMealsRemain(t *testing.T) {
	a := newApp(t, true)
	owner := a.login("samyak.rout@gmail.com")
	a.menuDay(owner, "2026-12-21")
	a.must("PUT", "/api/v1/admin/availability/2026-12-21", owner, map[string]any{"max_meals": 10, "note": "Festival day"}, 204)
	day := a.must("GET", "/api/v1/menu", "", nil, 200)["days"].([]any)[0].(map[string]any)
	if day["open"] != true || day["left"].(float64) != 10 || day["note"] != "Festival day" || day["delivery_start"] != "12:00" {
		t.Fatalf("day = %v", day)
	}
	a.must("PUT", "/api/v1/admin/availability/2026-12-21", owner, map[string]any{"closed": true}, 204)
	day = a.must("GET", "/api/v1/menu", "", nil, 200)["days"].([]any)[0].(map[string]any)
	if day["open"] != false || day["reason"] != "closed_day" {
		t.Fatalf("day = %v", day)
	}
}

func TestOwnerCanPauseAllOrdersAndCustomersGetAClearConflict(t *testing.T) {
	a := newApp(t, true)
	owner := a.login("samyak.rout@gmail.com")
	id := a.menuDay(owner, "2026-12-22")
	cust := a.readyCustomer("asha@example.com")
	cfg := a.must("GET", "/api/v1/admin/settings", owner, nil, 200)
	cfg["pause_orders"] = true
	a.must("PUT", "/api/v1/admin/settings", owner, cfg, 200)
	code, out, _ := a.do("POST", "/api/v1/orders", cust, map[string]any{"payment_method": "cod", "days": []any{map[string]any{"date": "2026-12-22", "lines": []any{map[string]any{"item_id": id, "qty": 1}}}}})
	if code != 409 || !strings.Contains(out["error"].(string), "not taking new orders") {
		t.Fatalf("paused order = %d %v", code, out)
	}
}

func TestLoyaltyEarnRedeemFlowEndToEnd(t *testing.T) {
	a := newApp(t, true)
	owner := a.login("samyak.rout@gmail.com")
	id := a.menuDay(owner, "2026-12-22")
	cust := a.readyCustomer("asha@example.com")
	reward := a.must("POST", "/api/v1/admin/rewards", owner, map[string]any{"name": "Gulab Jamun x2", "points_cost": 100, "active": true}, 201)

	me := a.must("GET", "/api/v1/me/loyalty", cust, nil, 200)
	loyaltyID := me["loyalty_id"].(string)
	if !strings.HasPrefix(loyaltyID, "MD-") || me["balance"].(float64) != 0 || me["tier"] != "Bronze" {
		t.Fatalf("loyalty = %v", me)
	}
	if rs := a.must("GET", "/api/v1/rewards", "", nil, 200)["rewards"].([]any); len(rs) != 1 {
		t.Fatalf("rewards = %v", rs)
	}

	order := map[string]any{"payment_method": "cod", "days": []any{map[string]any{"date": "2026-12-22", "lines": []any{map[string]any{"item_id": id, "qty": 1}},
		"rewards": []any{map[string]any{"reward_id": reward["id"], "qty": 1}}}}}
	if code, _, raw := a.do("POST", "/api/v1/orders", cust, order); code != 409 {
		t.Fatalf("no points yet: %d %s", code, raw)
	}
	a.must("POST", "/api/v1/admin/loyalty/"+me["user_id"].(string)+"/adjust", owner, map[string]any{"delta": 150, "note": "Welcome bonus"}, 204)
	q := a.must("POST", "/api/v1/orders/quote", cust, order, 200)
	if q["points_spend"].(float64) != 100 || q["points_balance"].(float64) != 150 || q["points_earn"].(float64) != 100 {
		t.Fatalf("quote = %v", q)
	}
	placed := a.must("POST", "/api/v1/orders", cust, order, 201)
	dayID := placed["days"].([]any)[0].(map[string]any)["id"].(string)
	if after := a.must("GET", "/api/v1/me/loyalty", cust, nil, 200); after["balance"].(float64) != 50 {
		t.Fatalf("balance after redeeming = %v", after["balance"])
	}
	for _, st := range []string{"accepted", "preparing", "ready", "out_for_delivery", "delivered"} {
		a.must("POST", "/api/v1/admin/queue/"+dayID+"/status", owner, map[string]any{"status": st}, 204)
	}
	if done := a.must("GET", "/api/v1/me/loyalty", cust, nil, 200); done["balance"].(float64) != 150 || done["lifetime"].(float64) != 100 {
		t.Fatalf("after delivery = %v, want 50 + 100 earned", done)
	}

	found := a.must("GET", "/api/v1/admin/loyalty/"+loyaltyID, owner, nil, 200)
	if found["balance"].(float64) != 150 || found["name"] == "Asha Kapoor" || found["email"] != nil {
		t.Fatalf("owner lookup = %v (name must be masked, no email)", found)
	}
	a.must("GET", "/api/v1/admin/loyalty/MD-AAAA-AAAA", owner, nil, 404)
	a.must("GET", "/api/v1/admin/loyalty/not-an-id", owner, nil, 400)
}

func TestLoyaltyAndKitchenControlsAreOwnerOnly(t *testing.T) {
	a := newApp(t, true)
	stranger := a.login("someone@gmail.com")
	for _, c := range []struct{ m, p string }{
		{"GET", "/api/v1/admin/rewards"}, {"POST", "/api/v1/admin/rewards"}, {"PUT", "/api/v1/admin/availability/2026-12-22"},
		{"GET", "/api/v1/admin/availability"}, {"GET", "/api/v1/admin/deliveries?date=2026-12-22"}, {"POST", "/api/v1/admin/deliveries/start"},
		{"GET", "/api/v1/admin/loyalty/MD-AAAA-AAAA"},
	} {
		if code, _, _ := a.do(c.m, c.p, stranger, map[string]any{}); code != 403 {
			t.Errorf("%s %s = %d, want 403", c.m, c.p, code)
		}
		if code, _, _ := a.do(c.m, c.p, "", map[string]any{}); code != 401 {
			t.Errorf("%s %s without sign-in = %d, want 401", c.m, c.p, code)
		}
	}
}

func TestDeliveryRunIsOrderedMaskedAndFulfilmentUpdatesIt(t *testing.T) {
	a := newApp(t, true)
	owner := a.login("samyak.rout@gmail.com")
	dayID, _ := a.placeOrderAs(owner, "asha.kapoor@example.com")
	run := a.must("GET", "/api/v1/admin/deliveries?date=2026-12-22", owner, nil, 200)
	stops := run["stops"].([]any)
	if len(stops) != 1 || stops[0].(map[string]any)["seq"].(float64) != 1 {
		t.Fatalf("run = %v", run)
	}
	_, _, raw := a.do("GET", "/api/v1/admin/deliveries?date=2026-12-22", owner, nil)
	for _, leak := range []string{"0400111222", "Asha Kapoor", "asha.kapoor@example.com", "Swan St", "4321"} {
		if strings.Contains(raw, leak) {
			t.Fatalf("delivery run leaks %q: %s", leak, raw)
		}
	}
	for _, st := range []string{"accepted", "preparing", "ready"} {
		a.must("POST", "/api/v1/admin/queue/"+dayID+"/status", owner, map[string]any{"status": st}, 204)
	}
	if started := a.must("POST", "/api/v1/admin/deliveries/start", owner, map[string]any{"date": "2026-12-22"}, 200); started["started"].(float64) != 1 {
		t.Fatalf("started = %v", started)
	}
	a.must("POST", "/api/v1/admin/queue/"+dayID+"/status", owner, map[string]any{"status": "delivered"}, 204)
	run = a.must("GET", "/api/v1/admin/deliveries?date=2026-12-22", owner, nil, 200)
	if len(run["stops"].([]any)) != 0 || len(run["done"].([]any)) != 1 {
		t.Fatalf("run after delivery = %v", run)
	}
}

func TestAvailabilityOverviewShowsBookedMealsAgainstTheCap(t *testing.T) {
	a := newAppAt(t, true, time.Date(2026, 12, 20, 8, 0, 0, 0, time.FixedZone("AEDT", 11*3600)))
	owner := a.login("samyak.rout@gmail.com")
	a.placeOrderAs(owner, "asha.kapoor@example.com")
	a.must("PUT", "/api/v1/admin/availability/2026-12-22", owner, map[string]any{"max_meals": 5}, 204)
	days := a.must("GET", "/api/v1/admin/availability?from=2026-12-22&days=2", owner, nil, 200)["days"].([]any)
	d := days[0].(map[string]any)
	if d["booked"].(float64) != 1 || d["max_meals"].(float64) != 5 || d["open"] != true {
		t.Fatalf("day = %v", d)
	}
	a.must("PUT", "/api/v1/admin/availability/2026-12-22", owner, map[string]any{"max_meals": -3}, 400)
	a.must("PUT", "/api/v1/admin/availability/not-a-day", owner, map[string]any{}, 400)
}

func TestFinanceIsOwnerOnlyAndValidatesTheRange(t *testing.T) {
	a := newApp(t, true)
	owner := a.login("samyak.rout@gmail.com")
	a.placeOrderAs(owner, "asha.kapoor@example.com")
	f := a.must("GET", "/api/v1/admin/finance?from=2026-12-01&to=2026-12-31", owner, nil, 200)
	if f["cash_to_collect_cents"].(float64) != 1400 || f["sales_cents"].(float64) != 0 {
		t.Fatalf("finance = %v, want 1400 cash still to collect and nothing delivered", f)
	}
	a.must("GET", "/api/v1/admin/finance?from=2026-12-31&to=2026-12-01", owner, nil, 400)
	a.must("GET", "/api/v1/admin/finance?days=0", owner, nil, 400)
	a.must("GET", "/api/v1/admin/finance?days=7", owner, nil, 200)
	if code, _, _ := a.do("GET", "/api/v1/admin/finance?to=2026-12-31", a.login("someone@gmail.com"), nil); code != 403 {
		t.Fatalf("customer finance = %d, want 403", code)
	}
}

func TestReferralRequiresDeliveredFoodOverThirtyOnce(t *testing.T) {
	a := newApp(t, true)
	owner := a.login("samyak.rout@gmail.com")
	inviter := a.login("inviter@example.test")
	summary := func(token string) map[string]any {
		return a.must("GET", "/api/v1/me/loyalty", token, nil, 200)
	}
	code := summary(inviter)["loyalty_id"].(string)
	a.must("POST", "/api/v1/auth/dev", "", map[string]string{"email": "friend@example.test", "referral_code": strings.ToLower(code)}, 200)
	friend := a.readyCustomer("friend@example.test")
	if got := summary(inviter); got["pending_referrals"] != float64(1) || got["balance"] != float64(0) {
		t.Fatalf("after signup: %v", got)
	}
	for i, date := range []string{"2026-12-22", "2026-12-23", "2026-12-24"} {
		item := a.liveItem(owner, map[string]any{"name": "Family meal " + date, "kind": "thali", "price_cents": 3000 + i, "active": true})
		a.must("PUT", "/api/v1/admin/menu/"+date, owner, map[string]any{"item_ids": []any{item["id"]}}, 204)
		order := a.must("POST", "/api/v1/orders", friend, map[string]any{"payment_method": "cod", "days": []any{
			map[string]any{"date": date, "lines": []any{map[string]any{"item_id": item["id"], "qty": 1}}},
		}}, 201)
		id := order["days"].([]any)[0].(map[string]any)["id"].(string)
		if i < 2 && summary(inviter)["balance"] != float64(0) {
			t.Fatal("credited before delivery")
		}
		for _, status := range []string{"accepted", "preparing", "ready", "out_for_delivery", "delivered"} {
			a.must("POST", "/api/v1/admin/queue/"+id+"/status", owner, map[string]any{"status": status}, 204)
		}
		if i == 0 {
			if summary(inviter)["balance"] != float64(0) {
				t.Fatal("exactly $30 qualified")
			}
			continue
		}
		if got := summary(inviter); got["balance"] != float64(200) || got["lifetime"] != float64(0) || got["completed_referrals"] != float64(1) {
			t.Fatalf("inviter: %v", got)
		}
		earned := float64((i + 1) * 150)
		if got := summary(friend); got["balance"] != earned+100 || got["lifetime"] != earned {
			t.Fatalf("friend: %v", got)
		}
	}
}

func TestPublicCommunityCounts(t *testing.T) {
	a := newApp(t, true)
	owner := a.login("samyak.rout@gmail.com")
	id := a.menuDay(owner, "2026-12-22")
	customer := a.readyCustomer("asha@example.com")
	a.login("asha@example.com")

	check := func(token string, wantOrders float64) {
		t.Helper()
		out := a.must("GET", "/api/v1/menu", token, nil, 200)
		counts, ok := out["community"].(map[string]any)
		if !ok || counts["customers"] != float64(1) {
			t.Fatalf("expected one unique non-staff account, got %v", counts)
		}
		orders, shown := counts["orders"]
		if shown != (wantOrders > 0) || (shown && orders != wantOrders) {
			t.Fatalf("expected order count %v (zero means omitted), got %v", wantOrders, counts)
		}
	}
	check("", 0)
	order := map[string]any{"payment_method": "cod", "days": []any{
		map[string]any{"date": "2026-12-22", "lines": []any{map[string]any{"item_id": id, "qty": 2}}},
	}}
	for range 10 {
		a.must("POST", "/api/v1/orders", customer, order, 201)
	}
	check("", 0)
	check(customer, 0)
	a.must("POST", "/api/v1/orders", customer, order, 201)
	check("", 11)
	check(customer, 11)
	cfg := a.must("GET", "/api/v1/admin/settings", owner, nil, 200)
	cfg["hide_order_count"] = true
	a.must("PUT", "/api/v1/admin/settings", owner, cfg, 200)
	check("", 0)
}
