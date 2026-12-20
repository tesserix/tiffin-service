// Package settings loads the owner-editable business configuration.
package settings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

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

type Config struct {
	Timezone           string        `json:"timezone"`
	DeliveryTime       string        `json:"delivery_time"`
	Kitchen            billing.Point `json:"kitchen"`
	OrderCutoffMinutes int           `json:"order_cutoff_minutes"`
	ModifyLeadMinutes  int           `json:"modify_lead_minutes"`
	FreeLeadMinutes    int           `json:"free_lead_minutes"`
	Tiers              []Tier        `json:"cancellation_tiers"`
	Bands              []Band        `json:"delivery_bands"`
}

func Default() Config {
	return Config{
		Timezone:           "Australia/Melbourne",
		DeliveryTime:       "12:00",
		Kitchen:            billing.Point{Lat: -37.8136, Lng: 144.9631},
		OrderCutoffMinutes: 180,
		ModifyLeadMinutes:  24 * 60,
		FreeLeadMinutes:    24 * 60,
		Tiers:              []Tier{{6 * 60, 10}, {3 * 60, 50}, {15, 100}},
		Bands:              []Band{{7, 0}, {12, 350}, {20, 700}, {0, 1200}},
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

// DeliveryAt returns the delivery instant for a YYYY-MM-DD day in the kitchen time zone.
func (c Config) DeliveryAt(day string) (time.Time, error) {
	loc, err := c.Location()
	if err != nil {
		return time.Time{}, err
	}
	t, err := time.ParseInLocation("2006-01-02 15:04", day+" "+c.DeliveryTime, loc)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse delivery time for %q: %w", day, err)
	}
	return t, nil
}

// Today is the kitchen-local calendar day for now.
func (c Config) Today(now time.Time) (string, error) {
	loc, err := c.Location()
	if err != nil {
		return "", err
	}
	return now.In(loc).Format("2006-01-02"), nil
}

func (c Config) Validate() error {
	if _, err := c.Location(); err != nil {
		return err
	}
	if _, err := time.Parse("15:04", c.DeliveryTime); err != nil {
		return fmt.Errorf("delivery_time must be HH:MM: %w", err)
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
