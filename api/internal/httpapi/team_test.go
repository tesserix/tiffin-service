package httpapi_test

import "testing"

func TestRolesAndAssignedAddress(t *testing.T) {
	a := newApp(t, true)
	owner := a.login("samyak.rout@gmail.com")
	chef := a.login("cook@example.test")
	driver := a.login("driver@example.test")
	set := func(email string, cook, deliver bool) {
		t.Helper()
		a.must("PUT", "/api/v1/admin/team", owner, map[string]any{"email": email, "chef": cook, "driver": deliver}, 204)
	}
	set("cook@example.test", true, false)
	set("driver@example.test", false, true)
	a.must("GET", "/api/v1/admin/team", chef, nil, 403)
	a.must("GET", "/api/v1/admin/inventory", chef, nil, 403)
	a.must("GET", "/api/v1/admin/queue?date=2026-12-22", driver, nil, 403)
	a.must("PUT", "/api/v1/admin/team", owner, map[string]any{"email": "samyak.rout@gmail.com"}, 400)
	a.must("PUT", "/api/v1/me", chef, map[string]string{"phone": "123"}, 400)
	day, _ := a.placeOrderAs(owner, "buyer@example.test")
	base := "/api/v1/admin/queue/" + day
	a.must("POST", base+"/contact", chef, nil, 403)
	a.must("POST", base+"/contact", driver, nil, 403)
	a.must("POST", base+"/status", chef, map[string]string{"status": "accepted"}, 204)
	q := a.must("GET", "/api/v1/admin/queue?date=2026-12-22", chef, nil, 200)
	line := q["cards"].([]any)[0].(map[string]any)["lines"].([]any)[0].(map[string]any)["id"]
	a.must("POST", base+"/work", chef, map[string]any{"action": "claim", "line": line}, 204)
	contact := a.must("POST", base+"/contact", chef, nil, 200)
	if contact["address"] == "" || contact["phone"] != "" || contact["instructions"] != "" {
		t.Fatal("chef should only get the address")
	}
	a.must("POST", base+"/work", chef, map[string]any{"action": "finish", "line": line}, 204)
	a.must("POST", base+"/status", chef, map[string]string{"status": "out_for_delivery"}, 403)
	a.must("POST", base+"/status", driver, map[string]string{"status": "out_for_delivery"}, 204)
	a.must("POST", base+"/contact", driver, nil, 200)
	set("driver@example.test", false, false)
	a.must("GET", "/api/v1/admin/deliveries?date=2026-12-22", driver, nil, 403)
}
