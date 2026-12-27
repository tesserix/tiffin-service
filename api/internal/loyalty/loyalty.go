// Package loyalty keeps an append-only points ledger: earn on delivered food spend, redeem for rewards, refund on cancel.
package loyalty

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tesserix/tiffin-service/api/internal/settings"
)

var (
	ErrInsufficient  = errors.New("not enough points")
	ErrUnknownReward = errors.New("that reward is not available")
	ErrNotFound      = errors.New("loyalty id not found")
	ErrInvalid       = errors.New("invalid input")
)

const maxRewardQty = 10

const idAlphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

var (
	idPattern   = regexp.MustCompile(`^MD-[0-9A-HJKMNP-TV-Z]{4}-[0-9A-HJKMNP-TV-Z]{4}$`)
	uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
)

// NewID returns an unguessable, human-typable member id like MD-7K2Q-9XPA.
func NewID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b) // crypto/rand.Read never returns an error on supported platforms
	var sb strings.Builder
	sb.WriteString("MD-")
	for i, v := range b {
		if i == 4 {
			sb.WriteByte('-')
		}
		sb.WriteByte(idAlphabet[int(v)&31])
	}
	return sb.String()
}

func ValidID(id string) bool { return idPattern.MatchString(id) }

// TierFor returns the tier for lifetime points and the next one up, or nil at the top.
func TierFor(l settings.Loyalty, lifetime int) (settings.LoyaltyTier, *settings.LoyaltyTier) {
	cur := l.Tiers[0]
	var next *settings.LoyaltyTier
	for i, t := range l.Tiers {
		if lifetime >= t.MinLifetime {
			cur = t
			next = nil
			if i+1 < len(l.Tiers) {
				next = &l.Tiers[i+1]
			}
		}
	}
	return cur, next
}

// PointsForSpend floors the points earned for foodCents, with the member's tier multiplier applied.
func PointsForSpend(l settings.Loyalty, lifetime, foodCents int) (int, string) {
	t, _ := TierFor(l, lifetime)
	return foodCents * l.PointsPerDollar * t.MultiplierPct / 10000, t.Name
}

type Reward struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	PointsCost  int    `json:"points_cost"`
	PhotoKey    string `json:"photo_key"`
	Active      bool   `json:"active"`
}

type RewardInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	PointsCost  int    `json:"points_cost"`
	PhotoKey    string `json:"photo_key"`
	Active      bool   `json:"active"`
}

func (in RewardInput) validate() error {
	if strings.TrimSpace(in.Name) == "" || len(in.Name) > 80 {
		return fmt.Errorf("%w: reward name is required (max 80 characters)", ErrInvalid)
	}
	if in.PointsCost < 1 || in.PointsCost > 100000 {
		return fmt.Errorf("%w: points cost must be between 1 and 100000", ErrInvalid)
	}
	return nil
}

type RewardReq struct {
	RewardID string `json:"reward_id"`
	Qty      int    `json:"qty"`
}

type Redeemed struct {
	RewardID   string `json:"reward_id"`
	Name       string `json:"name"`
	PointsCost int    `json:"points_cost"`
	Qty        int    `json:"qty"`
}

type Entry struct {
	ReferralID string `json:"referral_id,omitempty"`

	Delta  int       `json:"delta"`
	Reason string    `json:"reason"`
	Note   string    `json:"note"`
	At     time.Time `json:"at"`
}

type Summary struct {
	ReferralStats
	LoyaltyID      string  `json:"loyalty_id"`
	Balance        int     `json:"balance"`
	Lifetime       int     `json:"lifetime"`
	Tier           string  `json:"tier"`
	NextTier       string  `json:"next_tier,omitempty"`
	PointsToNext   int     `json:"points_to_next,omitempty"`
	PointValueCent int     `json:"point_value_cents"`
	Recent         []Entry `json:"recent"`
}

type Service struct {
	pool     *pgxpool.Pool
	settings *settings.Store
}

func NewService(pool *pgxpool.Pool, s *settings.Store) *Service {
	return &Service{pool: pool, settings: s}
}

