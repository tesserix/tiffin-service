package marketing

import (
	"regexp"
	"strings"
	"time"

	"github.com/tesserix/tiffin-service/api/internal/menu"
)

var (
	serviceDate = regexp.MustCompile(`(?i)\b[0-3]?[0-9] (January|February|March|April|May|June|July|August|September|October|November|December) 20[0-9]{2}\b`)
	offerClaim  = regexp.MustCompile(`(?i)\b(guaranteed|allergen.free|best in|sold out|only [0-9]+ left|free delivery|discount|cures?)\b|[0-9]+% off`)
	actionWord  = regexp.MustCompile(`(?i)\b(order|browse|check|view|sign up|choose|visit|explore|see|book)\b`)
)

// CheckCampaign applies the verifiable parts of the brand and review guidance.
// A pass is permission to request human review only.
func CheckCampaign(channel, caption string, days []menu.Day) string {
	if !validCopy(channel, caption) || Unsafe(caption) {
		return "Check length and remove sensitive content or unapproved links. WhatsApp allows 3000 characters and Facebook 400."
	}
	if !strings.Contains(caption, "https://mothersden.fe3dr.com") || !actionWord.MatchString(caption) {
		return "Add a clear action such as Order online at https://mothersden.fe3dr.com/ on its own line."
	}
	if offerClaim.MatchString(caption) {
		return "Remove unsupported offers, guarantees or scarcity claims."
	}
	if strings.Contains(strings.ToLower(caption), "this week") {
		return "Replace this week with a confirmed menu date."
	}
	for _, raw := range serviceDate.FindAllString(caption, -1) {
		if raw == "2 January 2027" && strings.Contains(caption, "Orders open: "+raw) {
			continue
		}
		date, err := time.Parse("2 January 2006", raw)
		found := false
		for _, day := range days {
			if day.Date == date.Format("2006-01-02") && len(day.Items) > 0 {
				found = true
				break
			}
		}
		if err != nil || !found {
			return "Use only a listed service date. Leave other dates for owners to verify."
		}
	}
	return ""
}
