package delivery

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tesserix/tiffin-service/api/internal/billing"
	"github.com/tesserix/tiffin-service/api/internal/kitchen"
	"github.com/tesserix/tiffin-service/api/internal/settings"
)

const (
	avgSpeedKmh = 30.0
	stopMinutes = 4
)

type Stop struct {
	kitchen.Card
	Seq     int       `json:"seq"`
	Located bool      `json:"located"`
	LegKm   float64   `json:"leg_km"`
	CumKm   float64   `json:"cum_km"`
	EtaAt   time.Time `json:"eta_at"`
	Late    bool      `json:"late"`
}

type Run struct {
	Date               string    `json:"date"`
	WindowStart        time.Time `json:"window_start"`
	WindowEnd          time.Time `json:"window_end"`
	Stops              []Stop    `json:"stops"`
	Done               []Stop    `json:"done"`
	TotalKm            float64   `json:"total_km"`
	CollectedCents     int       `json:"collected_cents"`
	RemainingCashCents int       `json:"remaining_cash_cents"`
}

type Service struct {
	pool     *pgxpool.Pool
	settings *settings.Store
	kitchen  *kitchen.Service
	now      func() time.Time
}

func NewService(pool *pgxpool.Pool, st *settings.Store, k *kitchen.Service, now func() time.Time) *Service {
	return &Service{pool: pool, settings: st, kitchen: k, now: now}
}

func (s *Service) Pool() *pgxpool.Pool { return s.pool }

// Run is the day's route: live orders in drive order from the kitchen, with arrival estimates, plus what is already delivered.
func (s *Service) Run(ctx context.Context, day string) (Run, error) {
	cfg, err := s.settings.Get(ctx)
	if err != nil {
		return Run{}, err
	}
	start, err := cfg.DeliveryAt(day)
	if err != nil {
		return Run{}, err
	}
	end, err := cfg.DeliveryUntil(day)
	if err != nil {
		return Run{}, err
	}
	cards, err := s.kitchen.Queue(ctx, day)
	if err != nil {
		return Run{}, err
	}
	points, err := s.points(ctx, day)
	if err != nil {
		return Run{}, err
	}
	run := Run{Date: day, WindowStart: start, WindowEnd: end, Stops: []Stop{}, Done: []Stop{}}
	byID := map[string]kitchen.Card{}
	var inputs []StopInput
	for _, c := range cards {
		c.Dietary = "" // Kitchen notes stay off the delivery manifest.
		switch c.Status {
		case "cancelled":
		case "delivered":
			run.Done = append(run.Done, Stop{Card: c})
			run.CollectedCents += c.CollectCents
		default:
			byID[c.ID] = c
			p, ok := points[c.ID]
			inputs = append(inputs, StopInput{ID: c.ID, Point: p, Located: ok})
			if c.PaymentMethod == "cod" {
				run.RemainingCashCents += c.CollectCents
			}
		}
	}
	leave := start
	if n := s.now(); n.After(leave) {
		leave = n
	}
	for _, p := range Plan(cfg.Kitchen, inputs) {
		eta := leave.Add(time.Duration(p.CumKm / avgSpeedKmh * float64(time.Hour))).Add(time.Duration(p.Seq-1) * stopMinutes * time.Minute)
		run.Stops = append(run.Stops, Stop{Card: byID[p.ID], Seq: p.Seq, Located: p.Located, LegKm: p.LegKm, CumKm: p.CumKm, EtaAt: eta, Late: eta.After(end)})
		run.TotalKm = p.CumKm
	}
	return run, nil
}

func (s *Service) points(ctx context.Context, day string) (map[string]billing.Point, error) {
	rows, err := s.pool.Query(ctx, `select id::text, lat, lng from order_days where day = $1::date and lat is not null and lng is not null`, day)
	if err != nil {
		return nil, fmt.Errorf("load stop locations: %w", err)
	}
	defer rows.Close()
	out := map[string]billing.Point{}
	for rows.Next() {
		var id string
		var p billing.Point
		if err := rows.Scan(&id, &p.Lat, &p.Lng); err != nil {
			return nil, fmt.Errorf("scan stop location: %w", err)
		}
		out[id] = p
	}
	return out, rows.Err()
}

// StartRun sends every ready order out for delivery and reports how many moved.
func (s *Service) StartRun(ctx context.Context, day, actor string) (int, error) {
	tag, err := s.pool.Exec(ctx, `with moved as (
		update order_days set status = 'out_for_delivery' where day = $1::date and status = 'ready' returning id
	) insert into kitchen_events(day_id,actor,action) select id,$2,'out_for_delivery' from moved`, day, actor)
	if err != nil {
		return 0, fmt.Errorf("start run: %w", err)
	}
	return int(tag.RowsAffected()), nil
}
