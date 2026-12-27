package orders

import (
	"fmt"
	"strings"
)

// Keep legacy allergy-only orders unchanged and put allergies first when
// storing order-wide requests in the existing kitchen-only notes field.
func (req CreateReq) notes() (string, error) {
	dietary := strings.TrimSpace(req.Dietary)
	requests := strings.TrimSpace(req.KitchenNotes)
	var lines []string
	if dietary != "" {
		if req.SpiceLevel != "" || requests != "" {
			dietary = "Allergies & dietary requirements: " + dietary
		}
		lines = append(lines, dietary)
	}
	switch req.SpiceLevel {
	case "":
	case "mild", "medium", "hot":
		lines = append(lines, "Spice level: "+req.SpiceLevel)
	default:
		return "", fmt.Errorf("%w: choose mild, medium or hot", ErrInvalid)
	}
	if requests != "" {
		lines = append(lines, "Special requests: "+requests)
	}
	notes := strings.Join(lines, "\n")
	if len([]rune(notes)) > 500 || strings.ContainsRune(notes, 0) {
		return "", fmt.Errorf("%w: kitchen notes must fit in 500 characters and contain no null characters", ErrInvalid)
	}
	return notes, nil
}
