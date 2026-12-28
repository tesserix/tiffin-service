package menu

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

var sizeOrder = map[string]int{"small": 0, "medium": 1, "large": 2}

var ErrNeedsSize = errors.New("choose a size for this thali")

type Component struct {
	ItemID string `json:"item_id"`
	Name   string `json:"name"`
	Qty    int    `json:"qty"`
}

type Size struct {
	Portion    string      `json:"portion,omitempty"`
	Size       string      `json:"size"`
	PriceCents int         `json:"price_cents"`
	Components []Component `json:"components"`
}

type SizeInput struct {
	Size       string `json:"size"`
	PriceCents int    `json:"price_cents"`
	Components []struct {
		ItemID string `json:"item_id"`
		Qty    int    `json:"qty"`
	} `json:"components"`
}

func validateSizes(id string, in []SizeInput) error {
	if len(in) == 0 {
		return fmt.Errorf("%w: add at least one size", ErrInvalid)
	}
	seen := map[string]bool{}
	for _, sz := range in {
		if _, ok := sizeOrder[sz.Size]; !ok || seen[sz.Size] {
			return fmt.Errorf("%w: sizes are small, medium or large, once each", ErrInvalid)
		}
		seen[sz.Size] = true
		if sz.PriceCents < 0 {
			return fmt.Errorf("%w: price must not be negative", ErrInvalid)
		}
		if len(sz.Components) == 0 {
			return fmt.Errorf("%w: the %s size needs at least one item", ErrInvalid, sz.Size)
		}
		comps := map[string]bool{}
		for _, c := range sz.Components {
			if c.Qty < 1 || c.Qty > 20 || c.ItemID == id || comps[c.ItemID] {
				return fmt.Errorf("%w: each item once per size, quantity 1-20, not the thali itself", ErrInvalid)
			}
			comps[c.ItemID] = true
		}
	}
	return nil
}

// setSizes replaces a thali's sizes and keeps items.price_cents at the cheapest size for "from" prices.
func (s *Store) setSizes(ctx context.Context, id string, in []SizeInput) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var kind string
		err := tx.QueryRow(ctx, `select kind from items where id::text = $1 and archived_at is null for update`, id).Scan(&kind)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("lock thali %s: %w", id, err)
		}
		if kind != "thali" {
			return fmt.Errorf("%w: only a thali has sizes", ErrInvalid)
		}
		if _, err := tx.Exec(ctx, `delete from item_sizes where item_id::text = $1`, id); err != nil {
			return fmt.Errorf("clear sizes: %w", err)
		}
		cheapest := in[0].PriceCents
		for _, sz := range in {
			cheapest = min(cheapest, sz.PriceCents)
			if _, err := tx.Exec(ctx, `insert into item_sizes (item_id, size, price_cents) values ($1::uuid,$2,$3)`, id, sz.Size, sz.PriceCents); err != nil {
				return fmt.Errorf("add size: %w", err)
			}
			for _, c := range sz.Components {
				tag, err := tx.Exec(ctx, `insert into item_components (item_id, size, component_id, qty)
					select $1::uuid, $2, i.id, $4 from items i where i.id::text = $3 and i.kind = 'item' and i.archived_at is null for share`, id, sz.Size, c.ItemID, c.Qty)
				if err != nil {
					return fmt.Errorf("add component: %w", err)
				}
				if tag.RowsAffected() == 0 {
					return fmt.Errorf("%w: components must be existing single items", ErrInvalid)
				}
			}
		}
		_, err = tx.Exec(ctx, `update items set price_cents = $2 where id::text = $1`, id, cheapest)
		return err
	})
}

// attachSizes fills Sizes for every thali in the given items, in small, medium, large order.
func (s *Store) attachSizes(ctx context.Context, items []*Item) error {
	byID := map[string][]*Item{}
	ids := make([]string, 0, len(items))
	for _, it := range items {
		it.Sizes = []Size{}
		if it.Kind == "thali" {
			byID[it.ID] = append(byID[it.ID], it)
			ids = append(ids, it.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := s.pool.Query(ctx, `select z.item_id::text, z.size, z.price_cents, coalesce(p.label, ''),
		coalesce(c.component_id::text, ''),
		case when p.counted and cp.profile=p.profile then cp.dish || ' · ' || p.label else coalesce(i.name, '') end,
		coalesce(c.qty, 0)
		from item_sizes z left join item_components c on c.item_id = z.item_id and c.size = z.size
		left join items i on i.id = c.component_id
		left join menu_portions p on p.item_id=z.item_id and p.sized and p.size=z.size
		left join portion_catalogue cp on cp.id=i.portion_id
		where z.item_id::text = any($1) order by z.item_id, z.size, i.name`, ids)
	if err != nil {
		return fmt.Errorf("load sizes: %w", err)
	}
	defer rows.Close()
	built := map[string][]Size{}
	for rows.Next() {
		var id, size, portion, compID, compName string
		var price, qty int
		if err := rows.Scan(&id, &size, &price, &portion, &compID, &compName, &qty); err != nil {
			return fmt.Errorf("scan sizes: %w", err)
		}
		z := built[id]
		if n := len(z); n == 0 || z[n-1].Size != size {
			z = append(z, Size{Size: size, Portion: portion, PriceCents: price, Components: []Component{}})
		}
		if compID != "" {
			z[len(z)-1].Components = append(z[len(z)-1].Components, Component{ItemID: compID, Name: compName, Qty: qty})
		}
		built[id] = z
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for id, copies := range byID {
		sortSizes(built[id])
		for _, it := range copies {
			it.Sizes = append([]Size{}, built[id]...)
		}
	}
	return nil
}

func sortSizes(z []Size) {
	for i := 1; i < len(z); i++ {
		for j := i; j > 0 && sizeOrder[z[j].Size] < sizeOrder[z[j-1].Size]; j-- {
			z[j], z[j-1] = z[j-1], z[j]
		}
	}
}

func (s *Service) SetSizes(ctx context.Context, id string, in []SizeInput) error {
	if err := validateSizes(id, in); err != nil {
		return err
	}
	return s.store.setSizes(ctx, id, in)
}
