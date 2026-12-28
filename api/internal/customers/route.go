package customers

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tesserix/tiffin-service/api/internal/billing"
)

type Router interface {
	DriveKm(context.Context, billing.Point, billing.Point) (float64, error)
}

type routeStamp struct {
	points  []float64
	checked time.Time
}

// Reuse only an exact endpoint pair on this customer's current address.
// Never hold a database connection while waiting for the route provider.
func savedRoute(ctx context.Context, pool *pgxpool.Pool, router Router, userID string, from, to billing.Point) (float64, routeStamp, error) {
	stamp := routeStamp{points: []float64{from.Lat, from.Lng, to.Lat, to.Lng}}
	var km float64
	err := pool.QueryRow(ctx, `select distance_km, route_checked_at from addresses
		where user_id=$1 and lat=$2 and lng=$3 and route_points=$4
		and route_checked_at between now()-interval '7 days' and now()`,
		userID, to.Lat, to.Lng, stamp.points).Scan(&km, &stamp.checked)
	if !errors.Is(err, pgx.ErrNoRows) {
		return km, stamp, err
	}
	km, err = router.DriveKm(ctx, from, to)
	if err != nil {
		return 0, routeStamp{}, err
	}
	stamp.checked = time.Now().UTC()
	// An address edit during lookup must never inherit the old distance.
	_, err = pool.Exec(ctx, `update addresses set distance_km=$4, route_points=$5, route_checked_at=$6
		where user_id=$1 and lat=$2 and lng=$3`, userID, to.Lat, to.Lng, km, stamp.points, stamp.checked)
	return km, stamp, err
}

func DeliveryDistance(ctx context.Context, pool *pgxpool.Pool, router Router, userID string, from, to billing.Point) (float64, error) {
	km, _, err := savedRoute(ctx, pool, router, userID, from, to)
	return km, err
}
