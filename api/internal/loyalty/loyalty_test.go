package loyalty_test

import (
	"context"
	"errors"
	"regexp"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tesserix/tiffin-service/api/internal/loyalty"
	"github.com/tesserix/tiffin-service/api/internal/settings"
	"github.com/tesserix/tiffin-service/api/internal/testdb"
)

func TestPointsForSpendFloorsAndAppliesTierMultiplier(t *testing.T) {
	t.Parallel()
	l := settings.Default().Loyalty // 5 points per dollar; 100 / 125 / 150 percent
	cases := []struct {
		name     string
		lifetime int
		cents    int
		want     int
		tier     string
	}{
		{"zero spend", 0, 0, 0, "Bronze"},
		{"99 cents floors", 0, 99, 4, "Bronze"},
		{"fifteen dollars bronze", 0, 1500, 75, "Bronze"},
		{"just under silver stays bronze", 499, 1500, 75, "Bronze"},
		{"silver boundary inclusive", 500, 1500, 93, "Silver"},
		{"gold boundary inclusive", 1500, 1500, 112, "Gold"},
		{"large order gold", 5000, 10000, 750, "Gold"},
	}
	for _, tc := range cases {
		got, tier := loyalty.PointsForSpend(l, tc.lifetime, tc.cents)
		if got != tc.want || tier != tc.tier {
			t.Errorf("%s: got %d (%s), want %d (%s)", tc.name, got, tier, tc.want, tc.tier)
		}
	}
}

func TestTierProgress(t *testing.T) {
	t.Parallel()
	l := settings.Default().Loyalty
	cur, next := loyalty.TierFor(l, 320)
	if cur.Name != "Bronze" || next == nil || next.Name != "Silver" || next.MinLifetime-320 != 180 {
		t.Fatalf("tier = %+v next = %+v", cur, next)
	}
	if _, next := loyalty.TierFor(l, 99999); next != nil {
		t.Fatalf("top tier must have no next, got %+v", next)
	}
}

func TestIDFormatAndValidation(t *testing.T) {
	t.Parallel()
	re := regexp.MustCompile(`^MD-[0-9A-HJKMNP-TV-Z]{4}-[0-9A-HJKMNP-TV-Z]{4}$`)
	seen := map[string]bool{}
	for i := 0; i < 500; i++ {
		id := loyalty.NewID()
		if !re.MatchString(id) || !loyalty.ValidID(id) {
			t.Fatalf("bad id %q", id)
		}
		seen[id] = true
	}
	if len(seen) < 495 {
		t.Fatalf("ids are not random enough: %d unique of 500", len(seen))
	}
	for _, bad := range []string{"", "MD-0000-000", "md-ABCD-EFGH", "MD-ABCD-EFGI", "XX-ABCD-EFGH", "MD-ABCD-EFGH-1", "MD-ABCD EFGH"} {
		if loyalty.ValidID(bad) {
			t.Errorf("%q should be invalid", bad)
		}
	}
}

type fx struct {
	pool   *pgxpool.Pool
	svc    *loyalty.Service
	userID string
	dayID  string
	cfg    settings.Config
}

func setup(t *testing.T) *fx {
	t.Helper()
	pool := testdb.New(t)
	ctx := context.Background()
	f := &fx{pool: pool, svc: loyalty.NewService(pool, settings.NewStore(pool)), cfg: settings.Default()}
	if err := pool.QueryRow(ctx, `insert into users (email, name, phone) values ('a@x.com','A','0400555123') returning id`).Scan(&f.userID); err != nil {
		t.Fatal(err)
	}
	var orderID string
	_ = pool.QueryRow(ctx, `insert into orders (user_id, payment_method) values ($1,'cod') returning id`, f.userID).Scan(&orderID)
	if err := pool.QueryRow(ctx, `insert into order_days (order_id, day, deliver_at, items_cents, delivery_fee_cents, total_cents, address_text, distance_km)
		values ($1,'2026-12-22', now(), 2000, 350, 2350, 'x', 1) returning id`, orderID).Scan(&f.dayID); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *fx) reward(t *testing.T, name string, cost int, active bool) string {
	t.Helper()
	r, err := f.svc.CreateReward(context.Background(), loyalty.RewardInput{Name: name, PointsCost: cost, Active: active})
	if err != nil {
		t.Fatal(err)
	}
	return r.ID
}

func (f *fx) tx(fn func(tx pgx.Tx) error) error {
	return pgx.BeginFunc(context.Background(), f.pool, fn)
}

