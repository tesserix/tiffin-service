// Package menu owns items, thalis and which of them are published on which day.
package menu

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tesserix/tiffin-service/api/internal/settings"
)

var (
	ErrInvalid        = errors.New("invalid input")
	ErrNotFound       = errors.New("not found")
	ErrOutsideHorizon = errors.New("day is outside the publishing window")
	ErrUnknownItem    = errors.New("unknown item")
)

type Item struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Kind        string `json:"kind"`
	PriceCents  int    `json:"price_cents"`
	PhotoKey    string `json:"photo_key"`
	Active      bool   `json:"active"`
}

type ItemInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Kind        string `json:"kind"`
	PriceCents  int    `json:"price_cents"`
	Active      bool   `json:"active"`
}

type Day struct {
	Date  string `json:"date"`
	Items []Item `json:"items"`
}

func (in ItemInput) validate() error {
	switch {
	case strings.TrimSpace(in.Name) == "":
		return fmt.Errorf("%w: name is required", ErrInvalid)
	case in.Kind != "item" && in.Kind != "thali":
		return fmt.Errorf("%w: kind must be item or thali", ErrInvalid)
	case in.PriceCents < 0:
		return fmt.Errorf("%w: price must not be negative", ErrInvalid)
	}
	return nil
}

type Store struct{ pool *pgxpool.Pool }

func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

const itemCols = `id, name, description, kind, price_cents, photo_key, active`

func scanItem(row pgx.Row) (Item, error) {
	var it Item
	err := row.Scan(&it.ID, &it.Name, &it.Description, &it.Kind, &it.PriceCents, &it.PhotoKey, &it.Active)
	return it, err
}

func (s *Store) create(ctx context.Context, in ItemInput) (Item, error) {
	it, err := scanItem(s.pool.QueryRow(ctx, `insert into items (name, description, kind, price_cents, active)
		values ($1,$2,$3,$4,$5) returning `+itemCols, strings.TrimSpace(in.Name), in.Description, in.Kind, in.PriceCents, in.Active))
	if err != nil {
		return Item{}, fmt.Errorf("insert item: %w", err)
	}
	return it, nil
}

func (s *Store) update(ctx context.Context, id string, in ItemInput) (Item, error) {
	it, err := scanItem(s.pool.QueryRow(ctx, `update items set name=$2, description=$3, kind=$4, price_cents=$5, active=$6
		where id=$1 returning `+itemCols, id, strings.TrimSpace(in.Name), in.Description, in.Kind, in.PriceCents, in.Active))
	if errors.Is(err, pgx.ErrNoRows) {
		return Item{}, ErrNotFound
	}
	if err != nil {
		return Item{}, fmt.Errorf("update item %s: %w", id, err)
	}
	return it, nil
}

func (s *Store) SetPhoto(ctx context.Context, id, key string) error {
	tag, err := s.pool.Exec(ctx, `update items set photo_key=$2 where id=$1`, id, key)
	if err != nil {
		return fmt.Errorf("set photo %s: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) Items(ctx context.Context) ([]Item, error) {
	rows, err := s.pool.Query(ctx, `select `+itemCols+` from items order by kind desc, name`)
	if err != nil {
		return nil, fmt.Errorf("list items: %w", err)
	}
	items, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Item, error) { return scanItem(r) })
	if err != nil {
		return nil, fmt.Errorf("read items: %w", err)
	}
	return items, nil
}

func (s *Store) setDay(ctx context.Context, day string, itemIDs []string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `delete from menu_days where day = $1::date`, day); err != nil {
			return fmt.Errorf("clear day: %w", err)
		}
		for _, id := range itemIDs {
			tag, err := tx.Exec(ctx, `insert into menu_days (day, item_id) select $1::date, id from items where id::text = $2
				on conflict do nothing`, day, id)
			if err != nil {
				return fmt.Errorf("add item %s: %w", id, err)
			}
			if tag.RowsAffected() == 0 {
				return ErrUnknownItem
			}
		}
		return nil
	})
}

// window lists published days in [from, to]; activeOnly hides retired items from customers.
func (s *Store) window(ctx context.Context, from, to string, activeOnly bool) ([]Day, error) {
	rows, err := s.pool.Query(ctx, `select m.day::text, i.id, i.name, i.description, i.kind, i.price_cents, i.photo_key, i.active
		from menu_days m join items i on i.id = m.item_id
		where m.day between $1::date and $2::date and (i.active or not $3)
		order by m.day, i.kind desc, i.name`, from, to, activeOnly)
	if err != nil {
		return nil, fmt.Errorf("query menu: %w", err)
	}
	defer rows.Close()
	var days []Day
	for rows.Next() {
		var date string
		var it Item
		if err := rows.Scan(&date, &it.ID, &it.Name, &it.Description, &it.Kind, &it.PriceCents, &it.PhotoKey, &it.Active); err != nil {
			return nil, fmt.Errorf("scan menu: %w", err)
		}
		if len(days) == 0 || days[len(days)-1].Date != date {
			days = append(days, Day{Date: date})
		}
		days[len(days)-1].Items = append(days[len(days)-1].Items, it)
	}
	return days, rows.Err()
}

type Service struct {
	store    *Store
	settings *settings.Store
	now      func() time.Time
}

func NewService(store *Store, st *settings.Store, now func() time.Time) *Service {
	return &Service{store: store, settings: st, now: now}
}

func (s *Service) today(ctx context.Context) (string, error) {
	cfg, err := s.settings.Get(ctx)
	if err != nil {
		return "", err
	}
	return cfg.Today(s.now())
}

func (s *Service) CreateItem(ctx context.Context, in ItemInput) (Item, error) {
	if err := in.validate(); err != nil {
		return Item{}, err
	}
	return s.store.create(ctx, in)
}

func (s *Service) UpdateItem(ctx context.Context, id string, in ItemInput) (Item, error) {
	if err := in.validate(); err != nil {
		return Item{}, err
	}
	return s.store.update(ctx, id, in)
}

func (s *Service) SetPhoto(ctx context.Context, id, key string) error {
	return s.store.SetPhoto(ctx, id, key)
}

func (s *Service) Items(ctx context.Context) ([]Item, error) { return s.store.Items(ctx) }

// SetDay publishes the given items for one day, replacing any earlier selection.
func (s *Service) SetDay(ctx context.Context, day string, itemIDs []string) error {
	today, err := s.today(ctx)
	if err != nil {
		return err
	}
	last, err := settings.AddDays(today, settings.OwnerHorizonDays-1)
	if err != nil {
		return err
	}
	if day < today || day > last {
		return fmt.Errorf("%w: %s", ErrOutsideHorizon, day)
	}
	return s.store.setDay(ctx, day, itemIDs)
}

// CustomerMenu is today through today+13 with only active items.
func (s *Service) CustomerMenu(ctx context.Context) ([]Day, error) {
	return s.rangeFromToday(ctx, settings.CustomerWindowDays, true)
}

// OwnerMenu is today through today+29 including retired items, so the owner can fix them.
func (s *Service) OwnerMenu(ctx context.Context) ([]Day, error) {
	return s.rangeFromToday(ctx, settings.OwnerHorizonDays, false)
}

func (s *Service) rangeFromToday(ctx context.Context, days int, activeOnly bool) ([]Day, error) {
	today, err := s.today(ctx)
	if err != nil {
		return nil, err
	}
	last, err := settings.AddDays(today, days-1)
	if err != nil {
		return nil, err
	}
	return s.store.window(ctx, today, last, activeOnly)
}
