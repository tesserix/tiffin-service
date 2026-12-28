// Package analytics answers the owner's questions about orders, customers and reviews.
package analytics

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tesserix/tiffin-service/api/internal/pii"
)

type DayStat struct {
	Date         string `json:"date"`
	Orders       int    `json:"orders"`
	RevenueCents int    `json:"revenue_cents"`
}

type ItemStat struct {
	Name      string  `json:"name"`
	Orders    int     `json:"orders"`
	Customers int     `json:"customers"`
	Reorders  int     `json:"reorders"`
	Qty       int     `json:"qty"`
	Reviews   int     `json:"reviews"`
	AvgRating float64 `json:"avg_rating"`
}

type Overview struct {
	From               string     `json:"from"`
	To                 string     `json:"to"`
	Orders             int        `json:"orders"`
	RevenueCents       int        `json:"revenue_cents"`
	Customers          int        `json:"customers"`
	NewCustomers       int        `json:"new_customers"`
	ReturningCustomers int        `json:"returning_customers"`
	CancelledDays      int        `json:"cancelled_days"`
	CancelFeeCents     int        `json:"cancel_fee_cents"`
	CancellationRate   float64    `json:"cancellation_rate"`
	AvgRating          float64    `json:"avg_rating"`
	PerDay             []DayStat  `json:"per_day"`
	TopItems           []ItemStat `json:"top_items"`
}

type CustomerRow struct {
	ID          string     `json:"id"`
	EmailMasked string     `json:"email_masked"`
	Name        string     `json:"name"`
	PhoneMasked string     `json:"phone_masked"`
	Orders      int        `json:"orders"`
	Cancelled   int        `json:"cancelled"`
	SpentCents  int        `json:"spent_cents"`
	OwedCents   int        `json:"owed_cents"`
	LastOrder   *time.Time `json:"last_order"`
	JoinedAt    time.Time  `json:"joined_at"`
}

type ReviewRow struct {
	ChefRating   int       `json:"chef_rating"`
	CustomerName string    `json:"customer_name"`
	ItemName     string    `json:"item_name"`
	Rating       int       `json:"rating"`
	Comment      string    `json:"comment"`
	CreatedAt    time.Time `json:"created_at"`
}

type Service struct{ pool *pgxpool.Pool }