func TestEarnUsesFoodSpendNotDeliveryAndHappensOnce(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	for i := 0; i < 3; i++ {
		if err := f.tx(func(tx pgx.Tx) error { return loyalty.Earn(ctx, tx, f.cfg, f.dayID) }); err != nil {
			t.Fatal(err)
		}
	}
	sum, err := f.svc.Summary(ctx, f.userID)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Balance != 100 || sum.Lifetime != 100 {
		t.Fatalf("summary = %+v, want 100 points from $20 of food, earned exactly once", sum)
	}
}

func TestEarnDoesNothingWhenLoyaltyIsDisabled(t *testing.T) {
	f := setup(t)
	f.cfg.Loyalty.Enabled = false
	if err := f.tx(func(tx pgx.Tx) error { return loyalty.Earn(context.Background(), tx, f.cfg, f.dayID) }); err != nil {
		t.Fatal(err)
	}
	if sum, _ := f.svc.Summary(context.Background(), f.userID); sum.Balance != 0 {
		t.Fatalf("balance = %d, want 0", sum.Balance)
	}
}

func (f *fx) give(t *testing.T, points int) {
	t.Helper()
	if _, err := f.pool.Exec(context.Background(), `insert into points_ledger (user_id, delta, reason) values ($1,$2,'earn')`, f.userID, points); err != nil {
		t.Fatal(err)
	}
}

func TestRedeemDeductsPointsAndRecordsWhatWasBought(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	gj := f.reward(t, "Gulab Jamun x2", 400, true)
	f.give(t, 1000)
	var got []loyalty.Redeemed
	err := f.tx(func(tx pgx.Tx) error {
		var err error
		got, err = loyalty.Redeem(ctx, tx, f.userID, f.dayID, []loyalty.RewardReq{{RewardID: gj, Qty: 2}})
		return err
	})
	if err != nil || len(got) != 1 || got[0].Name != "Gulab Jamun x2" || got[0].Qty != 2 {
		t.Fatalf("redeemed = %+v, %v", got, err)
	}
	if sum, _ := f.svc.Summary(ctx, f.userID); sum.Balance != 200 {
		t.Fatalf("balance = %d, want 1000 - 800 = 200", sum.Balance)
	}
}

func TestRedeemRejectsOverspendInactiveRewardsAndBadQuantities(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	cheap := f.reward(t, "Roti", 100, true)
	hidden := f.reward(t, "Hidden", 50, false)
	f.give(t, 250)
	try := func(reqs []loyalty.RewardReq) error {
		return f.tx(func(tx pgx.Tx) error { _, err := loyalty.Redeem(ctx, tx, f.userID, f.dayID, reqs); return err })
	}
	if err := try([]loyalty.RewardReq{{RewardID: cheap, Qty: 3}}); !errors.Is(err, loyalty.ErrInsufficient) {
		t.Fatalf("overspend: err = %v, want ErrInsufficient", err)
	}
	if err := try([]loyalty.RewardReq{{RewardID: hidden, Qty: 1}}); !errors.Is(err, loyalty.ErrUnknownReward) {
		t.Fatalf("inactive: err = %v, want ErrUnknownReward", err)
	}
	for name, reqs := range map[string][]loyalty.RewardReq{
		"zero":      {{RewardID: cheap, Qty: 0}},
		"negative":  {{RewardID: cheap, Qty: -1}},
		"too many":  {{RewardID: cheap, Qty: 11}},
		"duplicate": {{RewardID: cheap, Qty: 1}, {RewardID: cheap, Qty: 1}},
		"bad id":    {{RewardID: "nope", Qty: 1}},
	} {
		if err := try(reqs); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	if sum, _ := f.svc.Summary(ctx, f.userID); sum.Balance != 250 {
		t.Fatalf("failed redemptions changed the balance to %d", sum.Balance)
	}
}

func TestRefundReturnsPointsExactlyOnce(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	r := f.reward(t, "Lassi", 300, true)
	f.give(t, 500)
	_ = f.tx(func(tx pgx.Tx) error {
		_, err := loyalty.Redeem(ctx, tx, f.userID, f.dayID, []loyalty.RewardReq{{RewardID: r, Qty: 1}})
		return err
	})
	for i := 0; i < 3; i++ {
		if err := f.tx(func(tx pgx.Tx) error { return loyalty.Refund(ctx, tx, f.userID, f.dayID) }); err != nil {
			t.Fatal(err)
		}
	}
	if sum, _ := f.svc.Summary(ctx, f.userID); sum.Balance != 500 {
		t.Fatalf("balance = %d, want the 300 points returned once (500)", sum.Balance)
	}
}

func TestRefundWithoutRedemptionIsANoOp(t *testing.T) {
	f := setup(t)
	if err := f.tx(func(tx pgx.Tx) error { return loyalty.Refund(context.Background(), tx, f.userID, f.dayID) }); err != nil {
		t.Fatal(err)
	}
	if sum, _ := f.svc.Summary(context.Background(), f.userID); sum.Balance != 0 {
		t.Fatalf("balance = %d", sum.Balance)
	}
}

func TestConcurrentRedemptionsCannotSpendTheSamePointsTwice(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	r := f.reward(t, "Cold drink", 300, true)
	f.give(t, 500)
	var orderID string
	_ = f.pool.QueryRow(ctx, `select order_id from order_days where id = $1`, f.dayID).Scan(&orderID)
	var day2 string
	_ = f.pool.QueryRow(ctx, `insert into order_days (order_id, day, deliver_at, items_cents, delivery_fee_cents, total_cents, address_text, distance_km)
		values ($1,'2026-12-23', now(), 1000, 0, 1000, 'x', 1) returning id`, orderID).Scan(&day2)

	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i, day := range []string{f.dayID, day2} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = f.tx(func(tx pgx.Tx) error {
				_, err := loyalty.Redeem(ctx, tx, f.userID, day, []loyalty.RewardReq{{RewardID: r, Qty: 1}})
				return err
			})
		}()
	}
	wg.Wait()
	ok := 0
	for _, e := range errs {
		if e == nil {
			ok++
		} else if !errors.Is(e, loyalty.ErrInsufficient) {
			t.Fatalf("unexpected error %v", e)
		}
	}
	if ok != 1 {
		t.Fatalf("%d redemptions succeeded, want exactly 1 (balance only covers one)", ok)
	}
	if sum, _ := f.svc.Summary(ctx, f.userID); sum.Balance != 200 {
		t.Fatalf("balance = %d, want 200", sum.Balance)
	}
}

