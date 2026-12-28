// Package settings loads the owner-editable business configuration.
package settings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tesserix/tiffin-service/api/internal/billing"
)

type Tier struct {
	LeadMinutes int `json:"lead_minutes"`
	Percent     int `json:"percent"`
}

type Band struct {
	MaxKm float64 `json:"max_km"`
	Cents int     `json:"cents"`
}

// DayRule is one weekday of the kitchen schedule. Orders for a day close CutoffDaysBefore days earlier at CutoffTime.
type DayRule struct {
	Open             bool   `json:"open"`
	DeliveryStart    string `json:"delivery_start"`
	DeliveryEnd      string `json:"delivery_end"`
	CutoffDaysBefore int    `json:"cutoff_days_before"`
	CutoffTime       string `json:"cutoff_time"`
}

type LoyaltyTier struct {
	Name          string `json:"name"`
	MinLifetime   int    `json:"min_lifetime"`
	MultiplierPct int    `json:"multiplier_pct"`
}

type Loyalty struct {
	Enabled         bool          `json:"enabled"`
	PointsPerDollar int           `json:"points_per_dollar"`
	PointValueCents int           `json:"point_value_cents"`
	Tiers           []LoyaltyTier `json:"tiers"`
}

type RadiusRule struct {
	ThresholdKm  float64 `json:"threshold_km"`
	MinimumCents int     `json:"minimum_cents"`
	PartyKm      float64 `json:"party_km"`
}

func (r RadiusRule) Minimum(km float64) int {
	if km > r.ThresholdKm {
		return r.MinimumCents
	}
	return 0
}

type Config struct {
	AllowKitchenNotes bool          `json:"allow_kitchen_notes"`
	DeliveryRadius    RadiusRule    `json:"delivery_radius"`
	HideOrderCount    bool          `json:"hide_order_count"`
	PayID             string        `json:"payid"`
	PayIDName         string        `json:"payid_name"`
	Timezone          string        `json:"timezone"`
	Schedule          [7]DayRule    `json:"schedule"`
	MaxMealsPerDay    int           `json:"max_meals_per_day"`
	PauseOrders       bool          `json:"pause_orders"`
	Kitchen           billing.Point `json:"kitchen"`
	ModifyLeadMinutes int           `json:"modify_lead_minutes"`
	FreeLeadMinutes   int           `json:"free_lead_minutes"`
	Tiers             []Tier        `json:"cancellation_tiers"`
	Bands             []Band        `json:"delivery_bands"`
	Loyalty           Loyalty       `json:"loyalty"`
}

func Default() Config {
	var week [7]DayRule
	for i := range week {
		week[i] = DayRule{Open: true, DeliveryStart: "12:00", DeliveryEnd: "13:00", CutoffDaysBefore: 0, CutoffTime: "09:00"}
	}
	return Config{
		DeliveryRadius:    RadiusRule{ThresholdKm: 15, MinimumCents: 10000, PartyKm: 50},
		Timezone:          "Australia/Melbourne",
		Schedule:          week,
		MaxMealsPerDay:    0,
		Kitchen:           billing.Point{Lat: -37.8136, Lng: 144.9631},
		ModifyLeadMinutes: 24 * 60,
		FreeLeadMinutes:   24 * 60,
		Tiers:             []Tier{{6 * 60, 10}, {3 * 60, 50}, {15, 100}},
		Bands:             []Band{{7, 0}, {12, 350}, {20, 700}, {0, 1200}},
		Loyalty: Loyalty{
			Enabled: true, PointsPerDollar: 5, PointValueCents: 1,
			Tiers: []LoyaltyTier{{"Bronze", 0, 100}, {"Silver", 500, 125}, {"Gold", 1500, 150}},
		},
	}
}

func (c Config) Location() (*time.Location, error) {
	loc, err := time.LoadLocation(c.Timezone)
	if err != nil {
		return nil, fmt.Errorf("load timezone %q: %w", c.Timezone, err)
	}
	return loc, nil
}

func (c Config) Policy() billing.CancellationPolicy {
	p := billing.CancellationPolicy{
		FreeLead:   time.Duration(c.FreeLeadMinutes) * time.Minute,
		ModifyLead: time.Duration(c.ModifyLeadMinutes) * time.Minute,
	}
	for _, t := range c.Tiers {
		p.Tiers = append(p.Tiers, billing.CancellationTier{MinLead: time.Duration(t.LeadMinutes) * time.Minute, Percent: t.Percent})
	}
	return p
}

func (c Config) DeliveryBands() []billing.DeliveryBand {
	out := make([]billing.DeliveryBand, len(c.Bands))
	for i, b := range c.Bands {
		out[i] = billing.DeliveryBand{MaxKm: b.MaxKm, Cents: b.Cents}
	}
	return out
}

func (c Config) rule(day string) (DayRule, error) {
	t, err := time.Parse("2006-01-02", day)
	if err != nil {
		return DayRule{}, fmt.Errorf("parse day %q: %w", day, err)
	}
	return c.Schedule[t.Weekday()], nil
}

func (c Config) at(day, clock string) (time.Time, error) {
	loc, err := c.Location()
	if err != nil {
		return time.Time{}, err
	}
	t, err := time.ParseInLocation("2006-01-02 15:04", day+" "+clock, loc)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse %s %s: %w", day, clock, err)
	}
	return t, nil
}

// Rule returns the weekday rule that applies to a YYYY-MM-DD day.
func (c Config) Rule(day string) (DayRule, error) { return c.rule(day) }