func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// Overview covers delivery days in [from, to]; "orders" counts non-cancelled delivery days.
func (s *Service) Overview(ctx context.Context, from, to string) (Overview, error) {
	ov := Overview{From: from, To: to, PerDay: []DayStat{}, TopItems: []ItemStat{}}
	err := s.pool.QueryRow(ctx, `
		select count(*) filter (where d.status <> 'cancelled'),
		       coalesce(sum(d.total_cents) filter (where d.status <> 'cancelled'), 0),
		       count(distinct o.user_id) filter (where d.status <> 'cancelled'),
		       count(*) filter (where d.status = 'cancelled'),
		       coalesce(sum(d.cancel_fee_cents), 0)
		from order_days d join orders o on o.id = d.order_id where d.day between $1::date and $2::date`, from, to).
		Scan(&ov.Orders, &ov.RevenueCents, &ov.Customers, &ov.CancelledDays, &ov.CancelFeeCents)
	if err != nil {
		return Overview{}, fmt.Errorf("overview totals: %w", err)
	}
	if all := ov.Orders + ov.CancelledDays; all > 0 {
		ov.CancellationRate = float64(ov.CancelledDays) / float64(all)
	}
	err = s.pool.QueryRow(ctx, `
		with first_day as (select o.user_id, min(d.day) as first from order_days d join orders o on o.id = d.order_id
			where d.status <> 'cancelled' group by o.user_id)
		select count(*) filter (where first between $1::date and $2::date),
		       count(*) filter (where first < $1::date and exists (
		         select 1 from order_days d2 join orders o2 on o2.id = d2.order_id
		         where o2.user_id = first_day.user_id and d2.status <> 'cancelled' and d2.day between $1::date and $2::date))
		from first_day`, from, to).Scan(&ov.NewCustomers, &ov.ReturningCustomers)
	if err != nil {
		return Overview{}, fmt.Errorf("overview customers: %w", err)
	}
	if err := s.pool.QueryRow(ctx, `select coalesce(avg(rating), 0)::float8 from reviews`).Scan(&ov.AvgRating); err != nil {
		return Overview{}, fmt.Errorf("overview rating: %w", err)
	}
	rows, err := s.pool.Query(ctx, `select day::text, count(*)::int, coalesce(sum(total_cents), 0)::int from order_days
		where status <> 'cancelled' and day between $1::date and $2::date group by day order by day`, from, to)
	if err != nil {
		return Overview{}, fmt.Errorf("overview per day: %w", err)
	}
	if ov.PerDay, err = pgx.CollectRows(rows, pgx.RowToStructByPos[DayStat]); err != nil {
		return Overview{}, fmt.Errorf("read per day: %w", err)
	}
	rows, err = s.pool.Query(ctx, `
		select l.name, count(distinct d.id)::int, count(distinct o.user_id)::int,
		       (count(distinct d.id) - count(distinct o.user_id))::int, sum(l.qty)::int,
		       coalesce((select count(*) from reviews r where r.item_id = l.item_id), 0)::int,
		       coalesce((select avg(r.rating) from reviews r where r.item_id = l.item_id), 0)::float8
		from order_lines l join order_days d on d.id = l.order_day_id join orders o on o.id = d.order_id
		where d.status <> 'cancelled' and d.day between $1::date and $2::date
		group by l.item_id, l.name order by 5 desc, l.name limit 20`, from, to)
	if err != nil {
		return Overview{}, fmt.Errorf("overview items: %w", err)
	}
	if ov.TopItems, err = pgx.CollectRows(rows, pgx.RowToStructByPos[ItemStat]); err != nil {
		return Overview{}, fmt.Errorf("read items: %w", err)
	}
	return ov, nil
}

func (s *Service) Customers(ctx context.Context) ([]CustomerRow, error) {
	rows, err := s.pool.Query(ctx, `
		select u.id, u.email, u.name, u.phone,
		  count(d.id) filter (where d.status <> 'cancelled')::int,
		  count(d.id) filter (where d.status = 'cancelled')::int,
		  coalesce(sum(d.total_cents) filter (where d.status <> 'cancelled'), 0)::int,
		  u.owed_cents, max(o.created_at), u.created_at
		from users u left join orders o on o.user_id = u.id left join order_days d on d.order_id = o.id
		group by u.id order by max(o.created_at) desc nulls last, u.created_at desc`)
	if err != nil {
		return nil, fmt.Errorf("list customers: %w", err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[CustomerRow])
	for i := range out {
		out[i].EmailMasked, out[i].Name, out[i].PhoneMasked = pii.MaskEmail(out[i].EmailMasked), pii.ShortName(out[i].Name), pii.MaskPhone(out[i].PhoneMasked)
	}
	return out, err
}

func (s *Service) Reviews(ctx context.Context) ([]ReviewRow, error) {
	rows, err := s.pool.Query(ctx, `select coalesce(r.chef_rating,0), 'Guest ••• '||upper(left(r.guest_code::text,8)), i.name, r.rating, r.comment, r.created_at
		from reviews r join items i on i.id = r.item_id order by r.created_at desc limit 200`)
	if err != nil {
		return nil, fmt.Errorf("list reviews: %w", err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[ReviewRow])
	return out, err
}

// Community contains only totals suitable for the public menu.
type Community struct {
	Customers int64  `json:"customers"`
	Orders    *int64 `json:"orders,omitempty"`
}

func (s *Service) Community(ctx context.Context, hideOrders bool) (Community, error) {
	var totals Community
	err := s.pool.QueryRow(ctx, "select customers, orders from public_community").Scan(&totals.Customers, &totals.Orders)
	if hideOrders {
		totals.Orders = nil
	}
	return totals, err
}
