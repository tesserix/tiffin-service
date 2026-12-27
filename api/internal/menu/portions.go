package menu

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

var ErrPortionConflict = errors.New("portions changed since you opened this page. Reload the latest values before saving")

type Serving struct {
	Size     string `json:"size"`
	Pieces   int    `json:"pieces"`
	Amount   *int   `json:"amount"`
	Revision int64  `json:"revision"`
}

type PortionProfile struct {
	Profile   string    `json:"profile"`
	PieceUnit string    `json:"piece_unit"`
	Measure   string    `json:"measure"`
	Dishes    []string  `json:"dishes"`
	Sizes     []Serving `json:"sizes"`
}

const servingOrder = "case size when 'small' then 1 when 'medium' then 2 else 3 end"

func (s *Service) Portions(ctx context.Context) ([]PortionProfile, error) {
	rows, err := s.store.pool.Query(ctx, `select r.profile, r.piece_unit, coalesce(r.measure,''),
		array(select distinct c.dish from portion_catalogue c join items i on i.portion_id=c.id
			where c.profile=r.profile and i.active order by c.dish),
		r.size, r.pieces, r.amount, r.revision from portion_rules r order by r.profile, `+servingOrder)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PortionProfile
	for rows.Next() {
		var p PortionProfile
		var v Serving
		if err := rows.Scan(&p.Profile, &p.PieceUnit, &p.Measure, &p.Dishes, &v.Size, &v.Pieces, &v.Amount, &v.Revision); err != nil {
			return nil, err
		}
		if len(out) == 0 || out[len(out)-1].Profile != p.Profile {
			out = append(out, p)
		}
		last := &out[len(out)-1]
		last.Sizes = append(last.Sizes, v)
	}
	return out, rows.Err()
}

func sameServing(a, b Serving) bool {
	return a.Pieces == b.Pieces && (a.Amount == nil && b.Amount == nil ||
		a.Amount != nil && b.Amount != nil && *a.Amount == *b.Amount)
}

// UpdatePortions locks a whole profile in size order. A retry of a completed
// edit is a no-op, while a conflicting draft cannot undo another cook's save.
func (s *Service) UpdatePortions(ctx context.Context, actor, profile string, sizes []Serving) error {
	if len(sizes) != len(sizeOrder) {
		return fmt.Errorf("%w: include all sizes", ErrInvalid)
	}
	return pgx.BeginFunc(ctx, s.store.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "select set_config('md.actor',$1,true)", actor); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `select size,pieces,amount,revision from portion_rules
			where profile=$1 order by `+servingOrder+" for update", profile)
		if err != nil {
			return err
		}
		current, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Serving])
		if err != nil {
			return err
		}
		if len(current) != len(sizes) {
			return ErrNotFound
		}
		changed, stale := false, false
		for i, v := range sizes {
			old := current[i]
			if v.Size != old.Size || v.Revision < 1 || v.Pieces < 1 || v.Pieces > 2147483647 ||
				(v.Amount == nil) != (old.Amount == nil) || v.Amount != nil && (*v.Amount < 1 || *v.Amount > 2147483647) {
				return fmt.Errorf("%w: enter positive whole numbers for each size", ErrInvalid)
			}
			if i > 0 && v.Amount != nil && sizes[i-1].Amount != nil && *v.Amount <= *sizes[i-1].Amount {
				return fmt.Errorf("%w: quantities must increase from small to large", ErrInvalid)
			}
			changed = changed || !sameServing(old, v)
			stale = stale || old.Revision != v.Revision
		}
		if !changed {
			return nil
		}
		if stale {
			return ErrPortionConflict
		}
		for i, v := range sizes {
			if sameServing(current[i], v) {
				continue
			}
			tag, err := tx.Exec(ctx, `update portion_rules set pieces=$3, amount=$4 where profile=$1 and size=$2`,
				profile, v.Size, v.Pieces, v.Amount)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 1 {
				return ErrPortionConflict
			}
		}
		return nil
	})
}
