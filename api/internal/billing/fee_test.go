package billing

import (
	"errors"
	"testing"
	"time"
)

func TestDeliveryFee(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		km   float64
		want int
	}{
		{"at_kitchen", 0, 0},
		{"inside_free_band", 6.9, 0},
		{"exactly_7_is_free", 7, 0},
		{"just_over_7", 7.01, 350},
		{"exactly_12", 12, 350},
		{"just_over_12", 12.01, 700},
		{"exactly_20", 20, 700},
		{"just_over_20", 20.01, 1200},
		{"far", 80, 1200},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := DeliveryFee(DefaultDeliveryBands, tc.km); got != tc.want {
				t.Fatalf("DeliveryFee(%v) = %d, want %d", tc.km, got, tc.want)
			}
		})
	}
}

func TestCancellationFee(t *testing.T) {
	t.Parallel()
	delivery := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	total := 2000
	cases := []struct {
		name    string
		before  time.Duration
		wantFee int
		wantErr error
	}{
		{"two_days_before_is_free", 48 * time.Hour, 0, nil},
		{"just_over_24h_is_free", 24*time.Hour + time.Minute, 0, nil},
		{"exactly_24h_is_small_fee", 24 * time.Hour, 200, nil},
		{"23h_small_fee", 23 * time.Hour, 200, nil},
		{"12h_small_fee", 12 * time.Hour, 200, nil},
		{"just_over_6h_small_fee", 6*time.Hour + time.Minute, 200, nil},
		{"exactly_6h_is_half", 6 * time.Hour, 1000, nil},
		{"4h_half", 4 * time.Hour, 1000, nil},
		{"just_over_3h_half", 3*time.Hour + time.Minute, 1000, nil},
		{"exactly_3h_is_full", 3 * time.Hour, 2000, nil},
		{"1h_full", time.Hour, 2000, nil},
		{"just_over_15m_is_full", 15*time.Minute + time.Minute, 2000, nil},
		{"exactly_15m_not_cancellable", 15 * time.Minute, 0, ErrTooLate},
		{"14m_not_cancellable", 14 * time.Minute, 0, ErrTooLate},
		{"after_delivery_not_cancellable", -time.Hour, 0, ErrTooLate},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := CancellationFee(DefaultCancellationPolicy, delivery.Add(-tc.before), delivery, total)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if got != tc.wantFee {
				t.Fatalf("fee = %d, want %d", got, tc.wantFee)
			}
		})
	}
}

func TestCancellationFeeRoundsToWholeCents(t *testing.T) {
	t.Parallel()
	delivery := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	got, err := CancellationFee(DefaultCancellationPolicy, delivery.Add(-12*time.Hour), delivery, 1234)
	if err != nil || got != 123 {
		t.Fatalf("fee = %d err = %v, want 123", got, err)
	}
}

func TestCanModify(t *testing.T) {
	t.Parallel()
	delivery := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	if !CanModify(DefaultCancellationPolicy, delivery.Add(-25*time.Hour), delivery) {
		t.Fatal("25h before should be modifiable")
	}
	if CanModify(DefaultCancellationPolicy, delivery.Add(-24*time.Hour), delivery) {
		t.Fatal("exactly 24h before must not be modifiable")
	}
	if CanModify(DefaultCancellationPolicy, delivery.Add(-time.Hour), delivery) {
		t.Fatal("1h before must not be modifiable")
	}
}

func TestDistanceKm(t *testing.T) {
	t.Parallel()
	melb := Point{Lat: -37.8136, Lng: 144.9631}
	syd := Point{Lat: -33.8688, Lng: 151.2093}
	got := DistanceKm(melb, syd)
	if got < 700 || got > 720 {
		t.Fatalf("melbourne-sydney = %.1f km, want ~714", got)
	}
	if d := DistanceKm(melb, melb); d != 0 {
		t.Fatalf("same point = %v, want 0", d)
	}
}
