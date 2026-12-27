package orders

import (
	"errors"
	"strings"
	"testing"
)

func TestKitchenNotes(t *testing.T) {
	for req, want := range map[*CreateReq]string{
		{}:                                               "",
		{Dietary: " no nuts "}:                           "no nuts",
		{SpiceLevel: "mild", KitchenNotes: " no onion "}: "Spice level: mild\nSpecial requests: no onion",
		{Dietary: "no nuts", SpiceLevel: "hot"}:          "Allergies & dietary requirements: no nuts\nSpice level: hot",
	} {
		if got, err := req.notes(); err != nil || got != want {
			t.Errorf("got %q, %v, want %q", got, err, want)
		}
	}
	for _, req := range []CreateReq{{SpiceLevel: "unknown"}, {KitchenNotes: strings.Repeat("a", 501)}, {KitchenNotes: "a\x00b"}} {
		if _, err := req.notes(); !errors.Is(err, ErrInvalid) {
			t.Errorf("expected invalid notes, got %v", err)
		}
	}
}
