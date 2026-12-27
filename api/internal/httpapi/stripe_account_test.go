package httpapi

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

type stripeTransport func(*http.Request) (*http.Response, error)

func (f stripeTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestStripeAccountBinding(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		status     int
		ok         bool
	}{
		{"matching", `{"id":"acct_example","charges_enabled":true,"payouts_enabled":false}`, 200, true},
		{"wrong account", `{"id":"acct_other"}`, 200, false},
		{"denied", `{"id":"acct_example"}`, 403, false},
		{"unavailable", `{"id":"acct_example"}`, 503, false},
		{"malformed", `{}`, 200, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			transport := stripeTransport(func(r *http.Request) (*http.Response, error) {
				if r.Method != "GET" || r.URL.String() != "https://api.stripe.com/v1/account" || r.Header.Get("Authorization") != "Bearer fixture" {
					t.Fatal("unexpected Stripe request")
				}
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})
			account, err := verifyStripe(t.Context(), transport, "acct_example", "fixture")
			if (err == nil) != tc.ok || tc.ok && (!account.Charges || account.Payouts) {
				t.Fatalf("unexpected verification result for %s", tc.name)
			}
		})
	}
}
