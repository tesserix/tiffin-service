package kitchen

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

var ErrLedger = errors.New("check the date, amount and quantity; stock cannot go below zero or mix units")
var entryID = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")

type Entry struct {
	ID    string `json:"id"`
	Day   string `json:"day"`
	Label string `json:"label"`
	Kind  string `json:"kind"`
	Unit  string `json:"unit"`
	Milli int64  `json:"milli"`
	Cents int64  `json:"cents"`
	Note  string `json:"note"`
}

func (s *Service) Record(ctx context.Context, actor string, e Entry) error {
	e.Label, e.Note = strings.TrimSpace(e.Label), strings.TrimSpace(e.Note)
	if !entryID.MatchString(e.ID) || len([]rune(e.Note)) > 400 {
		return ErrLedger
	}
	if e.Kind != "void" {
		cfg, err := s.settings.Get(ctx)
		if err != nil {
			return err
		}
		today, err := cfg.Today(time.Now())
		if err != nil {
			return err
		}
		if _, err := time.Parse(time.DateOnly, e.Day); err != nil || e.Day > today || e.Label == "" || len([]rune(e.Label)) > 100 {
			return ErrLedger
		}
		if e.Cents < 0 || e.Cents > 100000000 || e.Milli < 0 || e.Milli > 1000000000 {
			return ErrLedger
		}
		switch e.Kind {
		case "expense":
			if e.Unit != "" || e.Milli != 0 || e.Cents == 0 {
				return ErrLedger
			}
		case "purchase", "use", "waste":
			if (e.Unit != "kg" && e.Unit != "L" && e.Unit != "each") || e.Milli == 0 || (e.Unit == "each" && e.Milli%1000 != 0) || (e.Kind == "purchase") != (e.Cents > 0) {
				return ErrLedger
			}
		default:
			return ErrLedger
		}
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Serialize writes to this single kitchen's ledger, including backdated corrections.
		if _, err := tx.Exec(ctx, "select pg_advisory_xact_lock(124908,12)"); err != nil {
			return err
		}
		if e.Kind == "void" {
			if e.Note == "" {
				return ErrLedger
			}
			err := tx.QueryRow(ctx, `insert into inventory_voids(entry_id,actor,reason)
				select id,$2,$3 from inventory_live where id=$1
				returning (select label from inventory_entries where id=$1)`, e.ID, actor, e.Note).Scan(&e.Label)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrLedger
			}
			if err != nil {
				return err
			}
		} else {
			args := []any{e.ID, actor, e.Day, e.Kind, e.Label, e.Unit, e.Milli, e.Cents, e.Note}
			tag, err := tx.Exec(ctx, `insert into inventory_entries(id,actor,day,kind,label,unit,milli,cents,note)
				values($1,$2,$3,$4,$5,$6,$7,$8,$9) on conflict(id) do nothing`, args...)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				var same bool
				err := tx.QueryRow(ctx, `select exists(select from inventory_live where id=$1 and actor=$2 and day=$3 and kind=$4 and label=$5 and unit=$6 and milli=$7 and cents=$8 and note=$9)`, args...).Scan(&same)
				if err != nil {
					return err
				}
				if !same {
					return ErrLedger
				}
				return nil
			}
		}
		var valid bool
		err := tx.QueryRow(ctx, `select count(distinct unit)<=1 and coalesce(min(balance),0)>=0 from (
			select unit,sum(delta) over(partition by unit order by day) balance
			from inventory_live where lower(label)=lower($1) and unit<>'') b`, e.Label).Scan(&valid)
		if err != nil {
			return err
		}
		if !valid {
			return ErrLedger
		}
		return nil
	})
}

func (s *Service) Statement(ctx context.Context, period string) (json.RawMessage, error) {
	layout := map[int]string{4: "2006", 7: "2006-01", 10: time.DateOnly}[len(period)]
	start, err := time.Parse(layout, period)
	if err != nil || layout == "" || start.Year() < 2000 || start.Year() > 9998 {
		return nil, ErrLedger
	}
	end := start.AddDate(0, 0, 1)
	switch len(period) {
	case 4:
		end = start.AddDate(1, 0, 0)
	case 7:
		end = start.AddDate(0, 1, 0)
	}
	var out json.RawMessage
	err = s.pool.QueryRow(ctx, `with sales as (
		select coalesce(sum(total_cents),0) amount, count(*) deliveries,coalesce(sum(delivery_fee_cents),0) fees
		from order_days where status='delivered' and day >= $1 and day < $2
	), costs as (
		select coalesce(sum(cents),0) amount,coalesce(sum(cents) filter(where kind='purchase'),0) purchases
		from inventory_live where day >= $1 and day < $2
	), stock as (
		select min(label) label, unit, sum(delta) milli from inventory_live
		where day < $2 and unit<>'' group by lower(label),unit
	), entries as (
		select e.id,e.day,e.kind,e.label,e.unit,e.milli,e.cents,e.note,e.created_at,u.name author,
			v.reason,v.created_at voided_at,a.name voided_by
		from inventory_entries e join users u on u.id=e.actor
		left join inventory_voids v on v.entry_id=e.id left join users a on a.id=v.actor
		where e.day >= $1 and e.day < $2
	)
	select jsonb_build_object('sales',s.amount,'fees',s.fees,'deliveries',s.deliveries,'costs',c.amount,'purchases',c.purchases,
		'profit',s.amount-c.amount,'stock',coalesce((select jsonb_agg(stock order by label) from stock),'[]'),
		'entries',coalesce((select jsonb_agg(entries order by day desc,created_at desc) from entries),'[]'))
	from sales s cross join costs c`, start.Format(time.DateOnly), end.Format(time.DateOnly)).Scan(&out)
	return out, err
}
