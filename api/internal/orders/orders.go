// Package orders prices, places, changes and cancels per-day orders and records reviews.
package orders

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tesserix/tiffin-service/api/internal/availability"
	"github.com/tesserix/tiffin-service/api/internal/billing"
	"github.com/tesserix/tiffin-service/api/internal/customers"
	"github.com/tesserix/tiffin-service/api/internal/loyalty"
	"github.com/tesserix/tiffin-service/api/internal/settings"
)

var (
	ErrInvalid            = errors.New("invalid order")
	ErrNotFound           = errors.New("order not found")
	ErrOutsideWindow      = errors.New("day is outside the ordering window")
	ErrCutoff             = availability.ErrCutoff
	ErrNotOnMenu          = errors.New("item is not on the menu for that day")
	ErrProfileIncomplete  = errors.New("add your phone number and delivery address first")
	ErrPaymentUnavailable = errors.New("payment method is not available")
	ErrLocked             = errors.New("this day can no longer be changed")
	ErrNotCancellable     = errors.New("this day can no longer be cancelled")
	ErrNotDelivered       = errors.New("only delivered meals can be reviewed")
)

var ErrDeliveryChanged = errors.New("delivery details changed, refresh checkout to review the new fee")

var ErrRequestConflict = errors.New("checkout already used for a different order")

const maxQty = 20

type LineReq struct {
	ItemID string `json:"item_id"`
	Size   string `json:"size,omitempty"`
	Qty    int    `json:"qty"`
}

type DayReq struct {
	Date    string              `json:"date"`
	Lines   []LineReq           `json:"lines"`
	Rewards []loyalty.RewardReq `json:"rewards,omitempty"`
}

type CreateReq struct {
	SpiceLevel       string   `json:"spice_level,omitempty"`
	KitchenNotes     string   `json:"kitchen_notes,omitempty"`
	ExpectedDelivery *int     `json:"expected_delivery_cents,omitempty"`
	RequestID        string   `json:"request_id,omitempty"`
	Dietary          string   `json:"dietary"`
	PaymentMethod    string   `json:"payment_method"`
	Days             []DayReq `json:"days"`
}

type DayQuote struct {
	Date             string `json:"date"`
	ItemsCents       int    `json:"items_cents"`
	DeliveryFeeCents int    `json:"delivery_fee_cents"`
	TotalCents       int    `json:"total_cents"`
}

type Quote struct {
	Days       []DayQuote `json:"days"`
	OwedCents  int        `json:"owed_cents"`
	TotalCents int        `json:"total_cents"`
	DistanceKm float64    `json:"distance_km"`

	PointsSpend   int `json:"points_spend"`
	PointsBalance int `json:"points_balance"`
	PointsEarn    int `json:"points_earn"`
}

type Line struct {
	ItemID         string `json:"item_id"`
	Name           string `json:"name"`
	UnitPriceCents int    `json:"unit_price_cents"`
	Qty            int    `json:"qty"`
	Reviewed       bool   `json:"reviewed"`
}

type Day struct {
	CancelReason      string             `json:"cancel_reason,omitempty"`
	CancelledBy       string             `json:"cancelled_by,omitempty"`
	HasPayIDProof     bool               `json:"has_payid_proof,omitempty"`
	Address           string             `json:"address"`
	PaymentReference  string             `json:"payment_reference"`
	CollectCents      int                `json:"collect_cents"`
	ID                string             `json:"id"`
	Date              string             `json:"date"`
	DeliverAt         time.Time          `json:"deliver_at"`
	Status            string             `json:"status"`
	ItemsCents        int                `json:"items_cents"`
	DeliveryFeeCents  int                `json:"delivery_fee_cents"`
	TotalCents        int                `json:"total_cents"`
	CancelFeeCents    int                `json:"cancel_fee_cents"`
	Lines             []Line             `json:"lines"`
	DeliverUntil      time.Time          `json:"deliver_until"`
	Rewards           []loyalty.Redeemed `json:"rewards"`
	PointsSpent       int                `json:"points_spent"`
	CanModify         bool               `json:"can_modify"`
	CanCancel         bool               `json:"can_cancel"`
	CancelFeeNowCents int                `json:"cancel_fee_now_cents"`
}

type Order struct {
	PayID            string    `json:"payid,omitempty"`
	PayIDName        string    `json:"payid_name,omitempty"`
	Dietary          string    `json:"dietary"`
	ID               string    `json:"id"`
	PaymentMethod    string    `json:"payment_method"`
	OwedAppliedCents int       `json:"owed_applied_cents"`
	CreatedAt        time.Time `json:"created_at"`
	Days             []Day     `json:"days"`
}

