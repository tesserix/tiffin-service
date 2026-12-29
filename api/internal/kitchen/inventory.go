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
	PayerID  string           `json:"payer_id"`
	ID       string           `json:"id"`
	Day      string           `json:"day"`
	Label    string           `json:"label"`
	Kind     string           `json:"kind"`
	Unit     string           `json:"unit"`
	Milli    int64            `json:"milli"`
	Cents    int64            `json:"cents"`
	Note     string           `json:"note"`
	Shares   map[string]int64 `json:"shares"`
	Revision int              `json:"revision"`
	From     string           `json:"from"`
	To       string           `json:"to"`
}

func (s *Service) validateEntry(ctx context.Context, e *Entry) error {
	e.Label, e.Note = strings.TrimSpace(e.Label), strings.TrimSpace(e.Note)
	if !entryID.MatchString(e.ID) || len([]rune(e.Note)) > 400 {
		return ErrLedger
	}
	if e.Kind == "split" || e.Kind == "settle" {
		return nil
	}
	if e.Revision != 0 || (e.Shares != nil && e.Kind != "expense" && e.Kind != "purchase") {
		return ErrSplit
	}
	if e.Kind == "void" || e.Kind == "approve" || e.Kind == "decline" {
		if e.PayerID != "" {
			return ErrLedger
		}
		return nil
	}
	if e.Day < "2000-01-01" || (e.PayerID != "" && (!entryID.MatchString(e.PayerID) || e.Cents == 0)) {
		return ErrLedger
	}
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
	return nil
}

func (s *Service) Record(ctx context.Context, actor string, e Entry) error {
	if err := s.validateEntry(ctx, &e); err != nil {
		return err
	}
	if e.Cents > 0 && e.PayerID == "" && (e.Kind == "purchase" || e.Kind == "expense") {
		e.PayerID = actor
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Serialize writes to this single kitchen's ledger, including backdated corrections.
		if _, err := tx.Exec(ctx, "select pg_advisory_xact_lock(124908,12)"); err != nil {
			return err
		}
		switch e.Kind {
		case "settle":
			return settle(ctx, tx, actor, e)
		case "split":
			return saveSplit(ctx, tx, actor, e)
		}
		if e.Kind == "approve" || e.Kind == "decline" {
			post, err := reviewExpense(ctx, tx, actor, &e)
			if err != nil || !post {
				return err
			}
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
			args := []any{e.ID, actor, e.Day, e.Kind, e.Label, e.Unit, e.Milli, e.Cents, e.Note, e.PayerID}
			tag, err := tx.Exec(ctx, `insert into inventory_entries(id,actor,day,kind,label,unit,milli,cents,note,payer_id)
				select $1,$2,$3,$4,$5,$6,$7,$8,$9,nullif($10,'')::uuid
				where $10='' or exists(select from users where id=nullif($10,'')::uuid)
				on conflict(id) do nothing`, args...)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				var same bool
				err := tx.QueryRow(ctx, `select exists(select from inventory_entries where id=$1 and actor=$2 and day=$3 and kind=$4 and label=$5 and unit=$6 and milli=$7 and cents=$8 and note=$9
					and payer_id is not distinct from nullif($10,'')::uuid and not exists(select from inventory_voids where entry_id=$1))`, args...).Scan(&same)
				if err != nil {
					return err
				}
				if !same {
					return ErrLedger
				}
				var matched bool
				err = tx.QueryRow(ctx, `select (select shares from expense_splits where entry_id=$1 and revision=1)
					is not distinct from nullif($2::jsonb,'null'::jsonb)`, e.ID, e.Shares).Scan(&matched)
				if err != nil {
					return err
				}
				if !matched {
					return ErrSplit
				}
				return nil
			}
			if e.Shares != nil {
				if err := saveSplit(ctx, tx, actor, e); err != nil {
					return err
				}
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
		select e.id,e.day,e.kind,e.label,e.unit,e.milli,e.cents,e.note,e.created_at,u.name author,x.payer_id,p.name payer,x.shares,x.revision,
			v.reason,v.created_at voided_at,a.name voided_by
		from inventory_entries e join users u on u.id=e.actor left join expense_allocations x on x.id=e.id left join users p on p.id=x.payer_id
		left join inventory_voids v on v.entry_id=e.id left join users a on a.id=v.actor
		where e.day >= $1 and e.day < $2
	)
	select jsonb_build_object('sales',s.amount,'fees',s.fees,'deliveries',s.deliveries,'costs',c.amount,'purchases',c.purchases,
		'profit',s.amount-c.amount,'stock',coalesce((select jsonb_agg(stock order by label) from stock),'[]'),
		'balances',coalesce((select jsonb_agg(b order by paid desc,id) from expense_balances b),'[]'),
		'settlements',coalesce((select jsonb_agg(t order by created_at desc) from
			(select id,sender,recipient,cents,created_at from expense_settlements order by created_at desc limit 50) t),'[]'),
		'entries',coalesce((select jsonb_agg(entries order by day desc,created_at desc) from entries),'[]'))
	from sales s cross join costs c`, start.Format(time.DateOnly), end.Format(time.DateOnly)).Scan(&out)
	return out, err
}
