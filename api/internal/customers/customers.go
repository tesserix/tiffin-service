// Package customers owns user records, delivery addresses and the admin allowlist.
package customers

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tesserix/tiffin-service/api/internal/billing"
	"github.com/tesserix/tiffin-service/api/internal/settings"
)

var (
	ErrInvalid       = errors.New("invalid input")
	ErrReferral      = errors.New("check the referral code or remove it to continue")
	ErrNotFound      = errors.New("not found")
	ErrUnserviceable = errors.New("address could not be located")
)

type User struct {
	ID         string `json:"id"`
	Email      string `json:"email"`
	Name       string `json:"name"`
	Phone      string `json:"phone"`
	OwedCents  int    `json:"owed_cents"`
	IsDriver   bool   `json:"is_driver"`
	IsChef     bool   `json:"is_chef"`
	IsAdmin    bool   `json:"is_admin"`
	HasAddress bool   `json:"has_address"`
}

type Address struct {
	route routeStamp

	NeedsCheck   bool    `json:"needs_check,omitempty"`
	Line1        string  `json:"line1"`
	Suburb       string  `json:"suburb"`
	Postcode     string  `json:"postcode"`
	Instructions string  `json:"instructions"`
	Fee          int     `json:"delivery_fee_cents,omitempty"`
	DistanceKm   float64 `json:"distance_km"`
	Lat          float64 `json:"-"`
	Lng          float64 `json:"-"`
}

type AddressInput struct {
	Line1        string `json:"line1"`
	Suburb       string `json:"suburb"`
	Postcode     string `json:"postcode"`
	Instructions string `json:"instructions"`
}

type Geocoder interface {
	DriveKm(ctx context.Context, from, to billing.Point) (float64, error)
	Locate(ctx context.Context, line1, suburb, postcode string) (billing.Point, error)
}

type Service struct {
	pool     *pgxpool.Pool
	settings *settings.Store
	geo      Geocoder
}

func NewService(pool *pgxpool.Pool, st *settings.Store, geo Geocoder) *Service {
	return &Service{pool: pool, settings: st, geo: geo}
}

func (s *Service) Upsert(ctx context.Context, email, name string) (User, error) {
	return s.SignIn(ctx, email, name, "")
}

// SignIn only supplies the invitation on insert, never on a returning login.
func (s *Service) SignIn(ctx context.Context, email, name, code string) (User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || !strings.Contains(email, "@") {
		return User{}, fmt.Errorf("%w: email", ErrInvalid)
	}
	var id string
	code = strings.ToUpper(strings.TrimSpace(code))
	if len(code) > 12 {
		return User{}, ErrReferral
	}
	err := s.pool.QueryRow(ctx, `insert into users (email, name, signup_code) values ($1, $2, nullif($3,''))
		on conflict (email) do update set name = case when users.name = '' then excluded.name else users.name end
		returning id`, email, strings.TrimSpace(name), code).Scan(&id)
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "P1001" {
		return User{}, ErrReferral
	}
	if err != nil {
		return User{}, fmt.Errorf("upsert user: %w", err)
	}
	return s.Get(ctx, id)
}

func (s *Service) Get(ctx context.Context, id string) (User, error) {
	var u User
	err := s.pool.QueryRow(ctx, `select u.id, u.email, u.name, u.phone, u.owed_cents,
		exists(select 1 from admin_emails a where a.email = u.email),
		exists(select 1 from chef_emails c where c.email=u.email),exists(select from driver_emails where email=u.email),exists(select 1 from addresses d where d.user_id = u.id)
		from users u where u.id = $1`, id).Scan(&u.ID, &u.Email, &u.Name, &u.Phone, &u.OwedCents, &u.IsAdmin, &u.IsChef, &u.IsDriver, &u.HasAddress)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("get user: %w", err)
	}
	return u, nil
}

var auPhone = regexp.MustCompile(`^(0|\+61)[23478][0-9]{8}$`)

func ValidPhone(phone string) bool {
	return auPhone.MatchString(strings.NewReplacer(" ", "", "-", "", "(", "", ")", "").Replace(phone))
}

func (s *Service) UpdateProfile(ctx context.Context, id, name, phone string) (User, error) {
	if !ValidPhone(phone) {
		return User{}, fmt.Errorf("%w: enter an Australian contact number including area code", ErrInvalid)
	}
	if _, err := s.pool.Exec(ctx, `update users set name = $2, phone = $3 where id = $1`, id, strings.TrimSpace(name), strings.TrimSpace(phone)); err != nil {
		return User{}, fmt.Errorf("update profile: %w", err)
	}
	return s.Get(ctx, id)
}

func (s *Service) Locate(ctx context.Context, in AddressInput) (billing.Point, error) {
	line1, suburb, postcode := strings.TrimSpace(in.Line1), strings.TrimSpace(in.Suburb), strings.TrimSpace(in.Postcode)
	if line1 == "" || len(line1) > 180 || suburb == "" || len(suburb) > 100 || !auPostcode.MatchString(postcode) || strings.ContainsAny(suburb, ",\r\n") || strings.ContainsAny(line1, "\r\n") {
		return billing.Point{}, fmt.Errorf("%w: street, suburb and postcode are required", ErrInvalid)
	}
	return s.geo.Locate(ctx, line1, suburb, postcode)
}

var auPostcode = regexp.MustCompile(`^[0-9]{4}$`)

