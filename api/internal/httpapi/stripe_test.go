package httpapi_test

import (
	"strings"
	"testing"
)

func TestVendorStripeAccess(t *testing.T) {
	a := newApp(t, true)
	owner := a.login("samyak.rout@gmail.com")
	customer := a.login("customer@example.test")
	a.must("PUT", "/api/v1/admin/secrets/stripe_vendor_key", owner, map[string]string{"value": "bypass"}, 400)
	const path = "/api/v1/admin/stripe"
	a.must("GET", path, customer, nil, 403)
	a.must("PUT", path, customer, map[string]string{"key": "invalid"}, 403)
	status := a.must("GET", path, owner, nil, 200)
	if status["connected"] != false {
		t.Fatal("missing key presented as connected")
	}
	code, _, raw := a.do("PUT", path, owner, map[string]string{"key": "sensitive-invalid-value"})
	if code != 400 || strings.Contains(raw+a.logs.String(), "sensitive-invalid-value") {
		t.Fatal("invalid key was accepted or disclosed")
	}
}