type CancelResult struct {
	FeeCents    int `json:"fee_cents"`
	RefundCents int `json:"refund_cents"`
}

type Router interface {
	DriveKm(context.Context, billing.Point, billing.Point) (float64, error)
}

type Service struct {
	Router        Router
	pool          *pgxpool.Pool
	settings      *settings.Store
	av            *availability.Service
	now           func() time.Time
	StripeEnabled bool
}

func NewService(pool *pgxpool.Pool, st *settings.Store, now func() time.Time) *Service {
	return &Service{pool: pool, settings: st, av: availability.NewService(pool, now), now: now}
}

type queryer interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type pricedLine struct {
	itemID, name string
	unit, qty    int
}

type pricedDay struct {
	date       string
	deliverAt  time.Time
	deliverEnd time.Time
	rewards    []loyalty.RewardReq
	meals      int
	lines      []pricedLine
	items      int
	fee        int
	total      int
}

type profile struct {
	phone, addressText, instructions string
	distanceKm, lat, lng             float64
	owedCents                        int
}

func (s *Service) loadProfile(ctx context.Context, q queryer, userID string, lock bool) (profile, error) {
	sql := `select u.phone, a.line1 || ', ' || a.suburb || ' ' || a.postcode, a.instructions, a.distance_km, a.lat, a.lng, u.owed_cents
		from users u join addresses a on a.user_id = u.id where u.id = $1 and btrim(a.line1)<>'' and btrim(a.suburb)<>'' and a.postcode ~ '^[0-9]{4}$'`
	if lock {
		sql += ` for update of u`
	}
	var p profile
	err := q.QueryRow(ctx, sql, userID).Scan(&p.phone, &p.addressText, &p.instructions, &p.distanceKm, &p.lat, &p.lng, &p.owedCents)
	if errors.Is(err, pgx.ErrNoRows) {
		return profile{}, ErrProfileIncomplete
	}
	if err != nil {
		return profile{}, fmt.Errorf("load profile: %w", err)
	}
	if !customers.ValidPhone(p.phone) {
		return profile{}, ErrProfileIncomplete
	}
	return p, nil
}

func (s *Service) priceLines(ctx context.Context, q queryer, day string, reqs []LineReq) ([]pricedLine, int, error) {
	if len(reqs) == 0 {
		return nil, 0, fmt.Errorf("%w: no items for %s", ErrInvalid, day)
	}
	ids := make([]string, 0, len(reqs))
	seen := map[string]bool{}
	for _, l := range reqs {
		if l.Qty < 1 || l.Qty > maxQty {
			return nil, 0, fmt.Errorf("%w: quantity must be 1-%d", ErrInvalid, maxQty)
		}
		if seen[l.ItemID+"/"+l.Size] {
			return nil, 0, fmt.Errorf("%w: item repeated on %s", ErrInvalid, day)
		}
		seen[l.ItemID+"/"+l.Size] = true
		ids = append(ids, l.ItemID)
	}
	// Read the price and serving together, then freeze the description on the order line.
	rows, err := q.Query(ctx, `select i.id::text, coalesce(z.size,''), coalesce(p.display_name,i.name),
		coalesce(z.price_cents,i.price_cents), coalesce(p.label,'')
		from menu_days m join items i on i.id=m.item_id
		left join item_sizes z on z.item_id=i.id
		left join menu_portions p on p.item_id=i.id and (not p.sized or p.size=z.size)
		where m.day=$1::date and i.active and i.id::text=any($2)`, day, ids)
	if err != nil {
		return nil, 0, fmt.Errorf("price items: %w", err)
	}
	defer rows.Close()
	type row struct {
		name  string
		price int
	}
	found := map[string]map[string]row{}
	for rows.Next() {
		var id, size, label string
		var r row
		if err := rows.Scan(&id, &size, &r.name, &r.price, &label); err != nil {
			return nil, 0, fmt.Errorf("scan item: %w", err)
		}
		if size != "" {
			r.name += " (" + strings.ToUpper(size[:1]) + size[1:] + ")"
		}
		if label != "" {
			r.name += " · " + label
		}
		if found[id] == nil {
			found[id] = map[string]row{}
		}
		found[id][size] = r
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("read items: %w", err)
	}
	out := make([]pricedLine, 0, len(reqs))
	total := 0
	for _, l := range reqs {
		options, ok := found[l.ItemID]
		if !ok {
			return nil, 0, fmt.Errorf("%w: %s", ErrNotOnMenu, day)
		}
		r, ok := options[l.Size]
		if !ok {
			if single, exists := options[""]; exists {
				return nil, 0, fmt.Errorf("%w: %s has no sizes", ErrInvalid, single.name)
			}
			return nil, 0, fmt.Errorf("%w: choose a valid size", ErrInvalid)
		}
		out = append(out, pricedLine{itemID: l.ItemID, name: r.name, unit: r.price, qty: l.Qty})
		total += r.price * l.Qty
	}
	return out, total, nil
}

