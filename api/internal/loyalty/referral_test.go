package loyalty_test

import (
	"fmt"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/tesserix/tiffin-service/api/internal/customers"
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
					select id,current_date,now(),'delivered',3100,0,3100,'x',1 from placed returning id`, friend.ID).Scan(&day)
				if err != nil {
					t.Fatal(err)
				}
				for range 2 {
					wg.Add(1)
					go func() {
						defer wg.Done()
						if err := f.tx(func(tx pgx.Tx) error { return loyalty.Earn(ctx, tx, f.cfg, day) }); err != nil {
							t.Error(err)
						}
					}()
				}
			}
			wg.Wait()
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
