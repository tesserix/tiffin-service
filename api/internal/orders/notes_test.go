package orders

import (
	"errors"
	"strings"
	"testing"
)

func TestKitchenNotes(t *testing.T) {
	for _, tc := range []struct {
		req  CreateReq
		want string
	}{
		{CreateReq{}, ""},
		{CreateReq{Dietary: " no nuts "}, "no nuts"},
		{CreateReq{SpiceLevel: "mild", KitchenNotes: " no onion "}, "Spice level: mild\nSpecial requests: no onion"},
		{CreateReq{Dietary: "no nuts", SpiceLevel: "hot"}, "Allergies & dietary requirements: no nuts\nSpice level: hot"},
	} {
		if got, err := tc.req.notes(); err != nil || got != tc.want {
			t.Errorf("got %q, %v, want %q", got, err, tc.want)
		}
	}
	for _, req := range []CreateReq{{SpiceLevel: "unknown"}, {KitchenNotes: strings.Repeat("a", 501)}, {KitchenNotes: "a\x00b"}} {
		if _, err := req.notes(); !errors.Is(err, ErrInvalid) {
			t.Errorf("expected invalid notes, got %v", err)
		}
	}
}