func checkMinimum(cfg settings.Config, distanceKm float64, date string, cents int) error {
	rule := cfg.DeliveryRadius
	minimum := rule.Minimum(distanceKm)
	if cents < minimum {
		return fmt.Errorf("%w: for %s, add A$%.2f of food to reach the A$%.2f minimum beyond %g km. Delivery fees are separate", ErrInvalid, date, float64(minimum-cents)/100, float64(minimum)/100, rule.ThresholdKm)
	}
	return nil
}

func (s *Service) priceOrder(ctx context.Context, q queryer, cfg settings.Config, p profile, req CreateReq, manual bool) ([]pricedDay, error) {
	if !cfg.AllowKitchenNotes && (strings.TrimSpace(req.Dietary) != "" || strings.TrimSpace(req.KitchenNotes) != "") {
		return nil, fmt.Errorf("%w: only spice level is available. We cannot accommodate dietary restrictions", ErrInvalid)
	}
	if req.PaymentMethod != "cod" && req.PaymentMethod != "payid" && req.PaymentMethod != "stripe" {
		return nil, fmt.Errorf("%w: unknown payment method", ErrInvalid)
	}
	if (req.PaymentMethod == "payid" && cfg.PayID == "") || (req.PaymentMethod == "stripe" && !s.StripeEnabled) {
		return nil, ErrPaymentUnavailable
	}
	if len(req.Days) == 0 {
		return nil, fmt.Errorf("%w: choose at least one day", ErrInvalid)
	}
	now := s.now()
	today, err := cfg.Today(now)
	if err != nil {
		return nil, err
	}
	last, err := settings.AddDays(today, settings.CustomerWindowDays-1)
	if err != nil {
		return nil, err
	}
	fee := billing.DeliveryFee(cfg.DeliveryBands(), p.distanceKm)
	days := make([]pricedDay, 0, len(req.Days))
	seen := map[string]bool{}
	dates := make([]string, 0, len(req.Days))
	for _, d := range req.Days {
		if _, err := time.Parse("2006-01-02", d.Date); err == nil {
			dates = append(dates, d.Date)
		}
	}
	status, err := s.av.ForDays(ctx, q, cfg, dates)
	if err != nil {
		return nil, err
	}
	for _, d := range req.Days {
		if _, err := time.Parse("2006-01-02", d.Date); err != nil {
			return nil, fmt.Errorf("%w: bad date %q", ErrInvalid, d.Date)
		}
		if seen[d.Date] {
			return nil, fmt.Errorf("%w: %s chosen twice", ErrInvalid, d.Date)
		}
		seen[d.Date] = true
		if d.Date < today || d.Date > last {
			return nil, fmt.Errorf("%w: %s", ErrOutsideWindow, d.Date)
		}
		at, err := cfg.DeliveryAt(d.Date)
		if err != nil {
			return nil, err
		}
		until, err := cfg.DeliveryUntil(d.Date)
		if err != nil {
			return nil, err
		}
		lines, items, err := s.priceLines(ctx, q, d.Date, d.Lines)
		if err != nil {
			return nil, err
		}
		if err := checkMinimum(cfg, p.distanceKm, d.Date, items); err != nil {
			return nil, err
		}
		meals := 0
		for _, l := range lines {
			meals += l.qty
		}
		st := status[d.Date]
		if !st.Open && !(manual && (st.Reason == availability.ReasonCutoff || st.Reason == availability.ReasonSoldOut)) {
			return nil, fmt.Errorf("%w: %s", st.Err(), d.Date)
		}
		if !manual && st.Left != nil && meals > *st.Left {
			return nil, fmt.Errorf("%w: only %d left on %s", availability.ErrSoldOut, *st.Left, d.Date)
		}
		days = append(days, pricedDay{date: d.Date, deliverAt: at, deliverEnd: until, rewards: d.Rewards, meals: meals, lines: lines, items: items, fee: fee, total: items + fee})
	}
	sort.Slice(days, func(i, j int) bool { return days[i].date < days[j].date })
	return days, nil
}

