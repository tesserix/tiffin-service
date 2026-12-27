// Package availability decides whether a day can take new orders: schedule, cutoff, pause and meal cap.
package availability

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tesserix/tiffin-service/api/internal/settings"
)

const (
	ReasonPaused    = "paused"
	ReasonClosedDay = "closed_day"
	ReasonCutoff    = "cutoff"
	ReasonSoldOut   = "sold_out"
)

var (
	ErrPaused    = errors.New("the kitchen is not taking new orders right now")
	ErrClosedDay = errors.New("the kitchen is closed that day")
	ErrCutoff    = errors.New("ordering for that day has closed")
	ErrSoldOut   = errors.New("not enough meals left for that day")
)

type Override struct {
	Closed   bool
	MaxMeals *int
	Note     string
}

type Status struct {
	Open     bool      `json:"open"`
	Reason   string    `json:"reason,omitempty"`
	CutoffAt time.Time `json:"cutoff_at"`
	Left     *int      `json:"left,omitempty"`
	Note     string    `json:"note,omitempty"`
}

// Compute is the single rule for whether a day accepts new orders at now.
func Compute(c settings.Config, day string, ov *Override, used int, now time.Time) (Status, error) {
	rule, err := c.Rule(day)
	if err != nil {
		return Status{}, err
	}
	cutoff, err := c.CutoffAt(day)
	if err != nil {
		return Status{}, err
	}
	st := Status{CutoffAt: cutoff}
	cap := c.MaxMealsPerDay
	if ov != nil {
		st.Note = ov.Note
		if ov.MaxMeals != nil {
			cap = *ov.MaxMeals
		}
	}
	if cap > 0 {
		left := max(cap-used, 0)
		st.Left = &left
	}
	switch {
	case c.PauseOrders:
		st.Reason = ReasonPaused
	case !rule.Open || (ov != nil && ov.Closed):
		st.Reason = ReasonClosedDay
	case now.After(cutoff):
		st.Reason = ReasonCutoff
	case st.Left != nil && *st.Left == 0:
		st.Reason = ReasonSoldOut
	default:
		st.Open = true
	}
	return st, nil
}

// Err converts a closed status into the matching sentinel error.
func (s Status) Err() error {
	switch s.Reason {
	case ReasonPaused:
		return ErrPaused
	case ReasonClosedDay:
		return ErrClosedDay
	case ReasonCutoff:
		return ErrCutoff
	case ReasonSoldOut:
		return ErrSoldOut
	}
	return nil
}

type Queryer interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type Service struct {
	pool *pgxpool.Pool
	now  func() time.Time
}

func NewService(pool *pgxpool.Pool, now func() time.Time) *Service {
	return &Service{pool: pool, now: now}
}

// ForDays counts bookings only for days with a capacity limit.
func (s *Service) ForDays(ctx context.Context, q Queryer, c settings.Config, days []string) (map[string]Status, error) {
	ov, err := Overrides(ctx, q, days)
	if err != nil {
		return nil, err
	}
	var capped []string
	for _, day := range days {
		limit := c.MaxMealsPerDay
		if o := ov[day]; o != nil && o.MaxMeals != nil {
			limit = *o.MaxMeals
		}
		if limit > 0 {
			capped = append(capped, day)
		}
	}
	var used map[string]int
	if len(capped) > 0 {
		used, err = Booked(ctx, q, capped)
		if err != nil {
			return nil, err
		}
	}
	out := make(map[string]Status, len(days))
	for _, d := range days {
		o := ov[d]
		st, err := Compute(c, d, o, used[d], s.now())
		if err != nil {
			return nil, err
		}
		out[d] = st
	}
	return out, nil
}

func (s *Service) Pool() Queryer { return s.pool }

func Overrides(ctx context.Context, q Queryer, days []string) (map[string]*Override, error) {
	rows, err := q.Query(ctx, `select day::text, closed, max_meals, note from day_overrides where day::text = any($1)`, days)
	if err != nil {
		return nil, fmt.Errorf("load day overrides: %w", err)
	}
	defer rows.Close()
	out := map[string]*Override{}
	for rows.Next() {
		var day string
		var o Override
		if err := rows.Scan(&day, &o.Closed, &o.MaxMeals, &o.Note); err != nil {
			return nil, fmt.Errorf("scan day override: %w", err)
		}
		out[day] = &o
	}
	return out, rows.Err()
}

// Booked counts meals (not points rewards) on live order days.
func Booked(ctx context.Context, q Queryer, days []string) (map[string]int, error) {
	rows, err := q.Query(ctx, `select day::text, meals from daily_bookings where day::text = any($1)`, days)
	if err != nil {
		return nil, fmt.Errorf("count booked meals: %w", err)
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var day string
		var n int
		if err := rows.Scan(&day, &n); err != nil {
			return nil, fmt.Errorf("scan booked meals: %w", err)
		}
		out[day] = n
	}
	return out, rows.Err()
}

// SetOverride stores the owner's per-date closure or meal cap; an empty override deletes the row.
func (s *Service) SetOverride(ctx context.Context, day string, o Override) error {
	if _, err := time.Parse("2006-01-02", day); err != nil {
		return fmt.Errorf("invalid day %q", day)
	}
	if o.MaxMeals != nil && *o.MaxMeals < 0 {
		return errors.New("max meals must not be negative")
	}
	if !o.Closed && o.MaxMeals == nil && o.Note == "" {
		_, err := s.pool.Exec(ctx, `delete from day_overrides where day = $1::date`, day)
		return err
	}
	_, err := s.pool.Exec(ctx, `insert into day_overrides (day, closed, max_meals, note) values ($1::date,$2,$3,$4)
		on conflict (day) do update set closed = excluded.closed, max_meals = excluded.max_meals, note = excluded.note`, day, o.Closed, o.MaxMeals, o.Note)
	if err != nil {
		return fmt.Errorf("save day override: %w", err)
	}
	return nil
}

type DayView struct {
	Date     string `json:"date"`
	Booked   int    `json:"booked"`
	MaxMeals *int   `json:"max_meals,omitempty"`
	Closed   bool   `json:"closed"`
	Note     string `json:"note"`
	Status
}

// Overview reports each day's status, booked meals and owner override for the owner dashboard.
func (s *Service) Overview(ctx context.Context, c settings.Config, days []string) ([]DayView, error) {
	ov, err := Overrides(ctx, s.pool, days)
	if err != nil {
		return nil, err
	}
	used, err := Booked(ctx, s.pool, days)
	if err != nil {
		return nil, err
	}
	out := make([]DayView, 0, len(days))
	for _, d := range days {
		st, err := Compute(c, d, ov[d], used[d], s.now())
		if err != nil {
			return nil, err
		}
		v := DayView{Date: d, Booked: used[d], Status: st}
		if o := ov[d]; o != nil {
			v.MaxMeals, v.Closed, v.Note = o.MaxMeals, o.Closed, o.Note
		}
		out = append(out, v)
	}
	return out, nil
}
