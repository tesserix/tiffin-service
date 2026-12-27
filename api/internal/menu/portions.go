package menu

import (
	"fmt"
	"regexp"
	"strings"
)

var volume = regexp.MustCompile(`(?i)\b(250|500|750)\s*ml\b`)

// Portions describe one serving. Component quantities and cart quantities
// count servings, so changing the label must never change either quantity.
func addPortions(items []Item) {
	for i := range items {
		item := &items[i]
		if match := volume.FindStringSubmatch(item.Name); match != nil {
			size := map[string]string{"250": "small", "500": "medium", "750": "large"}[match[1]]
			item.Portion = portion(item.Name, size)
		}
		for j := range item.Sizes {
			size := &item.Sizes[j]
			var parts []string
			for _, component := range size.Components {
				if label := portion(component.Name, size.Size); label != "" {
					parts = append(parts, label)
				}
			}
			size.Portion = strings.Join(parts, ", ")
			if size.Portion == "" || biryani(item.Name) {
				size.Portion = portion(item.Name, size.Size)
			}
		}
	}
}

var protein = regexp.MustCompile(`\b(chicken|goat|eggs?|fish)\b`)
var riceDish = regexp.MustCompile(`(?i)\bbir(?:iy|y|i)ani\b`)

func biryani(name string) bool { return riceDish.MatchString(name) }

func portion(name, size string) string {
	i, ok := sizeOrder[size]
	if !ok {
		return ""
	}
	name = strings.ToLower(name)
	kind := protein.FindString(name)
	count := [3]int{2, 3, 5}[i]
	switch kind {
	case "chicken", "goat":
		if biryani(name) {
			count = [3]int{2, 3, 4}[i]
		}
	case "egg", "eggs":
		return fmt.Sprintf("%d eggs", count)
	case "fish":
		if !strings.Contains(name, "curry") {
			return ""
		}
		count = [3]int{1, 3, 4}[i]
		if count == 1 {
			return "1 fish piece"
		}
	default:
		return ""
	}
	return fmt.Sprintf("%d %s pieces", count, kind)
}
