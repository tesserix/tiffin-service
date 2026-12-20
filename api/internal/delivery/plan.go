// Package delivery plans the day's drop-off route from the kitchen and tracks it to fulfilment.
package delivery

import (
	"sort"

	"github.com/tesserix/tiffin-service/api/internal/billing"
)

const exactLimit = 9

type StopInput struct {
	ID      string
	Point   billing.Point
	Located bool
}

type Planned struct {
	ID      string  `json:"id"`
	Seq     int     `json:"seq"`
	Located bool    `json:"located"`
	LegKm   float64 `json:"leg_km"`
	CumKm   float64 `json:"cum_km"`
}

// Plan orders stops to minimise driving from the kitchen (straight-line km, no return leg).
// Up to exactLimit located stops are solved exactly; more use nearest-neighbour then 2-opt.
// Stops with no location go last, by id.
func Plan(kitchen billing.Point, stops []StopInput) []Planned {
	var located, unlocated []StopInput
	for _, s := range stops {
		if s.Located {
			located = append(located, s)
		} else {
			unlocated = append(unlocated, s)
		}
	}
	sort.Slice(located, func(i, j int) bool { return located[i].ID < located[j].ID })
	sort.Slice(unlocated, func(i, j int) bool { return unlocated[i].ID < unlocated[j].ID })

	var order []StopInput
	if len(located) <= exactLimit {
		order = exact(kitchen, located)
	} else {
		order = twoOpt(kitchen, nearest(kitchen, located))
	}

	out := make([]Planned, 0, len(stops))
	at, cum := kitchen, 0.0
	for _, s := range order {
		leg := billing.DistanceKm(at, s.Point)
		cum += leg
		out = append(out, Planned{ID: s.ID, Seq: len(out) + 1, Located: true, LegKm: leg, CumKm: cum})
		at = s.Point
	}
	for _, s := range unlocated {
		out = append(out, Planned{ID: s.ID, Seq: len(out) + 1, CumKm: cum})
	}
	return out
}

func pathKm(kitchen billing.Point, order []StopInput) float64 {
	at, sum := kitchen, 0.0
	for _, s := range order {
		sum += billing.DistanceKm(at, s.Point)
		at = s.Point
	}
	return sum
}

// nearest expects stops sorted by id so equal distances resolve to the lowest id.
func nearest(kitchen billing.Point, stops []StopInput) []StopInput {
	left := append([]StopInput(nil), stops...)
	out := make([]StopInput, 0, len(stops))
	at := kitchen
	for len(left) > 0 {
		bi, bd := 0, billing.DistanceKm(at, left[0].Point)
		for i := 1; i < len(left); i++ {
			if d := billing.DistanceKm(at, left[i].Point); d < bd {
				bi, bd = i, d
			}
		}
		out = append(out, left[bi])
		at = left[bi].Point
		left = append(left[:bi], left[bi+1:]...)
	}
	return out
}

func twoOpt(kitchen billing.Point, order []StopInput) []StopInput {
	best := pathKm(kitchen, order)
	for improved := true; improved; {
		improved = false
		for i := 0; i < len(order); i++ {
			for j := i + 1; j < len(order); j++ {
				reverse(order, i, j)
				if d := pathKm(kitchen, order); d < best-1e-9 {
					best, improved = d, true
				} else {
					reverse(order, i, j)
				}
			}
		}
	}
	return order
}

func reverse(s []StopInput, i, j int) {
	for ; i < j; i, j = i+1, j-1 {
		s[i], s[j] = s[j], s[i]
	}
}

// exact is a branch-and-bound search; stops are id-sorted so ties resolve to the lowest ids first.
func exact(kitchen billing.Point, stops []StopInput) []StopInput {
	if len(stops) < 2 {
		return stops
	}
	best := pathKm(kitchen, nearest(kitchen, stops)) + 1e-9
	var bestOrder []StopInput
	cur := make([]StopInput, 0, len(stops))
	used := make([]bool, len(stops))
	var rec func(at billing.Point, dist float64)
	rec = func(at billing.Point, dist float64) {
		if dist >= best {
			return
		}
		if len(cur) == len(stops) {
			best, bestOrder = dist, append([]StopInput(nil), cur...)
			return
		}
		for i, s := range stops {
			if used[i] {
				continue
			}
			used[i] = true
			cur = append(cur, s)
			rec(s.Point, dist+billing.DistanceKm(at, s.Point))
			cur = cur[:len(cur)-1]
			used[i] = false
		}
	}
	rec(kitchen, 0)
	if bestOrder == nil {
		return nearest(kitchen, stops)
	}
	return bestOrder
}
