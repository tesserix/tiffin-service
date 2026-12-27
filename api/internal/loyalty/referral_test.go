package loyalty_test

import (
	"fmt"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/tesserix/tiffin-service/api/internal/analytics"
	"github.com/tesserix/tiffin-service/api/internal/customers"
	"github.com/tesserix/tiffin-service/api/internal/kitchen"
	"github.com/tesserix/tiffin-service/api/internal/loyalty"
	"github.com/tesserix/tiffin-service/api/internal/settings"
)

func TestReferralConcurrentOrdersAndRetries(t *testing.T) {
	for _, tc := range []struct{ earned, bonus int }{{500, 250}, {1500, 300}} {
		t.Run(fmt.Sprint(tc.earned), func(t *testing.T) {
			f := setup(t)
			ctx := t.Context()
			code, err := f.svc.EnsureID(ctx, f.userID)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := f.pool.Exec(ctx, "insert into points_ledger(user_id,reason,delta) values($1,'earn',$2)", f.userID, tc.earned); err != nil {
				t.Fatal(err)
			}
			c := customers.NewService(f.pool, settings.NewStore(f.pool), customers.DevGeocoder{})
			friend, err := c.SignIn(ctx, "friend@example.test", "Friend", code)
			if err != nil {
				t.Fatal(err)
			}
			var wg sync.WaitGroup
			for range 2 {
				var day string
				err := f.pool.QueryRow(ctx, `with placed as (insert into orders(user_id,payment_method) values($1,'cod') returning id)
					insert into order_days(order_id,day,deliver_at,status,items_cents,delivery_fee_cents,total_cents,address_text,distance_km)
					select id,current_date,now(),'out_for_delivery',3100,0,3100,'x',1 from placed returning id`, friend.ID).Scan(&day)
				if err != nil {
					t.Fatal(err)
				}
				for range 2 {
					wg.Add(1)
					go func() {
						defer wg.Done()
						if err := f.tx(func(tx pgx.Tx) error {
							if _, err := tx.Exec(ctx, "update order_days set status='delivered' where id=$1", day); err != nil {
								return err
							}
							return loyalty.Earn(ctx, tx, f.cfg, day)
						}); err != nil {
							t.Error(err)
						}
					}()
				}
			}
			wg.Wait()
			report, err := analytics.NewService(f.pool).Finance(ctx, "2020-01-01", "2099-12-31", 1)
			if err != nil || report.PointsIssued != tc.earned+310+tc.bonus+100 {
				t.Errorf("finance must include both referral credits: %+v, %v", report, err)
			}
			for id, want := range map[string]int{friend.ID: 410, f.userID: tc.earned + tc.bonus} {
				if got, _, err := loyalty.Balance(ctx, f.pool, id); err != nil || got != want {
					t.Fatalf("balance = %d, want %d: %v", got, want, err)
				}
			}
			var pairs int
			if err := f.pool.QueryRow(ctx, `select count(*) from referrals r
				join points_ledger a on a.referral_id=r.id and a.user_id=r.inviter_id
				join points_ledger b on b.referral_id=r.id and b.user_id=r.friend_id
				where r.qualified_day_id is not null and r.qualified_at is not null`).Scan(&pairs); err != nil || pairs != 1 {
				t.Fatalf("expected one traceable pair of credits, got %d: %v", pairs, err)
			}
		})
	}
}

func TestReferralWithZeroBaseRateAndSplitDelivery(t *testing.T) {
	f := setup(t)
	ctx := t.Context()
	store := settings.NewStore(f.pool)
	f.cfg.Loyalty.PointsPerDollar = 0
	if err := store.Put(ctx, f.cfg); err != nil {
		t.Fatal(err)
	}
	code, err := f.svc.EnsureID(ctx, f.userID)
	if err != nil {
		t.Fatal(err)
	}
	friend, err := customers.NewService(f.pool, store, customers.DevGeocoder{}).SignIn(ctx, "split@example.test", "", code)
	if err != nil {
		t.Fatal(err)
	}
	var order string
	if err := f.pool.QueryRow(ctx, "insert into orders(user_id,payment_method) values($1,'cod') returning id", friend.ID).Scan(&order); err != nil {
		t.Fatal(err)
	}
	kit := kitchen.NewService(f.pool, store)
	var days [3]string
	for i := range days {
		if err := f.pool.QueryRow(ctx, `insert into order_days(order_id,day,deliver_at,status,items_cents,delivery_fee_cents,total_cents,address_text,distance_km)
			values($1,current_date+$2::int,now(),'out_for_delivery',1500,500,2000,'x',1) returning id`, order, i).Scan(&days[i]); err != nil {
			t.Fatal(err)
		}
	}
	for i, want := range []int{0, 0, 200} {
		if err := kit.Advance(ctx, days[i], "delivered"); err != nil {
			t.Fatal(err)
		}
		if got, _, err := loyalty.Balance(ctx, f.pool, f.userID); err != nil || got != want {
			t.Fatalf("delivery %d: got %d, want %d: %v", i, got, want, err)
		}
	}
}