func (s *Service) routedProfile(ctx context.Context, userID string, kitchen billing.Point) (profile, error) {
	p, err := s.loadProfile(ctx, s.pool, userID, false)
	if err != nil || s.Router == nil {
		return p, err
	}
	point := billing.Point{Lat: p.lat, Lng: p.lng}
	if customers.LegacyPoint(point) {
		return profile{}, customers.ErrVerifyAddress
	}
	p.distanceKm, err = s.Router.DriveKm(ctx, kitchen, point)
	return p, err
}

func (s *Service) Quote(ctx context.Context, userID string, req CreateReq) (Quote, error) {
	if _, err := req.notes(); err != nil {
		return Quote{}, err
	}
	cfg, err := s.settings.Get(ctx)
	if err != nil {
		return Quote{}, err
	}
	p, err := s.routedProfile(ctx, userID, cfg.Kitchen)
	if err != nil {
		return Quote{}, err
	}
	days, err := s.priceOrder(ctx, s.pool, cfg, p, req, false)
	if err != nil {
		return Quote{}, err
	}
	q := Quote{OwedCents: p.owedCents, TotalCents: p.owedCents, DistanceKm: p.distanceKm}
	food := 0
	for _, d := range days {
		q.Days = append(q.Days, DayQuote{Date: d.date, ItemsCents: d.items, DeliveryFeeCents: d.fee, TotalCents: d.total})
		q.TotalCents += d.total
		food += d.items
		_, cost, err := loyalty.Cost(ctx, s.pool, d.rewards)
		if err != nil {
			return Quote{}, err
		}
		q.PointsSpend += cost
	}
	bal, lifetime, err := loyalty.Balance(ctx, s.pool, userID)
	if err != nil {
		return Quote{}, err
	}
	q.PointsBalance = bal
	if q.PointsSpend > bal {
		return Quote{}, fmt.Errorf("%w: need %d, have %d", loyalty.ErrInsufficient, q.PointsSpend, bal)
	}
	if cfg.Loyalty.Enabled {
		q.PointsEarn, _ = loyalty.PointsForSpend(cfg.Loyalty, lifetime, food)
	}
	return q, nil
}

