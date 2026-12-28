package settings

import "testing"

func TestDeliveryMinimum(t *testing.T) {
	rule := Default().DeliveryRadius
	if rule.Minimum(15) != 0 || rule.Minimum(15.001) != 10000 || rule.PartyKm != 50 {
		t.Fatal("incorrect minimum or party radius")
	}
}
