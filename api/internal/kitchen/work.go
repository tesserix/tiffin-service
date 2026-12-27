package kitchen

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

func logWork(ctx context.Context, tx pgx.Tx, actor, day, line, action string) error {
	_, err := tx.Exec(ctx, `insert into kitchen_events(actor,day_id,line_id,action) values($1,$2,nullif($3,'')::uuid,$4)`, actor, day, line, action)
	return err
}

// Work locks the same delivery as edits, cancellations and dispatch. The last
// completed line moves the delivery to ready in the same transaction.
func (s *Service) Work(ctx context.Context, actor, day, line, action string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var status string
		err := tx.QueryRow(ctx, `select status from order_days where id::text=$1 for update`, day).Scan(&status)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if status != "accepted" && status != "preparing" {
			return ErrBadTransition
		}
		var last, owner string
		err = tx.QueryRow(ctx, `select coalesce(e.action,''),coalesce(e.actor::text,'')
			from kitchen_lines l left join lateral (
				select action,actor from kitchen_events where line_id=l.id order by seq desc limit 1
			) e on true where l.id::text=$1 and l.order_day_id=$2`, line, day).Scan(&last, &owner)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		claim := action == "claim" && (last == "" || last == "release")
		own := last == "claim" && owner == actor && (action == "release" || action == "finish")
		if !claim && !own {
			return fmt.Errorf("%w: this item has changed or belongs to another chef", ErrBadTransition)
		}
		if err := logWork(ctx, tx, actor, day, line, action); err != nil {
			return err
		}
		target := status
		if status == "accepted" {
			target = "preparing"
		}
		if action == "finish" {
			var complete bool
			err := tx.QueryRow(ctx, `select not exists (
				select from kitchen_lines l where order_day_id=$1 and not exists (
					select from kitchen_events where line_id=l.id and action='finish'
				))`, day).Scan(&complete)
			if err != nil {
				return err
			}
			if complete {
				target = "ready"
			}
		}
		if status == target {
			return nil
		}
		if _, err := tx.Exec(ctx, "update order_days set status=$2 where id=$1", day, target); err != nil {
			return err
		}
		return logWork(ctx, tx, actor, day, "", target)
	})
}