func (s *Service) Create(ctx context.Context, userID string, req CreateReq) (Order, error) {
	return s.create(ctx, userID, req, "")
}
func (s *Service) Manual(ctx context.Context, userID, actor string, req CreateReq) (Order, error) {
	if actor == "" || (req.PaymentMethod != "cod" && req.PaymentMethod != "payid") || len(req.Days) != 1 || len(req.Days[0].Rewards) != 0 {
		return Order{}, ErrInvalid
	}
	return s.create(ctx, userID, req, actor)
}
func (s *Service) create(ctx context.Context, userID string, req CreateReq, actor string) (Order, error) {
	notes, err := req.notes()
	if err != nil {
		return Order{}, err
	}
	cfg, err := s.settings.Get(ctx)
	if err != nil {
		return Order{}, err
	}
	var orderID string
	var fingerprint []byte
	if req.RequestID != "" {
		if len(req.RequestID) < 12 || len(req.RequestID) > 80 || strings.ContainsRune(req.RequestID, 0) {
			return Order{}, ErrInvalid
		}
		data, err := json.Marshal(req)
		if err != nil {
			return Order{}, err
		}
		sum := sha256.Sum256(data)
		fingerprint = sum[:]
	}
	// Network calls must not hold the date or profile locks. A completed
	// idempotent retry still wins if the route is temporarily unavailable.
	var routed profile
	var routeErr error
	if s.Router != nil {
		routed, routeErr = s.routedProfile(ctx, userID, cfg.Kitchen)
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockDates(ctx, tx, req.Days); err != nil {
			return err
		}
		p, err := s.loadProfile(ctx, tx, userID, true)
		if err != nil {
			return err
		}
		// The profile row serializes checkouts even when a reused key changes dates.
		if req.RequestID != "" {
			var previous []byte
			var enteredBy string
			err := tx.QueryRow(ctx, `select id,request_hash,coalesce(entered_by::text,'') from orders
				where user_id=$1 and request_id=$2`, userID, req.RequestID).Scan(&orderID, &previous, &enteredBy)
			if err == nil {
				if !bytes.Equal(previous, fingerprint) || enteredBy != actor {
					return ErrRequestConflict
				}
				return nil
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
		if routeErr != nil {
			return routeErr
		}
		if s.Router != nil {
			if routed.lat != p.lat || routed.lng != p.lng || routed.addressText != p.addressText {
				return ErrDeliveryChanged
			}
			p.distanceKm = routed.distanceKm
			if actor == "" && (req.ExpectedDelivery == nil || *req.ExpectedDelivery != billing.DeliveryFee(cfg.DeliveryBands(), p.distanceKm)) {
				return ErrDeliveryChanged
			}
		}
		days, err := s.priceOrder(ctx, tx, cfg, p, req, actor != "")
		if err != nil {
			return err
		}
		var recipient, name string
		if req.PaymentMethod == "payid" {
			recipient, name = cfg.PayID, cfg.PayIDName
		}
		if err := tx.QueryRow(ctx, `insert into orders (user_id, payment_method, owed_applied_cents,dietary,entered_by,payid,payid_name,request_id,request_hash) values ($1,$2,$3,$4,nullif($5,'')::uuid,$6,$7,nullif($8,''),$9) returning id`,
			userID, req.PaymentMethod, p.owedCents, notes, actor, recipient, name, req.RequestID, fingerprint).Scan(&orderID); err != nil {
			return fmt.Errorf("insert order: %w", err)
		}
		if p.owedCents > 0 {
			if _, err := tx.Exec(ctx, `update users set owed_cents = 0 where id = $1`, userID); err != nil {
				return fmt.Errorf("clear owed fees: %w", err)
			}
		}
		for _, d := range days {
			var dayID string
			err := tx.QueryRow(ctx, `insert into order_days (order_id, day, deliver_at, deliver_until, items_cents, delivery_fee_cents, total_cents,
				address_text, distance_km, instructions, phone, lat, lng) values ($1,$2::date,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13) returning id`,
				orderID, d.date, d.deliverAt, d.deliverEnd, d.items, d.fee, d.total, p.addressText, p.distanceKm, p.instructions, p.phone, p.lat, p.lng).Scan(&dayID)
			if err != nil {
				return fmt.Errorf("insert day %s: %w", d.date, err)
			}
			if err := insertLines(ctx, tx, dayID, d.lines); err != nil {
				return err
			}
			if _, err := loyalty.Redeem(ctx, tx, userID, dayID, d.rewards); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return Order{}, err
	}
	return s.orderByID(ctx, userID, orderID)
}

// lockDates serialises concurrent orders for the same days so the meal cap cannot be overshot.
func lockDates(ctx context.Context, tx pgx.Tx, days []DayReq) error {
	dates := make([]string, 0, len(days))
	for _, d := range days {
		dates = append(dates, d.Date)
	}
	sort.Strings(dates)
	for i, d := range dates {
		if i > 0 && d == dates[i-1] {
			continue
		}
		if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtext($1))`, "day:"+d); err != nil {
			return fmt.Errorf("lock day %s: %w", d, err)
		}
	}
	return nil
}

func insertLines(ctx context.Context, tx pgx.Tx, dayID string, lines []pricedLine) error {
	for _, l := range lines {
		if _, err := tx.Exec(ctx, `insert into order_lines (order_day_id, item_id, name, unit_price_cents, qty) values ($1,$2,$3,$4,$5)`,
			dayID, l.itemID, l.name, l.unit, l.qty); err != nil {
			return fmt.Errorf("insert line: %w", err)
		}
	}
	return nil
}

func (s *Service) orderByID(ctx context.Context, userID, id string) (Order, error) {
	all, err := s.list(ctx, userID, id)
	if err != nil {
		return Order{}, err
	}
	if len(all) == 0 {
		return Order{}, ErrNotFound
	}
	return all[0], nil
}

func (s *Service) List(ctx context.Context, userID string) ([]Order, error) {
	return s.list(ctx, userID, "")
}

func (s *Service) list(ctx context.Context, userID, onlyOrder string) ([]Order, error) {
	cfg, err := s.settings.Get(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `select id, payment_method, owed_applied_cents, created_at,dietary,payid,payid_name from orders
		where user_id = $1 and ($2 = '' or id::text = $2) order by created_at desc, id`, userID, onlyOrder)
	if err != nil {
		return nil, fmt.Errorf("list orders: %w", err)
	}
	var out []Order
	byID := map[string]*Order{}
	var ids []string
	for rows.Next() {
		var o Order
		if err := rows.Scan(&o.ID, &o.PaymentMethod, &o.OwedAppliedCents, &o.CreatedAt, &o.Dietary, &o.PayID, &o.PayIDName); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan order: %w", err)
		}
		out = append(out, o)
		ids = append(ids, o.ID)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		byID[out[i].ID] = &out[i]
	}
	if len(ids) == 0 {
		return out, nil
	}
	drows, err := s.pool.Query(ctx, `select order_id::text, id, day::text, deliver_at, coalesce(deliver_until, deliver_at), status, items_cents, delivery_fee_cents, total_cents, cancel_fee_cents, p.payment_reference,p.collect_cents,address_text,cancel_reason,cancelled_by,payid_proof_key is not null
 from order_days join day_collections p on p.day_id=order_days.id where order_id = any($1::text[]::uuid[]) order by day, created_at`, ids)
	if err != nil {
		return nil, fmt.Errorf("list days: %w", err)
	}
	var dayIDs []string
	type pending struct {
		orderID string
		day     Day
	}
	var pend []pending
	for drows.Next() {
		var oid string
		var d Day
		if err := drows.Scan(&oid, &d.ID, &d.Date, &d.DeliverAt, &d.DeliverUntil, &d.Status, &d.ItemsCents, &d.DeliveryFeeCents, &d.TotalCents, &d.CancelFeeCents, &d.PaymentReference, &d.CollectCents, &d.Address, &d.CancelReason, &d.CancelledBy, &d.HasPayIDProof); err != nil {
			drows.Close()
			return nil, fmt.Errorf("scan day: %w", err)
		}
		pend = append(pend, pending{oid, d})
		dayIDs = append(dayIDs, d.ID)
	}
	drows.Close()
	if err := drows.Err(); err != nil {
		return nil, err
	}
	lines := map[string][]Line{}
	if len(dayIDs) > 0 {
		lrows, err := s.pool.Query(ctx, `select l.order_day_id::text, l.item_id::text, l.name, l.unit_price_cents, l.qty,
			exists(select 1 from reviews r where r.order_day_id = l.order_day_id and r.item_id = l.item_id)
			from order_lines l where l.order_day_id = any($1::text[]::uuid[]) order by l.name`, dayIDs)
		if err != nil {
			return nil, fmt.Errorf("list lines: %w", err)
		}
		for lrows.Next() {
			var did string
			var l Line
			if err := lrows.Scan(&did, &l.ItemID, &l.Name, &l.UnitPriceCents, &l.Qty, &l.Reviewed); err != nil {
				lrows.Close()
				return nil, fmt.Errorf("scan line: %w", err)
			}
			lines[did] = append(lines[did], l)
		}
		lrows.Close()
		if err := lrows.Err(); err != nil {
			return nil, err
		}
	}
	rewards := map[string][]loyalty.Redeemed{}
	if len(dayIDs) > 0 {
		rrows, err := s.pool.Query(ctx, `select order_day_id::text, reward_id::text, name, points_cost, qty from order_rewards where order_day_id = any($1::text[]::uuid[]) order by name`, dayIDs)
		if err != nil {
			return nil, fmt.Errorf("list rewards: %w", err)
		}
		for rrows.Next() {
			var did string
			var r loyalty.Redeemed
			if err := rrows.Scan(&did, &r.RewardID, &r.Name, &r.PointsCost, &r.Qty); err != nil {
				rrows.Close()
				return nil, fmt.Errorf("scan reward: %w", err)
			}
			rewards[did] = append(rewards[did], r)
		}
		rrows.Close()
		if err := rrows.Err(); err != nil {
			return nil, err
		}
	}
	policy := cfg.Policy()
	now := s.now()
	for _, p := range pend {
		d := p.day
		d.Lines = lines[d.ID]
		d.Rewards = rewards[d.ID]
		if d.Rewards == nil {
			d.Rewards = []loyalty.Redeemed{}
		}
		for _, r := range d.Rewards {
			d.PointsSpent += r.PointsCost * r.Qty
		}
		editable := d.Status == "placed" || d.Status == "accepted"
		d.CanModify = editable && billing.CanModify(policy, now, d.DeliverAt)
		if cancellableStatus(d.Status) {
			if fee, err := billing.CancellationFee(policy, now, d.DeliverAt, d.TotalCents); err == nil {
				d.CanCancel, d.CancelFeeNowCents = true, fee
			}
		}
		o := byID[p.orderID]
		o.Days = append(o.Days, d)
	}
	return out, nil
}

func cancellableStatus(status string) bool {
	switch status {
	case "placed", "accepted", "preparing", "ready":
		return true
	}
	return false
}

type dayRow struct {
	distanceKm                  float64
	orderDayID, orderID, status string
	deliverAt                   time.Time
	itemsCents                  int
	feeCents                    int
	totalCents                  int
	paymentMethod               string
}

func lockDay(ctx context.Context, tx pgx.Tx, userID, dayID string) (dayRow, error) {
	var d dayRow
	err := tx.QueryRow(ctx, `select d.id::text, d.order_id::text, d.status, d.deliver_at, d.items_cents, d.delivery_fee_cents, d.total_cents, o.payment_method, d.distance_km
		from order_days d join orders o on o.id = d.order_id
		where d.id::text = $1 and o.user_id = $2 for update of d`, dayID, userID).
		Scan(&d.orderDayID, &d.orderID, &d.status, &d.deliverAt, &d.itemsCents, &d.feeCents, &d.totalCents, &d.paymentMethod, &d.distanceKm)
	if errors.Is(err, pgx.ErrNoRows) {
		return dayRow{}, ErrNotFound
	}
	if err != nil {
		return dayRow{}, fmt.Errorf("lock day: %w", err)
	}
	return d, nil
}

func (s *Service) ModifyDay(ctx context.Context, userID, dayID string, reqs []LineReq) (Day, error) {
	cfg, err := s.settings.Get(ctx)
	if err != nil {
		return Day{}, err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		d, err := lockDay(ctx, tx, userID, dayID)
		if err != nil {
			return err
		}
		if (d.status != "placed" && d.status != "accepted") || !billing.CanModify(cfg.Policy(), s.now(), d.deliverAt) {
			return ErrLocked
		}
		date := d.deliverAt.In(mustLoc(cfg)).Format("2006-01-02")
		if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtext($1))`, "day:"+date); err != nil {
			return fmt.Errorf("lock day %s: %w", date, err)
		}
		lines, items, err := s.priceLines(ctx, tx, date, reqs)
		if err != nil {
			return err
		}
		if err := checkMinimum(cfg, d.distanceKm, date, items); err != nil {
			return err
		}
		if err := s.checkCapForModify(ctx, tx, cfg, date, d.orderDayID, lines); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `delete from order_lines where order_day_id = $1`, d.orderDayID); err != nil {
			return fmt.Errorf("clear lines: %w", err)
		}
		if err := insertLines(ctx, tx, d.orderDayID, lines); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `update order_days set items_cents = $2, total_cents = $2 + delivery_fee_cents where id = $1`, d.orderDayID, items)
		if err != nil {
			return fmt.Errorf("update totals: %w", err)
		}
		return nil
	})
	if err != nil {
		return Day{}, err
	}
	return s.dayByID(ctx, userID, dayID)
}