func lockUser(ctx context.Context, tx pgx.Tx, userID string) error {
	// Serialize balance changes without blocking foreign-key checks held by
	// concurrent delivery notifications. Loyalty never changes the user ID.
	var id string
	if err := tx.QueryRow(ctx, `select id from users where id = $1 for no key update`, userID).Scan(&id); err != nil {
		return fmt.Errorf("lock user %s: %w", userID, err)
	}
	return nil
}

func balance(ctx context.Context, tx pgx.Tx, userID string) (int, error) {
	var n int
	err := tx.QueryRow(ctx, `select coalesce(sum(delta), 0)::int from points_ledger where user_id = $1`, userID).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("sum points: %w", err)
	}
	return n, nil
}

// Earn credits points for a delivered day's food (not delivery fees); repeat calls for the same day are no-ops.
func Earn(ctx context.Context, tx pgx.Tx, cfg settings.Config, orderDayID string) error {
	if !cfg.Loyalty.Enabled {
		return nil
	}
	var userID string
	var food int
	err := tx.QueryRow(ctx, `select o.user_id, d.items_cents from order_days d join orders o on o.id = d.order_id where d.id = $1`, orderDayID).Scan(&userID, &food)
	if err != nil {
		return fmt.Errorf("load order day %s: %w", orderDayID, err)
	}
	if err := lockUser(ctx, tx, userID); err != nil {
		return err
	}
	var lifetime int
	if err := tx.QueryRow(ctx, `select coalesce(sum(delta), 0)::int from points_ledger where user_id = $1 and reason = 'earn'`, userID).Scan(&lifetime); err != nil {
		return fmt.Errorf("sum lifetime points: %w", err)
	}
	pts, tier := PointsForSpend(cfg.Loyalty, lifetime, food)
	if pts <= 0 {
		return nil
	}
	_, err = tx.Exec(ctx, `insert into points_ledger (user_id, delta, reason, order_day_id, note) values ($1,$2,'earn',$3,$4)
		on conflict (order_day_id) where reason = 'earn' do nothing`, userID, pts, orderDayID, tier+" tier")
	if err != nil {
		return fmt.Errorf("record earned points: %w", err)
	}
	return nil
}

// Redeem spends points on rewards attached to one order day; the user row lock serialises concurrent spends.
func Redeem(ctx context.Context, tx pgx.Tx, userID, orderDayID string, reqs []RewardReq) ([]Redeemed, error) {
	if len(reqs) == 0 {
		return nil, nil
	}
	if err := lockUser(ctx, tx, userID); err != nil {
		return nil, err
	}
	out, total, err := Cost(ctx, tx, reqs)
	if err != nil {
		return nil, err
	}
	bal, err := balance(ctx, tx, userID)
	if err != nil {
		return nil, err
	}
	if bal < total {
		return nil, fmt.Errorf("%w: need %d, have %d", ErrInsufficient, total, bal)
	}
	if _, err := tx.Exec(ctx, `insert into points_ledger (user_id, delta, reason, order_day_id) values ($1,$2,'redeem',$3)`, userID, -total, orderDayID); err != nil {
		return nil, fmt.Errorf("record redemption: %w", err)
	}
	for _, o := range out {
		if _, err := tx.Exec(ctx, `insert into order_rewards (order_day_id, reward_id, name, points_cost, qty) values ($1,$2,$3,$4,$5)`,
			orderDayID, o.RewardID, o.Name, o.PointsCost, o.Qty); err != nil {
			return nil, fmt.Errorf("record reward line: %w", err)
		}
	}
	return out, nil
}

// Refund returns the points spent on an order day; calling it again does nothing.
func Refund(ctx context.Context, tx pgx.Tx, userID, orderDayID string) error {
	if err := lockUser(ctx, tx, userID); err != nil {
		return err
	}
	var spent int
	err := tx.QueryRow(ctx, `select coalesce(-sum(delta), 0)::int from points_ledger where order_day_id = $1 and reason = 'redeem'`, orderDayID).Scan(&spent)
	if err != nil {
		return fmt.Errorf("sum redeemed points: %w", err)
	}
	if spent <= 0 {
		return nil
	}
	_, err = tx.Exec(ctx, `insert into points_ledger (user_id, delta, reason, order_day_id) values ($1,$2,'refund',$3)
		on conflict (order_day_id) where reason = 'refund' do nothing`, userID, spent, orderDayID)
	if err != nil {
		return fmt.Errorf("record refund: %w", err)
	}
	return nil
}

