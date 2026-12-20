package availability_test

import (
	"testing"
	"time"

	"github.com/tesserix/tiffin-service/api/internal/availability"
	"github.com/tesserix/tiffin-service/api/internal/settings"
)

var loc = time.FixedZone("AEDT", 11*3600)

func at(day string, h, m int) time.Time {
	t, _ := time.ParseInLocation("2006-01-02", day, loc)
	return t.Add(time.Duration(h)*time.Hour + time.Duration(m)*time.Minute)
}

func cfg() settings.Config {
	c := settings.Default()
	c.Timezone = "Australia/Melbourne"
	return c
}

func ptr(n int) *int { return &n }

func TestStatus(t *testing.T) {
	t.Parallel()
	// 2026-12-22 is a Tuesday; default cutoff is 09:00 the same day.
	cases := []struct {
		name       string
		mutate     func(c *settings.Config)
		override   *availability.Override
		used       int
		now        time.Time
		wantOpen   bool
		wantReason string
		wantLeft   *int
	}{
		{"open well before cutoff", nil, nil, 0, at("2026-12-21", 20, 0), true, "", nil},
		{"open exactly at cutoff", nil, nil, 0, at("2026-12-22", 9, 0), true, "", nil},
		{"closed one minute after cutoff", nil, nil, 0, at("2026-12-22", 9, 1), false, availability.ReasonCutoff, nil},
		{"cutoff the evening before", func(c *settings.Config) {
			c.Schedule[time.Tuesday].CutoffDaysBefore = 1
			c.Schedule[time.Tuesday].CutoffTime = "20:00"
		}, nil, 0, at("2026-12-21", 20, 1), false, availability.ReasonCutoff, nil},
		{"open just before evening-before cutoff", func(c *settings.Config) {
			c.Schedule[time.Tuesday].CutoffDaysBefore = 1
			c.Schedule[time.Tuesday].CutoffTime = "20:00"
		}, nil, 0, at("2026-12-21", 19, 59), true, "", nil},
		{"weekday not served", func(c *settings.Config) { c.Schedule[time.Tuesday].Open = false }, nil, 0, at("2026-12-20", 9, 0), false, availability.ReasonClosedDay, nil},
		{"owner closed that date", nil, &availability.Override{Closed: true}, 0, at("2026-12-20", 9, 0), false, availability.ReasonClosedDay, nil},
		{"all orders paused", func(c *settings.Config) { c.PauseOrders = true }, nil, 0, at("2026-12-20", 9, 0), false, availability.ReasonPaused, nil},
		{"under the daily cap", func(c *settings.Config) { c.MaxMealsPerDay = 30 }, nil, 12, at("2026-12-20", 9, 0), true, "", ptr(18)},
		{"cap reached", func(c *settings.Config) { c.MaxMealsPerDay = 30 }, nil, 30, at("2026-12-20", 9, 0), false, availability.ReasonSoldOut, ptr(0)},
		{"cap exceeded by cancellations racing is still sold out", func(c *settings.Config) { c.MaxMealsPerDay = 30 }, nil, 35, at("2026-12-20", 9, 0), false, availability.ReasonSoldOut, ptr(0)},
		{"date override beats default cap", func(c *settings.Config) { c.MaxMealsPerDay = 30 }, &availability.Override{MaxMeals: ptr(10)}, 10, at("2026-12-20", 9, 0), false, availability.ReasonSoldOut, ptr(0)},
		{"date override can raise the cap", func(c *settings.Config) { c.MaxMealsPerDay = 30 }, &availability.Override{MaxMeals: ptr(50)}, 40, at("2026-12-20", 9, 0), true, "", ptr(10)},
		{"zero cap means unlimited", nil, nil, 500, at("2026-12-20", 9, 0), true, "", nil},
		{"pause wins over everything", func(c *settings.Config) { c.PauseOrders = true; c.MaxMealsPerDay = 5 }, &availability.Override{}, 0, at("2026-12-20", 9, 0), false, availability.ReasonPaused, ptr(5)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := cfg()
			if tc.mutate != nil {
				tc.mutate(&c)
			}
			st, err := availability.Compute(c, "2026-12-22", tc.override, tc.used, tc.now)
			if err != nil {
				t.Fatal(err)
			}
			if st.Open != tc.wantOpen || st.Reason != tc.wantReason {
				t.Fatalf("status = %+v, want open=%v reason=%q", st, tc.wantOpen, tc.wantReason)
			}
			if (tc.wantLeft == nil) != (st.Left == nil) || (tc.wantLeft != nil && *tc.wantLeft != *st.Left) {
				t.Fatalf("left = %v, want %v", st.Left, tc.wantLeft)
			}
		})
	}
}

func TestStatusUsesTheDateOverrideForTheRightWeekday(t *testing.T) {
	t.Parallel()
	c := cfg()
	c.Schedule[time.Tuesday].Open = false
	st, err := availability.Compute(c, "2026-12-23", nil, 0, at("2026-12-20", 9, 0))
	if err != nil || !st.Open {
		t.Fatalf("wednesday should be open: %+v %v", st, err)
	}
}

func TestSettingsValidationRejectsImpossibleSchedules(t *testing.T) {
	t.Parallel()
	bad := map[string]func(c *settings.Config){
		"delivery ends before it starts": func(c *settings.Config) { c.Schedule[1].DeliveryEnd = "11:00" },
		"same-day cutoff after delivery": func(c *settings.Config) { c.Schedule[1].CutoffTime = "12:30" },
		"cutoff days out of range":       func(c *settings.Config) { c.Schedule[1].CutoffDaysBefore = 9 },
		"bad clock":                      func(c *settings.Config) { c.Schedule[1].CutoffTime = "9am" },
		"negative cap":                   func(c *settings.Config) { c.MaxMealsPerDay = -1 },
		"loyalty point value zero":       func(c *settings.Config) { c.Loyalty.PointValueCents = 0 },
		"loyalty first tier not zero":    func(c *settings.Config) { c.Loyalty.Tiers[0].MinLifetime = 10 },
		"loyalty multiplier below 100":   func(c *settings.Config) { c.Loyalty.Tiers[1].MultiplierPct = 80 },
	}
	for name, mut := range bad {
		c := settings.Default()
		mut(&c)
		if err := c.Validate(); err == nil {
			t.Errorf("%s: expected a validation error", name)
		}
	}
	if err := settings.Default().Validate(); err != nil {
		t.Fatalf("defaults must be valid: %v", err)
	}
}