// checkCapForModify counts the day's other meals, so a customer's own current meals are not double-counted.
func (s *Service) checkCapForModify(ctx context.Context, tx pgx.Tx, cfg settings.Config, date, dayID string, lines []pricedLine) error {
	ov, err := availability.Overrides(ctx, tx, []string{date})
	if err != nil {
		return err
	}
	booked, err := availability.Booked(ctx, tx, []string{date})
	if err != nil {
		return err
	}
	var own int
	if err := tx.QueryRow(ctx, `select coalesce(sum(qty),0)::int from order_lines where order_day_id = $1`, dayID).Scan(&own); err != nil {
		return fmt.Errorf("count own meals: %w", err)
	}
	st, err := availability.Compute(cfg, date, ov[date], booked[date]-own, s.now())
	if err != nil {
		return err
	}
	meals := 0
	for _, l := range lines {
		meals += l.qty
	}
	if st.Left != nil && meals > *st.Left {
		return fmt.Errorf("%w: only %d left on %s", availability.ErrSoldOut, *st.Left, date)
	}
	return nil
}

func mustLoc(cfg settings.Config) *time.Location {
	loc, err := cfg.Location()
	if err != nil {
		return time.UTC
	}
	return loc
}

func (s *Service) dayByID(ctx context.Context, userID, dayID string) (Day, error) {
	all, err := s.list(ctx, userID, "")
	if err != nil {
		return Day{}, err
	}
	for _, o := range all {
		for _, d := range o.Days {
			if d.ID == dayID {
				return d, nil
			}
		}
	}
	return Day{}, ErrNotFound
}