// Adjust is an owner correction; it needs a reason and can never push a balance below zero.
func (s *Service) Adjust(ctx context.Context, adminID, userID string, delta int, note string) error {
	note = strings.TrimSpace(note)
	if delta == 0 || note == "" || len(note) > 200 {
		return fmt.Errorf("%w: a non-zero amount and a short reason are required", ErrInvalid)
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockUser(ctx, tx, userID); err != nil {
			return err
		}
		bal, err := balance(ctx, tx, userID)
		if err != nil {
			return err
		}
		if bal+delta < 0 {
			return fmt.Errorf("%w: balance is %d", ErrInsufficient, bal)
		}
		_, err = tx.Exec(ctx, `insert into points_ledger (user_id, delta, reason, actor_user_id, note) values ($1,$2,'adjust',$3,$4)`, userID, delta, adminID, note)
		if err != nil {
			return fmt.Errorf("record adjustment: %w", err)
		}
		return nil
	})
}

// EnsureID gives a user their permanent loyalty id, retrying on the rare collision.
func (s *Service) EnsureID(ctx context.Context, userID string) (string, error) {
	var id *string
	if err := s.pool.QueryRow(ctx, `select loyalty_id from users where id = $1`, userID).Scan(&id); err != nil {
		return "", fmt.Errorf("load loyalty id: %w", err)
	}
	if id != nil {
		return *id, nil
	}
	for range 5 {
		cand := NewID()
		var got string
		err := s.pool.QueryRow(ctx, `update users set loyalty_id = $2 where id = $1 and loyalty_id is null returning loyalty_id`, userID, cand).Scan(&got)
		var pe *pgconn.PgError
		switch {
		case err == nil:
			return got, nil
		case errors.Is(err, pgx.ErrNoRows):
			return s.EnsureID(ctx, userID)
		case errors.As(err, &pe) && pe.Code == "23505":
			continue
		default:
			return "", fmt.Errorf("assign loyalty id: %w", err)
		}
	}
	return "", errors.New("assign loyalty id: too many collisions")
}

func (s *Service) Backfill(ctx context.Context) error {
	rows, err := s.pool.Query(ctx, `select id::text from users where loyalty_id is null`)
	if err != nil {
		return fmt.Errorf("list users without loyalty id: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return fmt.Errorf("read users: %w", err)
	}
	for _, id := range ids {
		if _, err := s.EnsureID(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) FindUser(ctx context.Context, loyaltyID string) (string, error) {
	id := strings.ToUpper(strings.TrimSpace(loyaltyID))
	if !ValidID(id) {
		return "", ErrInvalid
	}
	var userID string
	err := s.pool.QueryRow(ctx, `select id::text from users where loyalty_id = $1`, id).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("find loyalty id: %w", err)
	}
	return userID, nil
}

func (s *Service) Summary(ctx context.Context, userID string) (Summary, error) {
	cfg, err := s.settings.Get(ctx)
	if err != nil {
		return Summary{}, err
	}
	id, err := s.EnsureID(ctx, userID)
	if err != nil {
		return Summary{}, err
	}
	sum := Summary{LoyaltyID: id, PointValueCent: cfg.Loyalty.PointValueCents, Recent: []Entry{}}
	err = s.pool.QueryRow(ctx, `select coalesce(sum(delta),0)::int, coalesce(sum(delta) filter (where reason = 'earn'),0)::int
		from points_ledger where user_id = $1`, userID).Scan(&sum.Balance, &sum.Lifetime)
	if err != nil {
		return Summary{}, fmt.Errorf("sum points: %w", err)
	}
	cur, next := TierFor(cfg.Loyalty, sum.Lifetime)
	sum.Tier = cur.Name
	if next != nil {
		sum.NextTier, sum.PointsToNext = next.Name, next.MinLifetime-sum.Lifetime
	}
	if err := s.referralStats(ctx, userID, &sum.ReferralStats); err != nil {
		return Summary{}, err
	}
	rows, err := s.pool.Query(ctx, `select coalesce(referral_id::text,''), delta, reason, note, created_at from points_ledger where user_id = $1 order by created_at desc, id limit 20`, userID)
	if err != nil {
		return Summary{}, fmt.Errorf("list points history: %w", err)
	}
	sum.Recent, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Entry])
	if err != nil {
		return Summary{}, fmt.Errorf("read points history: %w", err)
	}
	return sum, nil
}

