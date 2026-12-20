// Package seed fills an empty local database with a menu and some order history.
package seed

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tesserix/tiffin-service/api/internal/loyalty"
	"github.com/tesserix/tiffin-service/api/internal/menu"
	"github.com/tesserix/tiffin-service/api/internal/settings"
)

type dish struct {
	name, desc, kind string
	cents            int
}

var dishes = []dish{
	{"Veg Thali", "Dal tadka, seasonal sabzi, jeera rice, 3 rotis, raita, pickle", "thali", 1500},
	{"Paneer Thali", "Paneer butter masala, dal, jeera rice, 3 rotis, salad, sweet", "thali", 1800},
	{"Non-veg Thali", "Home-style chicken curry, dal, rice, 3 rotis, salad", "thali", 1900},
	{"Dal Tadka + Rice", "Yellow dal tempered with garlic and cumin, steamed basmati", "item", 1100},
	{"Rajma Chawal", "Slow-cooked kidney beans, basmati rice, onion salad", "item", 1200},
	{"Chole Bhature", "Spiced chickpeas with two fluffy bhature", "item", 1300},
	{"Paneer Butter Masala", "Cottage cheese in a creamy tomato gravy (serves 1)", "item", 1400},
	{"Chicken Curry", "Bone-in home-style chicken curry (serves 1)", "item", 1500},
	{"Roti x4", "Fresh whole-wheat rotis", "item", 400},
	{"Gulab Jamun x2", "Warm, syrup-soaked, made fresh", "item", 500},
}

func Run(ctx context.Context, pool *pgxpool.Pool, svc *menu.Service, loy *loyalty.Service, st *settings.Store, now time.Time) error {
	if err := seedRewards(ctx, loy); err != nil {
		return err
	}
	var n int
	if err := pool.QueryRow(ctx, `select count(*) from items`).Scan(&n); err != nil {
		return fmt.Errorf("check seed state: %w", err)
	}
	if n > 0 {
		return nil
	}
	if err := st.Put(ctx, settings.Default()); err != nil {
		return err
	}
	ids := make([]string, 0, len(dishes))
	for _, d := range dishes {
		it, err := svc.CreateItem(ctx, menu.ItemInput{Name: d.name, Description: d.desc, Kind: d.kind, PriceCents: d.cents, Active: true})
		if err != nil {
			return fmt.Errorf("seed %s: %w", d.name, err)
		}
		ids = append(ids, it.ID)
	}
	cfg := settings.Default()
	today, err := cfg.Today(now)
	if err != nil {
		return err
	}
	for i := 0; i < settings.OwnerHorizonDays; i++ {
		day, _ := settings.AddDays(today, i)
		pick := []string{ids[0], ids[1], ids[2], ids[3+i%3], ids[6+i%2], ids[8], ids[9]}
		if err := svc.SetDay(ctx, day, pick); err != nil {
			return fmt.Errorf("seed menu %s: %w", day, err)
		}
	}
	return history(ctx, pool, ids, today)
}

var rewards = []loyalty.RewardInput{
	{Name: "Gulab Jamun x2", Description: "Two warm gulab jamun with your meal", PointsCost: 400, Active: true},
	{Name: "Cold drink", Description: "Chilled soft drink or lassi", PointsCost: 300, Active: true},
	{Name: "Extra roti x4", Description: "Four fresh whole-wheat rotis", PointsCost: 350, Active: true},
}

func seedRewards(ctx context.Context, loy *loyalty.Service) error {
	have, err := loy.ListRewards(ctx, false)
	if err != nil {
		return err
	}
	if len(have) > 0 {
		return nil
	}
	for _, r := range rewards {
		if _, err := loy.CreateReward(ctx, r); err != nil {
			return fmt.Errorf("seed reward %s: %w", r.Name, err)
		}
	}
	return nil
}

// history inserts delivered orders and reviews for the past ten days so the owner dashboard has data.
func history(ctx context.Context, pool *pgxpool.Pool, itemIDs []string, today string) error {
	people := []struct{ email, name, postcode string }{
		{"priya@example.com", "Priya Nair", "3121"}, {"tom@example.com", "Tom Walker", "3101"}, {"mei@example.com", "Mei Chen", "3141"},
	}
	for pi, p := range people {
		var uid string
		err := pool.QueryRow(ctx, `insert into users (email, name, phone) values ($1,$2,'0400 000 00'||$3) returning id`, p.email, p.name, fmt.Sprint(pi)).Scan(&uid)
		if err != nil {
			return fmt.Errorf("seed user: %w", err)
		}
		if _, err := pool.Exec(ctx, `insert into addresses (user_id, line1, suburb, postcode, lat, lng, distance_km) values ($1,$2,'Melbourne',$3,-37.82,144.99,3.1)`,
			uid, fmt.Sprintf("%d Sample St", 10+pi), p.postcode); err != nil {
			return fmt.Errorf("seed address: %w", err)
		}
		var orderID string
		if err := pool.QueryRow(ctx, `insert into orders (user_id, payment_method) values ($1,'cod') returning id`, uid).Scan(&orderID); err != nil {
			return fmt.Errorf("seed order: %w", err)
		}
		for back := 1 + pi; back <= 10; back += 2 + pi {
			day, _ := settings.AddDays(today, -back)
			item := itemIDs[(back+pi)%3]
			var dayID string
			err := pool.QueryRow(ctx, `insert into order_days (order_id, day, deliver_at, status, items_cents, delivery_fee_cents, total_cents,
				address_text, distance_km, phone) values ($1,$2::date,($2::date + time '12:00') at time zone 'Australia/Melbourne','delivered',1500,0,1500,'Sample St, Melbourne 3121',3.1,'0400')
				returning id`, orderID, day).Scan(&dayID)
			if err != nil {
				return fmt.Errorf("seed day: %w", err)
			}
			if _, err := pool.Exec(ctx, `insert into order_lines (order_day_id, item_id, name, unit_price_cents, qty)
				select $1, id, name, price_cents, 1 from items where id = $2`, dayID, item); err != nil {
				return fmt.Errorf("seed line: %w", err)
			}
			if err := earn(ctx, pool, dayID); err != nil {
				return err
			}
			if back%3 != 0 {
				if _, err := pool.Exec(ctx, `insert into reviews (user_id, item_id, order_day_id, rating, comment) values ($1,$2,$3,$4,$5)`,
					uid, item, dayID, 4+back%2, "Tasted like home. Arrived hot and on time."); err != nil {
					return fmt.Errorf("seed review: %w", err)
				}
			}
		}
	}
	return nil
}

func earn(ctx context.Context, pool *pgxpool.Pool, dayID string) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error { return loyalty.Earn(ctx, tx, settings.Default(), dayID) })
}