func (s *Service) CancelDay(ctx context.Context, userID, dayID string) (CancelResult, error) {
	return s.CancelWithReason(ctx, userID, dayID, "Cancelled by customer", false)
}

func (s *Service) CancelWithReason(ctx context.Context, actor, dayID, reason string, admin bool) (CancelResult, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" || len([]rune(reason)) > 400 || strings.ContainsRune(reason, 0) {
		return CancelResult{}, fmt.Errorf("%w: enter a cancellation reason up to 400 characters", ErrInvalid)
	}
	cfg, err := s.settings.Get(ctx)
	if err != nil {
		return CancelResult{}, err
	}
	var res CancelResult
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		userID, role := actor, "customer"
		if admin {
			role = "admin"
			err := tx.QueryRow(ctx, `select o.user_id from order_days d join orders o on o.id=d.order_id
				join users u on u.id::text=$2 join admin_emails a on a.email=u.email where d.id::text=$1`, dayID, actor).Scan(&userID)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			if err != nil {
				return err
			}
		}
		d, err := lockDay(ctx, tx, userID, dayID)
		if err != nil {
			return err
		}
		if !cancellableStatus(d.status) {
			return ErrNotCancellable
		}
		now := s.now()
		fee := 0
		if !admin {
			fee, err = billing.CancellationFee(cfg.Policy(), now, d.deliverAt, d.totalCents)
			if err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `update order_days set status = 'cancelled', cancel_fee_cents = $2, cancelled_at = $3, cancel_reason=$4, cancelled_by=$5, cancel_actor=$6 where id = $1`,
			d.orderDayID, fee, now, reason, role, actor); err != nil {
			return fmt.Errorf("cancel day: %w", err)
		}
		if fee > 0 && (d.paymentMethod == "cod" || d.paymentMethod == "payid") {
			if _, err := tx.Exec(ctx, `update users set owed_cents = owed_cents + $2 where id = $1`, userID, fee); err != nil {
				return fmt.Errorf("record owed fee: %w", err)
			}
		}
		if err := restoreCarriedFees(ctx, tx, userID, d.orderID); err != nil {
			return err
		}
		if err := loyalty.Refund(ctx, tx, userID, d.orderDayID); err != nil {
			return err
		}
		res = CancelResult{FeeCents: fee, RefundCents: d.totalCents - fee}
		return nil
	})
	return res, err
}

