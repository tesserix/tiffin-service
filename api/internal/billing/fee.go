// Package billing holds the money rules: delivery fee, cancellation fee, distance.
package billing

import (
	"errors"
	"math"
	"time"
)

var ErrTooLate = errors.New("too late to cancel")

// DeliveryBand charges Cents for distances up to and including MaxKm; a zero MaxKm is the open-ended last band.
type DeliveryBand struct {
	MaxKm float64
	Cents int
}

var DefaultDeliveryBands = []DeliveryBand{{7, 0}, {12, 350}, {20, 700}, {0, 1200}}

func DeliveryFee(bands []DeliveryBand, km float64) int {
	for _, b := range bands {
		if b.MaxKm == 0 || km <= b.MaxKm {
			return b.Cents
		}
	}
	return 0
}

// CancellationTier applies Percent of the total while time to delivery is strictly greater than MinLead.
type CancellationTier struct {
	MinLead time.Duration
	Percent int
}

type CancellationPolicy struct {
	FreeLead   time.Duration
	Tiers      []CancellationTier
	ModifyLead time.Duration
}

var DefaultCancellationPolicy = CancellationPolicy{
	FreeLead:   24 * time.Hour,
	ModifyLead: 24 * time.Hour,
	Tiers: []CancellationTier{
		{MinLead: 6 * time.Hour, Percent: 10},
		{MinLead: 3 * time.Hour, Percent: 50},
		{MinLead: 15 * time.Minute, Percent: 100},
	},
}

// CancellationFee returns the fee in cents for cancelling at now; tiers must be ordered by descending MinLead.
func CancellationFee(p CancellationPolicy, now, deliveryAt time.Time, totalCents int) (int, error) {
	lead := deliveryAt.Sub(now)
	if lead > p.FreeLead {
		return 0, nil
	}
	for _, t := range p.Tiers {
		if lead > t.MinLead {
			return (totalCents*t.Percent + 50) / 100, nil
		}
	}
	return 0, ErrTooLate
}

func CanModify(p CancellationPolicy, now, deliveryAt time.Time) bool {
	return deliveryAt.Sub(now) > p.ModifyLead
}

type Point struct{ Lat, Lng float64 }

func DistanceKm(a, b Point) float64 {
	const earthKm = 6371.0
	rad := math.Pi / 180
	dLat, dLng := (b.Lat-a.Lat)*rad, (b.Lng-a.Lng)*rad
	h := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(a.Lat*rad)*math.Cos(b.Lat*rad)*math.Sin(dLng/2)*math.Sin(dLng/2)
	return 2 * earthKm * math.Asin(math.Sqrt(h))
}