func TestAdjustIsAuditedAndCannotTakeBalanceBelowZero(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	var admin string
	_ = f.pool.QueryRow(ctx, `insert into users (email) values ('owner@x.com') returning id`).Scan(&admin)
	f.give(t, 100)
	if err := f.svc.Adjust(ctx, admin, f.userID, 50, "Late delivery apology"); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Adjust(ctx, admin, f.userID, -500, "oops"); !errors.Is(err, loyalty.ErrInsufficient) {
		t.Fatalf("err = %v, want ErrInsufficient", err)
	}
	if err := f.svc.Adjust(ctx, admin, f.userID, 10, ""); err == nil {
		t.Fatal("an adjustment without a reason must be rejected")
	}
	if err := f.svc.Adjust(ctx, admin, f.userID, 0, "nothing"); err == nil {
		t.Fatal("a zero adjustment must be rejected")
	}
	sum, _ := f.svc.Summary(ctx, f.userID)
	if sum.Balance != 150 || len(sum.Recent) == 0 || sum.Recent[0].Note != "Late delivery apology" {
		t.Fatalf("summary = %+v", sum)
	}
}

func TestLookupByLoyaltyID(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	if _, err := f.svc.EnsureID(ctx, f.userID); err != nil {
		t.Fatal(err)
	}
	sum, _ := f.svc.Summary(ctx, f.userID)
	id, err := f.svc.FindUser(ctx, sum.LoyaltyID)
	if err != nil || id != f.userID {
		t.Fatalf("lookup = %q, %v", id, err)
	}
	if _, err := f.svc.FindUser(ctx, "MD-AAAA-AAAA"); !errors.Is(err, loyalty.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
	if _, err := f.svc.FindUser(ctx, "garbage"); !errors.Is(err, loyalty.ErrInvalid) {
		t.Fatalf("err = %v, want ErrInvalid", err)
	}
}

func TestBackfillGivesEveryUserAUniqueID(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	for _, e := range []string{"b@x.com", "c@x.com", "d@x.com"} {
		_, _ = f.pool.Exec(ctx, `insert into users (email) values ($1)`, e)
	}
	if err := f.svc.Backfill(ctx); err != nil {
		t.Fatal(err)
	}
	var missing, distinct, total int
	_ = f.pool.QueryRow(ctx, `select count(*) filter (where loyalty_id is null), count(distinct loyalty_id), count(*) from users`).Scan(&missing, &distinct, &total)
	if missing != 0 || distinct != total {
		t.Fatalf("missing %d, distinct %d of %d", missing, distinct, total)
	}
}