func (s *Service) ListRewards(ctx context.Context, activeOnly bool) ([]Reward, error) {
	rows, err := s.pool.Query(ctx, `select id::text, name, description, points_cost, photo_key, active from rewards
		where active or not $1 order by points_cost, name`, activeOnly)
	if err != nil {
		return nil, fmt.Errorf("list rewards: %w", err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Reward])
	if err != nil {
		return nil, fmt.Errorf("read rewards: %w", err)
	}
	if out == nil {
		out = []Reward{}
	}
	return out, nil
}

func (s *Service) CreateReward(ctx context.Context, in RewardInput) (Reward, error) {
	if err := in.validate(); err != nil {
		return Reward{}, err
	}
	var r Reward
	err := s.pool.QueryRow(ctx, `insert into rewards (name, description, points_cost, photo_key, active) values ($1,$2,$3,$4,$5)
		returning id::text, name, description, points_cost, photo_key, active`, in.Name, in.Description, in.PointsCost, in.PhotoKey, in.Active).
		Scan(&r.ID, &r.Name, &r.Description, &r.PointsCost, &r.PhotoKey, &r.Active)
	if err != nil {
		return Reward{}, fmt.Errorf("create reward: %w", err)
	}
	return r, nil
}

func (s *Service) UpdateReward(ctx context.Context, id string, in RewardInput) (Reward, error) {
	if err := in.validate(); err != nil {
		return Reward{}, err
	}
	if !uuidPattern.MatchString(id) {
		return Reward{}, ErrUnknownReward
	}
	var r Reward
	err := s.pool.QueryRow(ctx, `update rewards set name=$2, description=$3, points_cost=$4, photo_key=$5, active=$6 where id=$1
		returning id::text, name, description, points_cost, photo_key, active`, id, in.Name, in.Description, in.PointsCost, in.PhotoKey, in.Active).
		Scan(&r.ID, &r.Name, &r.Description, &r.PointsCost, &r.PhotoKey, &r.Active)
	if errors.Is(err, pgx.ErrNoRows) {
		return Reward{}, ErrUnknownReward
	}
	if err != nil {
		return Reward{}, fmt.Errorf("update reward: %w", err)
	}
	return r, nil
}

type Queryer interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Cost validates and prices reward requests without spending anything.
func Cost(ctx context.Context, q Queryer, reqs []RewardReq) ([]Redeemed, int, error) {
	seen := map[string]bool{}
	var out []Redeemed
	total := 0
	for _, r := range reqs {
		if !uuidPattern.MatchString(r.RewardID) {
			return nil, 0, ErrUnknownReward
		}
		if r.Qty < 1 || r.Qty > maxRewardQty {
			return nil, 0, fmt.Errorf("%w: quantity must be between 1 and %d", ErrInvalid, maxRewardQty)
		}
		if seen[r.RewardID] {
			return nil, 0, fmt.Errorf("%w: list each reward once", ErrInvalid)
		}
		seen[r.RewardID] = true
		var name string
		var cost int
		err := q.QueryRow(ctx, `select name, points_cost from rewards where id = $1 and active`, r.RewardID).Scan(&name, &cost)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, 0, ErrUnknownReward
		}
		if err != nil {
			return nil, 0, fmt.Errorf("load reward %s: %w", r.RewardID, err)
		}
		out = append(out, Redeemed{RewardID: r.RewardID, Name: name, PointsCost: cost, Qty: r.Qty})
		total += cost * r.Qty
	}
	return out, total, nil
}

// Balance and Lifetime read a user's points outside a transaction, for quotes.
func Balance(ctx context.Context, q Queryer, userID string) (balance, lifetime int, err error) {
	err = q.QueryRow(ctx, `select coalesce(sum(delta),0)::int, coalesce(sum(delta) filter (where reason = 'earn'),0)::int
		from points_ledger where user_id = $1`, userID).Scan(&balance, &lifetime)
	if err != nil {
		return 0, 0, fmt.Errorf("read points: %w", err)
	}
	return balance, lifetime, nil
}
