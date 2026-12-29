package kitchen

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

var ErrSplit = errors.New("check the people and shares match the expense total, or refresh if the expense changed")
var ErrSettlement = errors.New("repayment exceeds the remaining balance or has already changed, refresh and check the amount")

// saveSplit runs under the ledger lock and retains every version for audit.
func saveSplit(ctx context.Context, tx pgx.Tx, actor string, e Entry) error {
	if !entryID.MatchString(e.PayerID) || len(e.Shares) == 0 || e.Revision < 0 {
		return ErrSplit
	}
	var total int64
	for id, cents := range e.Shares {
		if !entryID.MatchString(id) || cents <= 0 || cents > 100000000 {
			return ErrSplit
		}
		total += cents
	}
	var amount int64
	var revision int
	var payer string
	err := tx.QueryRow(ctx, `select cents,revision,coalesce(payer_id::text,'') from expense_allocations
		where id=$1 and not exists(select from inventory_voids where entry_id=$1)`, e.ID).Scan(&amount, &revision, &payer)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrSplit
	}
	if err != nil {
		return err
	}
	if total != amount || (payer != "" && payer != e.PayerID) {
		return ErrSplit
	}
	if revision != e.Revision {
		if revision != e.Revision+1 {
			return ErrSplit
		}
		var same bool
		err := tx.QueryRow(ctx, `select exists(select from expense_splits where entry_id=$1 and revision=$2
			and actor=$3 and payer_id=$4 and shares=$5::jsonb)`, e.ID, revision, actor, e.PayerID, e.Shares).Scan(&same)
		if err == nil && !same {
			return ErrSplit
		}
		return err
	}
	tag, err := tx.Exec(ctx, `insert into expense_splits(entry_id,revision,actor,payer_id,shares)
		select $1,$2,$3,$4,$5::jsonb where exists(select from users where id=$4)
		and not exists(select from jsonb_object_keys($5::jsonb) as p(id)
			where not exists(select from users u where u.id=p.id::uuid))`,
		e.ID, revision+1, actor, e.PayerID, e.Shares)
	if err == nil && tag.RowsAffected() != 1 {
		return ErrSplit
	}
	return err
}

// settle records a payment already made. The ledger lock prevents simultaneous
// payments from spending the same outstanding balance.
func settle(ctx context.Context, tx pgx.Tx, actor string, e Entry) error {
	if !entryID.MatchString(e.From) || !entryID.MatchString(e.To) || e.From == e.To || e.Cents <= 0 {
		return ErrSettlement
	}
	args := []any{e.ID, actor, e.From, e.To, e.Cents}
	tag, err := tx.Exec(ctx, `insert into expense_settlements(id,actor,sender,recipient,cents)
		select $1,$2,$3,$4,$5::bigint from expense_balances debtor,expense_balances creditor
		where debtor.id=$3 and creditor.id=$4 and debtor.balance <= -($5::bigint) and creditor.balance >= $5
		on conflict(id) do nothing`, args...)
	if err != nil || tag.RowsAffected() == 1 {
		return err
	}
	var same bool
	err = tx.QueryRow(ctx, `select exists(select from expense_settlements where id=$1 and actor=$2
		and sender=$3 and recipient=$4 and cents=$5)`, args...).Scan(&same)
	if err == nil && !same {
		return ErrSettlement
	}
	return err
}