// DeliveryAt is the start of the delivery window for a day; cancellation timing counts from it.
func (c Config) DeliveryAt(day string) (time.Time, error) {
	r, err := c.rule(day)
	if err != nil {
		return time.Time{}, err
	}
	return c.at(day, r.DeliveryStart)
}

func (c Config) DeliveryUntil(day string) (time.Time, error) {
	r, err := c.rule(day)
	if err != nil {
		return time.Time{}, err
	}
	return c.at(day, r.DeliveryEnd)
}

// CutoffAt is the last instant a new order for day is accepted.
func (c Config) CutoffAt(day string) (time.Time, error) {
	r, err := c.rule(day)
	if err != nil {
		return time.Time{}, err
	}
	d, err := AddDays(day, -r.CutoffDaysBefore)
	if err != nil {
		return time.Time{}, err
	}
	return c.at(d, r.CutoffTime)
}

// Today is the kitchen-local calendar day for now.
func (c Config) Today(now time.Time) (string, error) {
	loc, err := c.Location()
	if err != nil {
		return "", err
	}
	return now.In(loc).Format("2006-01-02"), nil
}

var payIDPattern = regexp.MustCompile(`^([a-zA-Z0-9._%+\-]+@[a-zA-Z0-9\-]+(\.[a-zA-Z0-9\-]+)+|(0|\+61)4[0-9]{8}|[0-9]{11})$`)

func (c Config) Validate() error {
	if c.PayID != "" || c.PayIDName != "" {
		if len(c.PayID) > 254 || !payIDPattern.MatchString(c.PayID) || strings.TrimSpace(c.PayIDName) == "" || len([]rune(c.PayIDName)) > 100 || strings.IndexFunc(c.PayIDName, unicode.IsControl) >= 0 {
			return errors.New("enter a PayID email, Australian mobile or 11-digit ABN and the registered account name, or clear both fields")
		}
	}
	if _, err := c.Location(); err != nil {
		return err
	}
	for i, r := range c.Schedule {
		start, err1 := time.Parse("15:04", r.DeliveryStart)
		end, err2 := time.Parse("15:04", r.DeliveryEnd)
		cut, err3 := time.Parse("15:04", r.CutoffTime)
		if err1 != nil || err2 != nil || err3 != nil {
			return fmt.Errorf("%s: times must be HH:MM", time.Weekday(i))
		}
		if !end.After(start) {
			return fmt.Errorf("%s: delivery must end after it starts", time.Weekday(i))
		}
		if r.CutoffDaysBefore < 0 || r.CutoffDaysBefore > 6 {
			return fmt.Errorf("%s: order cutoff must be 0-6 days before", time.Weekday(i))
		}
		if r.CutoffDaysBefore == 0 && !cut.Before(start) {
			return fmt.Errorf("%s: orders must close before delivery starts", time.Weekday(i))
		}
	}
	if r := c.DeliveryRadius; r.ThresholdKm <= 0 || r.MinimumCents <= 0 || r.PartyKm <= 0 {
		return errors.New("enter positive delivery distances and a minimum food amount")
	}
	if c.MaxMealsPerDay < 0 {
		return errors.New("max meals per day must not be negative")
	}
	if len(c.Bands) == 0 || c.Bands[len(c.Bands)-1].MaxKm != 0 {
		return errors.New("delivery_bands must end with an open-ended band (max_km 0)")
	}
	prev := 1 << 30
	for _, t := range c.Tiers {
		if t.LeadMinutes >= prev || t.Percent < 0 || t.Percent > 100 {
			return errors.New("cancellation_tiers must have descending lead_minutes and percent 0-100")
		}
		prev = t.LeadMinutes
	}
	l := c.Loyalty
	if l.PointsPerDollar < 0 || l.PointValueCents < 1 || len(l.Tiers) == 0 || l.Tiers[0].MinLifetime != 0 {
		return errors.New("loyalty needs a positive point value and a first tier starting at 0 points")
	}
	last := -1
	for _, t := range l.Tiers {
		if t.MinLifetime <= last && last >= 0 || t.MultiplierPct < 100 || t.MultiplierPct > 500 {
			return errors.New("loyalty tiers must rise in points and use a 100-500% multiplier")
		}
		last = t.MinLifetime
	}
	return nil
}

type Store struct{ pool *pgxpool.Pool }

func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

func (s *Store) Get(ctx context.Context) (Config, error) {
	var raw []byte
	err := s.pool.QueryRow(ctx, `select value from settings where key = 'config'`).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return Default(), nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("load settings: %w", err)
	}
	c := Default()
	if err := json.Unmarshal(raw, &c); err != nil {
		return Config{}, fmt.Errorf("decode settings: %w", err)
	}
	return c, nil
}

func (s *Store) Put(ctx context.Context, c Config) error {
	if err := c.Validate(); err != nil {
		return fmt.Errorf("invalid settings: %w", err)
	}
	raw, err := json.Marshal(c)
	if err != nil {
		return fmt.Errorf("encode settings: %w", err)
	}
	_, err = s.pool.Exec(ctx, `insert into settings (key, value) values ('config', $1)
		on conflict (key) do update set value = excluded.value`, raw)
	if err != nil {
		return fmt.Errorf("save settings: %w", err)
	}
	return nil
}

const (
	CustomerWindowDays = 14
	OwnerHorizonDays   = 30
)

func AddDays(day string, n int) (string, error) {
	t, err := time.Parse("2006-01-02", day)
	if err != nil {
		return "", fmt.Errorf("parse day %q: %w", day, err)
	}
	return t.AddDate(0, 0, n).Format("2006-01-02"), nil
}
