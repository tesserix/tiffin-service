package kitchen

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
)

// SubmitExpense records a personal request without changing stock or costs.
func (s *Service) SubmitExpense(ctx context.Context, actor string, e Entry) error {
	if (e.Kind != "expense" && e.Kind != "purchase") || e.PayerID != "" || e.Shares != nil {
		return ErrLedger
	}
	if err := s.validateEntry(ctx, &e); err != nil {
		return err
	}
	args := []any{actor, e.ID, e.Day, e.Kind, e.Label, e.Unit, e.Milli, e.Cents, e.Note}
	tag, err := s.pool.Exec(ctx, `insert into expense_requests(actor,request_id,day,kind,label,unit,milli,cents,note)
		values($1,$2,$3,$4,$5,$6,$7,$8,$9) on conflict(actor,request_id) do nothing`, args...)
	if err != nil || tag.RowsAffected() == 1 {
		return err
	}
	var same bool
	err = s.pool.QueryRow(ctx, `select exists(select from expense_requests where actor=$1 and request_id=$2
		and day=$3 and kind=$4 and label=$5 and unit=$6 and milli=$7 and cents=$8 and note=$9)`, args...).Scan(&same)
	if err == nil && !same {
		return ErrLedger
	}
	return err
}

// MyExpenses returns only the caller's recent submissions.
func (s *Service) MyExpenses(ctx context.Context, actor, email string) (json.RawMessage, error) {
	var out json.RawMessage
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `select set_config('md.actor',$1,true),set_config('md.email',$2,true),set_config('md.scope','customer',true)`, actor, email); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `select jsonb_build_object('balance',(select to_jsonb(b) from personal_expense_balance() b),
			'expenses',coalesce(jsonb_agg(r order by created_at desc),'[]'))
			from (select id,day,kind,label,unit,milli,cents,note,status,created_at from expense_requests
			where actor=$1 order by created_at desc limit 50) r`, actor).Scan(&out)
	})
	return out, err
}

// reviewExpense loads the original purchase inside the ledger transaction.
// A stock conflict rolls back the decision along with the entry.
func reviewExpense(ctx context.Context, tx pgx.Tx, actor string, e *Entry) (bool, error) {
	status := "approved"
	if e.Kind == "decline" {
		status = "declined"
	}
	err := tx.QueryRow(ctx, `update expense_requests set status=$2,reviewer=$3
		where id=$1 and status='pending'
		returning actor,day::text,kind,label,unit,milli,cents,note`, e.ID, status, actor).
		Scan(&e.PayerID, &e.Day, &e.Kind, &e.Label, &e.Unit, &e.Milli, &e.Cents, &e.Note)
	if errors.Is(err, pgx.ErrNoRows) {
		var same bool
		err = tx.QueryRow(ctx, `select exists(select from expense_requests where id=$1 and status=$2 and reviewer=$3)`, e.ID, status, actor).Scan(&same)
		if err == nil && !same {
			return false, ErrLedger
		}
		return false, err
	}
	return status == "approved", err
}

// ExpenseInbox supplies payer options and outstanding requests to the owner.
func (s *Service) ExpenseInbox(ctx context.Context, actor, email string) (json.RawMessage, error) {
	var out json.RawMessage
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// The team_members view checks the signed owner even on development pools.
		if _, err := tx.Exec(ctx, `select set_config('md.actor',$1,true),set_config('md.email',$2,true),set_config('md.scope','vendor',true)`, actor, email); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `with payers as (
			select u.id,coalesce(nullif(trim(u.name),''),'Unnamed') as name,
				case when t.chef then 'Chef' when t.owner then 'Owner' when t.driver then 'Driver' else 'Customer' end as role,
				case when count(*) over (partition by lower(trim(u.name))) > 1
					then right(u.id::text,6) else '' end as ref
			from users u left join team_members t on t.email=u.email
		), pending as (
			select r.id,r.day,r.kind,r.label,r.unit,r.milli,r.cents,r.note,r.created_at,p.name payer,p.role,p.ref
			from expense_requests r join payers p on p.id=r.actor where r.status='pending'
			order by r.created_at limit 50
		)
		select jsonb_build_object(
			'payers',coalesce((select jsonb_agg(payers order by role='Customer',role,name,ref) from payers),'[]'),
			'pending',coalesce((select jsonb_agg(pending order by created_at) from pending),'[]'))`).Scan(&out)
	})
	return out, err
}
