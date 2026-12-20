package delivery_test

import (
	"math/rand"
	"testing"

	"github.com/tesserix/tiffin-service/api/internal/billing"
	"github.com/tesserix/tiffin-service/api/internal/delivery"
)

var depot = billing.Point{Lat: -37.8136, Lng: 144.9631}

// eastKm places a point km east of the depot (1 degree of longitude is about 88 km at this latitude).
func eastKm(km float64) billing.Point {
	return billing.Point{Lat: depot.Lat, Lng: depot.Lng + km/88.0}
}

func stop(id string, p billing.Point) delivery.StopInput {
	return delivery.StopInput{ID: id, Point: p, Located: true}
}

func ids(p []delivery.Planned) []string {
	out := make([]string, len(p))
	for i, s := range p {
		out[i] = s.ID
	}
	return out
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestPlanOrdersNearestFirstAlongALine(t *testing.T) {
	t.Parallel()
	got := delivery.Plan(depot, []delivery.StopInput{stop("far", eastKm(9)), stop("near", eastKm(2)), stop("mid", eastKm(5))})
	if want := []string{"near", "mid", "far"}; !equal(ids(got), want) {
		t.Fatalf("order = %v, want %v", ids(got), want)
	}
	if got[0].LegKm < 1.9 || got[0].LegKm > 2.1 || got[2].CumKm < 8.9 || got[2].CumKm > 9.1 {
		t.Fatalf("distances = %+v", got)
	}
}

func TestPlanHandlesEmptyAndSingle(t *testing.T) {
	t.Parallel()
	if got := delivery.Plan(depot, nil); len(got) != 0 {
		t.Fatalf("empty plan = %v", got)
	}
	got := delivery.Plan(depot, []delivery.StopInput{stop("only", eastKm(3))})
	if len(got) != 1 || got[0].Seq != 1 {
		t.Fatalf("single = %+v", got)
	}
}

func TestPlanIsDeterministicOnTies(t *testing.T) {
	t.Parallel()
	same := eastKm(4)
	a := delivery.Plan(depot, []delivery.StopInput{stop("b", same), stop("a", same), stop("c", same)})
	b := delivery.Plan(depot, []delivery.StopInput{stop("c", same), stop("b", same), stop("a", same)})
	if !equal(ids(a), ids(b)) || ids(a)[0] != "a" {
		t.Fatalf("ties must break by id: %v vs %v", ids(a), ids(b))
	}
}

func TestStopsWithoutALocationGoLastWithNoDistance(t *testing.T) {
	t.Parallel()
	got := delivery.Plan(depot, []delivery.StopInput{{ID: "zz"}, stop("near", eastKm(1)), {ID: "aa"}})
	if want := []string{"near", "aa", "zz"}; !equal(ids(got), want) {
		t.Fatalf("order = %v, want %v", ids(got), want)
	}
	if got[1].LegKm != 0 || got[1].Located {
		t.Fatalf("unlocated stop = %+v", got[1])
	}
	if got[2].CumKm != got[0].CumKm {
		t.Fatalf("unlocated stops add no distance: %+v", got)
	}
}

func total(order []delivery.Planned) float64 {
	if len(order) == 0 {
		return 0
	}
	return order[len(order)-1].CumKm
}

func randomStops(r *rand.Rand, n int) []delivery.StopInput {
	out := make([]delivery.StopInput, n)
	for i := range out {
		p := billing.Point{Lat: depot.Lat + (r.Float64()-0.5)*0.3, Lng: depot.Lng + (r.Float64()-0.5)*0.3}
		out[i] = stop(string(rune('A'+i)), p)
	}
	return out
}

func bruteForce(stops []delivery.StopInput) float64 {
	best := 1e18
	used := make([]bool, len(stops))
	var rec func(at billing.Point, count int, dist float64)
	rec = func(at billing.Point, count int, dist float64) {
		if dist >= best {
			return
		}
		if count == len(stops) {
			best = dist
			return
		}
		for i, s := range stops {
			if used[i] {
				continue
			}
			used[i] = true
			rec(s.Point, count+1, dist+billing.DistanceKm(at, s.Point))
			used[i] = false
		}
	}
	rec(depot, 0, 0)
	return best
}

func TestSmallRunsAreExactlyOptimal(t *testing.T) {
	t.Parallel()
	r := rand.New(rand.NewSource(7))
	for trial := 0; trial < 60; trial++ {
		n := 2 + r.Intn(7) // 2..8
		stops := randomStops(r, n)
		got := total(delivery.Plan(depot, stops))
		want := bruteForce(stops)
		if got > want+1e-6 {
			t.Fatalf("trial %d (n=%d): plan %.3f km, optimal %.3f km", trial, n, got, want)
		}
	}
}

func nearestNeighbour(stops []delivery.StopInput) float64 {
	left := append([]delivery.StopInput(nil), stops...)
	at, sum := depot, 0.0
	for len(left) > 0 {
		bi, bd := 0, 1e18
		for i, s := range left {
			if d := billing.DistanceKm(at, s.Point); d < bd {
				bi, bd = i, d
			}
		}
		sum += bd
		at = left[bi].Point
		left = append(left[:bi], left[bi+1:]...)
	}
	return sum
}

func TestLargeRunsAreNeverWorseThanNearestNeighbour(t *testing.T) {
	t.Parallel()
	r := rand.New(rand.NewSource(11))
	for trial := 0; trial < 40; trial++ {
		stops := randomStops(r, 10+r.Intn(20))
		if got, base := total(delivery.Plan(depot, stops)), nearestNeighbour(stops); got > base+1e-6 {
			t.Fatalf("trial %d: plan %.3f km worse than nearest-neighbour %.3f km", trial, got, base)
		}
	}
}

func TestPlanVisitsEveryStopOnce(t *testing.T) {
	t.Parallel()
	r := rand.New(rand.NewSource(3))
	stops := randomStops(r, 25)
	seen := map[string]int{}
	for _, p := range delivery.Plan(depot, stops) {
		seen[p.ID]++
	}
	if len(seen) != 25 {
		t.Fatalf("visited %d distinct stops, want 25", len(seen))
	}
	for id, n := range seen {
		if n != 1 {
			t.Fatalf("%s visited %d times", id, n)
		}
	}
}
