// Package menu owns items, thalis and which of them are published on which day.
package menu

import (
	"context"
	"errors"
	"fmt"
	"regexp"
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
	ErrTooManyImages  = errors.New("an item can have at most 5 images")
	ErrNeedsImage     = errors.New("an item for sale needs at least 1 image")
)

type Item struct {
	Portion     string   `json:"portion,omitempty"`
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Kind        string   `json:"kind"`
	PriceCents  int      `json:"price_cents"`
	PhotoKey    string   `json:"photo_key"`
	Photos      []string `json:"photos"`
	Sizes       []Size   `json:"sizes"`
	Active      bool     `json:"active"`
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

const (
	MaxImages = 5

	imgCover  = `coalesce((select key from item_images where item_id = %[1]s.id order by position limit 1), '')`
	imgPhotos = `array(select key from item_images where item_id = %[1]s.id order by position)`
)

var itemCols = fmt.Sprintf(`id, name, description, kind, price_cents, `+imgCover+`, active, `+imgPhotos, "items")

var imageKey = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,120}$`)

// PublicPhotoKey excludes nested private objects such as payment receipts.
func PublicPhotoKey(key string) bool { return imageKey.MatchString(key) }

// CheckImageCount is the one rule for how many images an item may have: at most 5, and at least 1 while it is for sale.
func CheckImageCount(n int, active bool) error {
	switch {
	case n > MaxImages:
		return ErrTooManyImages
	case n == 0 && active:
		return ErrNeedsImage
	}
	return nil
}

func scanItem(row pgx.Row) (Item, error) {
	var it Item
	err := row.Scan(&it.ID, &it.Name, &it.Description, &it.Kind, &it.PriceCents, &it.PhotoKey, &it.Active, &it.Photos)
	if it.Photos == nil {
		it.Photos = []string{}
	}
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

var ErrComponent = errors.New("remove this item from its thalis before deleting it or changing its type")

func lockItem(ctx context.Context, tx pgx.Tx, id string) error {
	var found string
	err := tx.QueryRow(ctx, `select id::text from items where id::text=$1 and archived_at is null for update`, id).Scan(&found)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func checkComponent(ctx context.Context, tx pgx.Tx, id string) error {
	var used bool
	err := tx.QueryRow(ctx, `select exists(select from item_components where component_id=$1::uuid)`, id).Scan(&used)
	if err != nil {
		return err
	}
	if used {
		return ErrComponent
	}
	return nil
}

func (s *Service) DeleteItem(ctx context.Context, id string) error {
	today, err := s.today(ctx)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.store.pool, func(tx pgx.Tx) error {
		if err := lockItem(ctx, tx, id); err != nil {
			return err
		}
		if err := checkComponent(ctx, tx, id); err != nil {
			return err
		}
		// Keep the item identity for order lines, reviews and kitchen history.
		if _, err := tx.Exec(ctx, `update items set archived_at=now(), active=false where id=$1::uuid`, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `delete from menu_days where item_id=$1::uuid and day >= $2::date`, id, today); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `delete from item_sizes where item_id=$1::uuid`, id)
		return err
	})
}

func (s *Store) addImage(ctx context.Context, id, key string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var n int
		err := tx.QueryRow(ctx, `select (select count(*) from item_images where item_id = i.id)::int from items i where i.id::text = $1 and i.archived_at is null for update of i`, id).Scan(&n)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("lock item %s: %w", id, err)
		}
		if n >= MaxImages {
			return ErrTooManyImages
		}
		_, err = tx.Exec(ctx, `insert into item_images (item_id, key, position)
			select $1::uuid, $2, coalesce(max(position) + 1, 0) from item_images where item_id = $1::uuid`, id, key)
		if err != nil {
			return fmt.Errorf("add image: %w", err)
		}
		return nil
	})
}

// removeImage drops one image; an item for sale keeps at least one.
func (s *Store) removeImage(ctx context.Context, id, key string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var active bool
		var n int
		err := tx.QueryRow(ctx, `select i.active, (select count(*) from item_images where item_id = i.id)::int from items i where i.id::text = $1 and i.archived_at is null for update of i`, id).Scan(&active, &n)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("lock item %s: %w", id, err)
		}
		tag, err := tx.Exec(ctx, `delete from item_images where item_id::text = $1 and key = $2`, id, key)
		if err != nil {
			return fmt.Errorf("remove image: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return CheckImageCount(n-1, active)
	})
}

// setImages replaces an item's images; the row lock keeps two edits from interleaving.
func (s *Store) setImages(ctx context.Context, id string, keys []string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var active bool
		err := tx.QueryRow(ctx, `select active from items where id::text = $1 and archived_at is null for update`, id).Scan(&active)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("lock item %s: %w", id, err)
		}
		if err := CheckImageCount(len(keys), active); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `delete from item_images where item_id::text = $1`, id); err != nil {
			return fmt.Errorf("clear images: %w", err)
		}
		for i, k := range keys {
			if _, err := tx.Exec(ctx, `insert into item_images (item_id, key, position) values ($1::uuid, $2, $3)`, id, k, i); err != nil {
				return fmt.Errorf("add image: %w", err)
			}
		}
		return nil
	})
}

func (s *Store) Items(ctx context.Context) ([]Item, error) {
	rows, err := s.pool.Query(ctx, `select `+itemCols+` from items where archived_at is null order by kind desc, name`)
	if err != nil {
		return nil, fmt.Errorf("list items: %w", err)
	}
	items, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Item, error) { return scanItem(r) })
	if err != nil {
		return nil, fmt.Errorf("read items: %w", err)
	}
	ptrs := make([]*Item, len(items))
	for i := range items {
		ptrs[i] = &items[i]
	}
	if err := s.attachSizes(ctx, ptrs); err != nil {
		return nil, err
	}
	return items, nil
}

func (s *Store) setDay(ctx context.Context, day string, itemIDs []string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `delete from menu_days where day = $1::date`, day); err != nil {
			return fmt.Errorf("clear day: %w", err)
		}
		for _, id := range itemIDs {
			tag, err := tx.Exec(ctx, `insert into menu_days (day, item_id) select $1::date, id from items where id::text = $2 and archived_at is null for share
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
	rows, err := s.pool.Query(ctx, `select m.day::text, i.id, coalesce(p.display_name,i.name), coalesce(p.label,''), i.description, i.kind, i.price_cents, `+fmt.Sprintf(imgCover, "i")+`, i.active, `+fmt.Sprintf(imgPhotos, "i")+`
		from menu_days m join items i on i.id = m.item_id
		left join menu_portions p on p.item_id=i.id and not p.sized
		where m.day between $1::date and $2::date and i.archived_at is null and (i.active or not $3)
		order by m.day, i.kind desc, i.name`, from, to, activeOnly)
	if err != nil {
		return nil, fmt.Errorf("query menu: %w", err)
	}
	defer rows.Close()
	var days []Day
	for rows.Next() {
		var date string
		var it Item
		if err := rows.Scan(&date, &it.ID, &it.Name, &it.Portion, &it.Description, &it.Kind, &it.PriceCents, &it.PhotoKey, &it.Active, &it.Photos); err != nil {
			return nil, fmt.Errorf("scan menu: %w", err)
		}
		if len(days) == 0 || days[len(days)-1].Date != date {
			days = append(days, Day{Date: date})
		}
		days[len(days)-1].Items = append(days[len(days)-1].Items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var all []*Item
	for i := range days {
		for j := range days[i].Items {
			all = append(all, &days[i].Items[j])
		}
	}
	return days, s.attachSizes(ctx, all)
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
	var it Item
	err := pgx.BeginFunc(ctx, s.store.pool, func(tx pgx.Tx) error {
		if err := lockItem(ctx, tx, id); err != nil {
			return err
		}
		if in.Active {
			var n int
			if err := tx.QueryRow(ctx, `select count(*) from item_images where item_id=$1::uuid`, id).Scan(&n); err != nil {
				return err
			}
			if err := CheckImageCount(n, true); err != nil {
				return err
			}
		}
		if in.Kind == "thali" {
			if err := checkComponent(ctx, tx, id); err != nil {
				return err
			}
		} else if _, err := tx.Exec(ctx, `delete from item_sizes where item_id=$1::uuid`, id); err != nil {
			return err
		}
		var err error
		it, err = scanItem(tx.QueryRow(ctx, `update items set name=$2, description=$3, kind=$4,
			price_cents=coalesce((select min(price_cents) from item_sizes where item_id=$1::uuid),$5),
			active=$6 where id=$1::uuid returning `+itemCols, id, strings.TrimSpace(in.Name), in.Description, in.Kind, in.PriceCents, in.Active))
		return err
	})
	return it, err
}

func (s *Service) AddImage(ctx context.Context, id, key string) error {
	if !imageKey.MatchString(key) {
		return fmt.Errorf("%w: bad image key", ErrInvalid)
	}
	return s.store.addImage(ctx, id, key)
}

func (s *Service) RemoveImage(ctx context.Context, id, key string) error {
	return s.store.removeImage(ctx, id, key)
}

// SetImages replaces an item's images in order; the first is the cover.
func (s *Service) SetImages(ctx context.Context, id string, keys []string) error {
	seen := map[string]bool{}
	for _, k := range keys {
		if !imageKey.MatchString(k) || seen[k] {
			return fmt.Errorf("%w: bad or repeated image key", ErrInvalid)
		}
		seen[k] = true
	}
	if err := CheckImageCount(len(keys), false); err != nil {
		return err
	}
	return s.store.setImages(ctx, id, keys)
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
