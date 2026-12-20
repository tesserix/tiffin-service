package analytics

import (
	"context"
	"errors"
	"fmt"
)

type FinanceDay struct {
	Date       string `json:"date"`
	Delivered  int    `json:"delivered"`
	SalesCents int    `json:"sales_cents"`
}

// Finance is a money view of one date range. Sales count delivered days only; cash to collect covers every live COD day, past or upcoming.
type Finance struct {
	From                 string       `json:"from"`
	To                   string       `json:"to"`
	DeliveredDays        int          `json:"delivered_days"`
	FoodCents            int          `json:"food_cents"`
	DeliveryFeeCents     int          `json:"delivery_fee_cents"`
	SalesCents           int          `json:"sales_cents"`
	CashToCollectCents   int          `json:"cash_to_collect_cents"`
	CancelFeesCents      int          `json:"cancel_fees_cents"`
	FeesOwedCents        int          `json:"fees_owed_cents"`
	PointsIssued         int          `json:"points_issued"`
	PointsRedeemed       int          `json:"points_redeemed"`
	PointsRefunded       int          `json:"points_refunded"`
	PointsAdjusted       int          `json:"points_adjusted"`
	PointsOutstanding    int          `json:"points_outstanding"`
	PointsLiabilityCents int          `json:"points_liability_cents"`
	PerDay               []FinanceDay `json:"per_day"`
}

func (s *Service) Finance(ctx context.Context, from, to string, pointValueCents int) (Finance, error) {
	if from > to {
		return Finance{}, errors.New("from must not be after to")
	}
	f := Finance{From: from, To: to, PerDay: []FinanceDay{}}
	err := s.pool.QueryRow(ctx, `select
		count(*) filter (where status = 'delivered')::int,
		coalesce(sum(items_cents) filter (where status = 'delivered'), 0)::int,
		coalesce(sum(delivery_fee_cents) filter (where status = 'delivered'), 0)::int,
		coalesce(sum(total_cents) filter (where status = 'delivered'), 0)::int,
		coalesce(sum(cancel_fee_cents) filter (where status = 'cancelled'), 0)::int
		from order_days where day between $1::date and $2::date`, from, to).
		Scan(&f.DeliveredDays, &f.FoodCents, &f.DeliveryFeeCents, &f.SalesCents, &f.CancelFeesCents)
	if err != nil {
		return Finance{}, fmt.Errorf("sum sales: %w", err)
	}
	err = s.pool.QueryRow(ctx, `select coalesce(sum(d.total_cents), 0)::int from order_days d join orders o on o.id = d.order_id
		where o.payment_method = 'cod' and d.status in ('placed','accepted','preparing','ready','out_for_delivery')`).Scan(&f.CashToCollectCents)
	if err != nil {
		return Finance{}, fmt.Errorf("sum cash to collect: %w", err)
	}
	if err := s.pool.QueryRow(ctx, `select coalesce(sum(owed_cents), 0)::int from users`).Scan(&f.FeesOwedCents); err != nil {
		return Finance{}, fmt.Errorf("sum owed fees: %w", err)
	}
	err = s.pool.QueryRow(ctx, `select
		coalesce(sum(delta) filter (where reason = 'earn' and created_at::date between $1::date and $2::date), 0)::int,
		coalesce(-sum(delta) filter (where reason = 'redeem' and created_at::date between $1::date and $2::date), 0)::int,
		coalesce(sum(delta) filter (where reason = 'refund' and created_at::date between $1::date and $2::date), 0)::int,
		coalesce(sum(delta) filter (where reason = 'adjust' and created_at::date between $1::date and $2::date), 0)::int,
		coalesce(sum(delta), 0)::int from points_ledger`, from, to).
		Scan(&f.PointsIssued, &f.PointsRedeemed, &f.PointsRefunded, &f.PointsAdjusted, &f.PointsOutstanding)
	if err != nil {
		return Finance{}, fmt.Errorf("sum points: %w", err)
	}
	f.PointsLiabilityCents = f.PointsOutstanding * pointValueCents
	rows, err := s.pool.Query(ctx, `select day::text, count(*)::int, sum(total_cents)::int from order_days
		where status = 'delivered' and day between $1::date and $2::date group by day order by day`, from, to)
	if err != nil {
		return Finance{}, fmt.Errorf("sum sales per day: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var d FinanceDay
		if err := rows.Scan(&d.Date, &d.Delivered, &d.SalesCents); err != nil {
			return Finance{}, fmt.Errorf("scan sales day: %w", err)
		}
		f.PerDay = append(f.PerDay, d)
	}
	return f, rows.Err()
}