// restoreCarriedFees returns owed fees folded into an order to the customer once no live day remains to collect them on.
func restoreCarriedFees(ctx context.Context, tx pgx.Tx, userID, orderID string) error {
	var carried int
	var live bool
	err := tx.QueryRow(ctx, `select o.owed_applied_cents, exists(select 1 from order_days d where d.order_id = o.id and d.status <> 'cancelled')
		from orders o where o.id::text = $1 for update`, orderID).Scan(&carried, &live)
	if err != nil {
		return fmt.Errorf("check carried fees: %w", err)
	}
	if live || carried == 0 {
		return nil
	}
	if _, err := tx.Exec(ctx, `update orders set owed_applied_cents = 0 where id::text = $1`, orderID); err != nil {
		return fmt.Errorf("clear carried fees: %w", err)
	}
	if _, err := tx.Exec(ctx, `update users set owed_cents = owed_cents + $2 where id = $1`, userID, carried); err != nil {
		return fmt.Errorf("restore carried fees: %w", err)
	}
	return nil
}

func (s *Service) Review(ctx context.Context, userID, dayID, itemID string, rating int, comment string) error {
	return s.SubmitReview(ctx, userID, dayID, itemID, rating, 0, comment, false)
}

func (s *Service) SubmitReview(ctx context.Context, userID, dayID, itemID string, rating, chef int, comment string, shared bool) error {
	comment = strings.TrimSpace(comment)
	if len([]rune(comment)) > 1000 || chef < 0 || chef > 5 {
		return ErrInvalid
	}
	if shared {
		if err := publicText(comment); err != nil {
			return err
		}
	}
	if rating < 1 || rating > 5 {
		return fmt.Errorf("%w: rating must be 1-5", ErrInvalid)
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		d, err := lockDay(ctx, tx, userID, dayID)
		if err != nil {
			return err
		}
		if d.status != "delivered" {
			return ErrNotDelivered
		}
		var ordered bool
		if err := tx.QueryRow(ctx, `select exists(select 1 from order_lines where order_day_id = $1 and item_id::text = $2)`, d.orderDayID, itemID).Scan(&ordered); err != nil {
			return fmt.Errorf("check ordered item: %w", err)
		}
		if !ordered {
			return fmt.Errorf("%w: item was not part of this day", ErrInvalid)
		}
		tag, err := tx.Exec(ctx, `insert into reviews (user_id, item_id, order_day_id, rating, comment, chef_rating, shared)
			values ($1, $2::uuid, $3, $4, $5, nullif($6::int,0), $7) on conflict do nothing`, userID, itemID, d.orderDayID, rating, comment, chef, shared)
		if err != nil {
			return fmt.Errorf("save review: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return fmt.Errorf("%w: already reviewed", ErrInvalid)
		}
		return nil
	})
}