func (s *Service) Estimate(ctx context.Context, userID string, in AddressInput) (Address, error) {
	saved, err := s.Address(ctx, userID)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return Address{}, err
	}
	pt := billing.Point{Lat: saved.Lat, Lng: saved.Lng}
	if err != nil || saved.NeedsCheck || saved.Line1 != strings.TrimSpace(in.Line1) ||
		saved.Suburb != strings.TrimSpace(in.Suburb) || saved.Postcode != strings.TrimSpace(in.Postcode) {
		pt, err = s.Locate(ctx, in)
		if err != nil {
			return Address{}, err
		}
	}
	cfg, err := s.settings.Get(ctx)
	if err != nil {
		return Address{}, err
	}
	km, route, err := savedRoute(ctx, s.pool, s.geo, userID, cfg.Kitchen, pt)
	if err != nil {
		return Address{}, err
	}
	return Address{route: route, Line1: strings.TrimSpace(in.Line1), Suburb: strings.TrimSpace(in.Suburb), Postcode: strings.TrimSpace(in.Postcode),
		Instructions: strings.TrimSpace(in.Instructions), Lat: pt.Lat, Lng: pt.Lng, DistanceKm: km, Fee: billing.DeliveryFee(cfg.DeliveryBands(), km)}, nil
}

func (s *Service) SetAddress(ctx context.Context, userID string, in AddressInput) (Address, error) {
	a, err := s.Estimate(ctx, userID, in)
	if err != nil {
		return Address{}, err
	}
	_, err = s.pool.Exec(ctx, `insert into addresses (user_id, line1, suburb, postcode, lat, lng, distance_km, instructions, route_points, route_checked_at)
		values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		on conflict (user_id) do update set line1=excluded.line1, suburb=excluded.suburb, postcode=excluded.postcode,
		lat=excluded.lat, lng=excluded.lng, distance_km=excluded.distance_km, instructions=excluded.instructions,
		route_points=excluded.route_points, route_checked_at=excluded.route_checked_at`,
		userID, a.Line1, a.Suburb, a.Postcode, a.Lat, a.Lng, a.DistanceKm, a.Instructions, a.route.points, a.route.checked)
	if err != nil {
		return Address{}, fmt.Errorf("save address: %w", err)
	}
	return a, nil
}

func (s *Service) Address(ctx context.Context, userID string) (Address, error) {
	var a Address
	err := s.pool.QueryRow(ctx, `select line1, suburb, postcode, instructions, distance_km, lat, lng from addresses where user_id = $1`, userID).
		Scan(&a.Line1, &a.Suburb, &a.Postcode, &a.Instructions, &a.DistanceKm, &a.Lat, &a.Lng)
	if errors.Is(err, pgx.ErrNoRows) {
		return Address{}, ErrNotFound
	}
	if err != nil {
		return Address{}, fmt.Errorf("get address: %w", err)
	}
	if _, live := s.geo.(*Location); live {
		a.NeedsCheck = LegacyPoint(billing.Point{Lat: a.Lat, Lng: a.Lng})
	}
	return a, nil
}

func (s *Service) EnsureAdmins(ctx context.Context, emails []string) error {
	for _, e := range emails {
		e = strings.ToLower(strings.TrimSpace(e))
		if e == "" {
			continue
		}
		if _, err := s.pool.Exec(ctx, `insert into admin_emails (email) values ($1) on conflict do nothing`, e); err != nil {
			return fmt.Errorf("allowlist %s: %w", e, err)
		}
	}
	return nil
}

func (s *Service) IsAdmin(ctx context.Context, email string) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `select exists(select 1 from admin_emails where email = $1)`, strings.ToLower(email)).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("check admin: %w", err)
	}
	return ok, nil
}

// DevGeocoder resolves a fixed table of Melbourne postcodes; local development only.
type DevGeocoder struct{}

var devPostcodes = map[string]billing.Point{
	"3000": {Lat: -37.8136, Lng: 144.9631},
	"3121": {Lat: -37.8230, Lng: 144.9980},
	"3141": {Lat: -37.8390, Lng: 144.9930},
	"3182": {Lat: -37.8680, Lng: 144.9810},
	"3053": {Lat: -37.8000, Lng: 144.9670},
	"3101": {Lat: -37.8190, Lng: 145.0580},
	"3150": {Lat: -37.8960, Lng: 145.1670},
	"3064": {Lat: -37.5970, Lng: 144.9400},
	"3977": {Lat: -38.1130, Lng: 145.2830},
}

func (DevGeocoder) DriveKm(_ context.Context, from, to billing.Point) (float64, error) {
	return billing.DistanceKm(from, to), nil
}

func (DevGeocoder) Locate(_ context.Context, _, _, postcode string) (billing.Point, error) {
	if p, ok := devPostcodes[postcode]; ok {
		return p, nil
	}
	return billing.Point{}, ErrUnserviceable
}

type Contact struct {
	Name    string `json:"name"`
	Email   string `json:"email"`
	Phone   string `json:"phone"`
	Address string `json:"address"`
}

// Reveal returns a customer's full contact details and records who looked.
func (s *Service) Reveal(ctx context.Context, adminID, userID string) (Contact, error) {
	var c Contact
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `select u.name, u.email, u.phone, coalesce(a.line1 || ', ' || a.suburb || ' ' || a.postcode, '')
			from users u left join addresses a on a.user_id = u.id where u.id::text = $1`, userID).Scan(&c.Name, &c.Email, &c.Phone, &c.Address)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("load contact: %w", err)
		}
		if _, err := tx.Exec(ctx, `insert into pii_access (admin_user_id, subject_kind, subject_id) values ($1, 'customer', $2::uuid)`, adminID, userID); err != nil {
			return fmt.Errorf("record contact access: %w", err)
		}
		return nil
	})
	return c, err
}

func (s *Service) CanChat(ctx context.Context, email string) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `select exists(select from admin_emails where email=$1 union all select from chef_emails where email=$1)`, strings.ToLower(email)).Scan(&ok)
	return ok, err
}
