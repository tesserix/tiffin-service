// Package kitchen is the chef's view: the per-day queue, prep totals and status flow.
package kitchen

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tesserix/tiffin-service/api/internal/loyalty"
	"github.com/tesserix/tiffin-service/api/internal/pii"
	"github.com/tesserix/tiffin-service/api/internal/settings"
)

var (
	ErrNotFound      = errors.New("order day not found")
	ErrBadTransition = errors.New("status cannot move that way")
)

var next = map[string]string{
	"placed":           "accepted",
	"accepted":         "preparing",
	"preparing":        "ready",
	"ready":            "out_for_delivery",
	"out_for_delivery": "delivered",
}

type Line struct {
	Name string `json:"name"`
	Qty  int    `json:"qty"`
}

type Card struct {
	PaymentReference string    `json:"payment_reference"`
	Dietary          string    `json:"dietary,omitempty"`
	ID               string    `json:"id"`
	Date             string    `json:"date"`
	DeliverAt        time.Time `json:"deliver_at"`
	Status           string    `json:"status"`
	CustomerName     string    `json:"customer_name"`
	PhoneMasked      string    `json:"phone_masked"`
	Area             string    `json:"area"`
	HasNotes         bool      `json:"has_notes"`
	DistanceKm       float64   `json:"distance_km"`
	PaymentMethod    string    `json:"payment_method"`
	TotalCents       int       `json:"total_cents"`
	CollectCents     int       `json:"collect_cents"`
	CancelFeeCents   int       `json:"cancel_fee_cents"`
	Lines            []Line    `json:"lines"`
}

type PrepItem struct {
	Name string `json:"name"`
	Qty  int    `json:"qty"`
}

type Service struct {
	pool     *pgxpool.Pool
	settings *settings.Store
}

func NewService(pool *pgxpool.Pool, st *settings.Store) *Service {
	return &Service{pool: pool, settings: st}
}

// Queue lists every order for one delivery day. COD cash to collect includes any carried cancellation fees on the order's first live day.
func (s *Service) Queue(ctx context.Context, day string) ([]Card, error) {
	rows, err := s.pool.Query(ctx, `select d.id, d.day::text, d.deliver_at, d.status, u.name, d.phone, d.address_text,
		d.instructions <> '', d.distance_km, o.payment_method, d.total_cents,
		p.collect_cents,p.payment_reference,
        d.cancel_fee_cents,o.dietary
		from order_days d join day_collections p on p.day_id=d.id join orders o on o.id = d.order_id join users u on u.id = o.user_id
		where d.day = $1::date
		order by array_position(array['placed','accepted','preparing','ready','out_for_delivery','delivered','cancelled'], d.status), d.created_at`, day)
	if err != nil {
		return nil, fmt.Errorf("load queue: %w", err)
	}
	cards, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Card, error) {
		var c Card
		var phone, address string
		err := r.Scan(&c.ID, &c.Date, &c.DeliverAt, &c.Status, &c.CustomerName, &phone, &address,
			&c.HasNotes, &c.DistanceKm, &c.PaymentMethod, &c.TotalCents, &c.CollectCents, &c.PaymentReference, &c.CancelFeeCents, &c.Dietary)
		c.CustomerName, c.PhoneMasked, c.Area = pii.ShortName(c.CustomerName), pii.MaskPhone(phone), areaOf(address)
		return c, err
	})
	if err != nil {
		return nil, fmt.Errorf("read queue: %w", err)
	}
	if len(cards) == 0 {
		return []Card{}, nil
	}
	ids := make([]string, len(cards))
	idx := map[string]int{}
	for i, c := range cards {
		ids[i] = c.ID
		idx[c.ID] = i
	}
	lrows, err := s.pool.Query(ctx, `select order_day_id::text, name, qty from order_lines where order_day_id::text = any($1) order by name`, ids)
	if err != nil {
		return nil, fmt.Errorf("load queue lines: %w", err)
	}
	defer lrows.Close()
	for lrows.Next() {
		var id string
		var l Line
		if err := lrows.Scan(&id, &l.Name, &l.Qty); err != nil {
			return nil, fmt.Errorf("scan queue line: %w", err)
		}
		cards[idx[id]].Lines = append(cards[idx[id]].Lines, l)
	}
	return cards, lrows.Err()
}

// Prep totals what to cook for a day, excluding cancelled orders.
func (s *Service) Prep(ctx context.Context, day string) ([]PrepItem, error) {
	rows, err := s.pool.Query(ctx, `select l.name, sum(l.qty)::int from order_lines l join order_days d on d.id = l.order_day_id
		where d.day = $1::date and d.status <> 'cancelled' group by l.name order by 2 desc, l.name`, day)
	if err != nil {
		return nil, fmt.Errorf("load prep: %w", err)
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[PrepItem])
	if err != nil {
		return nil, fmt.Errorf("read prep: %w", err)
	}
	if items == nil {
		items = []PrepItem{}
	}
	return items, nil
}

// Advance moves a day one step; reaching delivered fulfils the order and credits loyalty points once.
func (s *Service) Advance(ctx context.Context, dayID, to string) error {
	return s.AdvanceWithReceipt(ctx, dayID, to, "")
}

func (s *Service) AdvanceWithReceipt(ctx context.Context, dayID, to, verifier string) error {
	cfg, err := s.settings.Get(ctx)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var status, method string
		err := tx.QueryRow(ctx, `select d.status,o.payment_method from order_days d join orders o on o.id=d.order_id where d.id::text=$1 for update of d`, dayID).Scan(&status, &method)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("lock day: %w", err)
		}
		if next[status] != to {
			return fmt.Errorf("%w: %s to %s", ErrBadTransition, status, to)
		}
		if to == "delivered" && method == "payid" {
			if verifier == "" {
				return fmt.Errorf("%w: verify the PayID receipt before marking delivered", ErrBadTransition)
			}
		} else {
			verifier = ""
		}
		if _, err := tx.Exec(ctx, `update order_days set status = $2,payid_received_by=nullif($3,'')::uuid,
 payid_received_at=case when $3<>'' then now() end where id::text = $1`, dayID, to, verifier); err != nil {
			return fmt.Errorf("advance day: %w", err)
		}
		if to == "delivered" {
			return loyalty.Earn(ctx, tx, cfg, dayID)
		}
		return nil
	})
}

// areaOf keeps only "suburb postcode" from "street, suburb postcode".
func areaOf(address string) string {
	if _, area, ok := strings.Cut(address, ", "); ok {
		return area
	}
	return ""
}

type Contact struct {
	Name         string `json:"name"`
	Phone        string `json:"phone"`
	Address      string `json:"address"`
	Instructions string `json:"instructions"`
}

// Contact returns a delivery's full contact details and records who looked.
func (s *Service) Contact(ctx context.Context, adminID, dayID string) (Contact, error) {
	var c Contact
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `select u.name, d.phone, d.address_text, d.instructions from order_days d
			join orders o on o.id = d.order_id join users u on u.id = o.user_id where d.id::text = $1`, dayID).
			Scan(&c.Name, &c.Phone, &c.Address, &c.Instructions)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("load contact: %w", err)
		}
		if _, err := tx.Exec(ctx, `insert into pii_access (admin_user_id, subject_kind, subject_id) values ($1, 'order_day', $2::uuid)`, adminID, dayID); err != nil {
			return fmt.Errorf("record contact access: %w", err)
		}
		return nil
	})
	return c, err
}
