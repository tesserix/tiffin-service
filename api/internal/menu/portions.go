package menu

import (
	"fmt"
	"regexp"
	"strings"
)

var serving = regexp.MustCompile(`(?i)\b([0-9]+)\s*(ml|g|eggs)\s*$`)
var eggCount = regexp.MustCompile(`(?i)\b[0-9]+\s*eggs\s*$`)

// Legacy standalone variants use volume, biryani weight or an old egg count.
// Thali components always follow the selected size instead.
func standalone(name string) (string, string) {
	match := serving.FindStringSubmatch(name)
	if match == nil {
		return name, ""
	}
	var size string
	switch strings.ToLower(match[2]) {
	case "ml":
		size = map[string]string{"250": "small", "500": "medium", "750": "large"}[match[1]]
	case "g":
		if biryani(name) {
			size = map[string]string{"350": "small", "500": "medium", "650": "large"}[match[1]]
		}
	case "eggs":
		size = map[string]string{"2": "small", "4": "medium", "6": "large"}[match[1]]
		if size != "" && strings.HasPrefix(strings.ToLower(name), "egg ") {
			return eggCount.ReplaceAllString(name, portion(name, size)), ""
		}
	}
	return name, portion(name, size)
}

// OrderName snapshots the serving on new receipts and kitchen tickets.
func OrderName(name, size string) string {
	var label string
	if size == "" {
		name, label = standalone(name)
	} else {
		label = portion(name, size)
		name += " (" + strings.ToUpper(size[:1]) + size[1:] + ")"
	}
	if label != "" {
		name += " · " + label
	}
	return name
}

// Portions describe one serving. Component quantities and cart quantities
// count servings, so changing the label must never change either quantity.
func addPortions(items []Item) {
	for i := range items {
		item := &items[i]
		if len(item.Sizes) == 0 {
			item.Name, item.Portion = standalone(item.Name)
		}
		for j := range item.Sizes {
			size := &item.Sizes[j]
			var parts []string
			for k := range size.Components {
				component := &size.Components[k]
				if label := portion(component.Name, size.Size); label != "" {
					if strings.HasSuffix(label, " eggs") {
						component.Name = eggCount.ReplaceAllString(component.Name, label)
					}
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
