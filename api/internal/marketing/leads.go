package marketing

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"sort"
	"strings"

	"github.com/tesserix/tiffin-service/api/internal/billing"
)

// A fixed regional query keeps kitchen coordinates and owner inputs off the wire.
const localListings = `[out:json][timeout:12][bbox:-37.98,144.55,-37.65,144.96];
(
 nwr["office"~"^(company|coworking)$"]["name"];
 nwr["amenity"~"^(community_centre|coworking_space|events_venue|conference_centre|college|university)$"]["name"];
);
out tags center;`

type Lead struct {
	Name    string  `json:"name"`
	Source  string  `json:"source"`
	Segment string  `json:"segment"`
	Reason  string  `json:"reason"`
	Km      float64 `json:"km"`
}

type location struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

type listing struct {
	location
	Center *location
	Type   string
	ID     int64
	Tags   struct{ Name, Office, Amenity string }
}

func (l listing) opportunity() (string, string) {
	switch l.Tags.Amenity {
	case "college", "university":
		return "Campuses", "Individual meals for busy study days"
	case "community_centre":
		return "Community centres", "Group meals for community activities"
	case "events_venue", "conference_centre":
		return "Venues", "Meal options for local events"
	case "coworking_space":
		return "Coworking", "Meals for one or two after work"
	}
	switch l.Tags.Office {
	case "coworking":
		return "Coworking", "Meals for one or two after work"
	case "company":
		return "Offices", "Individual work lunches or weeknight dinners for two"
	}
	return "", ""
}

func (c Config) Leads(ctx context.Context, kitchen billing.Point, radius float64) ([]Lead, error) {
	body := strings.NewReader(url.Values{"data": {localListings}}.Encode())
	data, err := c.request(ctx, "https://overpass-api.de/api/interpreter", "", "application/x-www-form-urlencoded", body, 4<<20)
	var result struct {
		Elements []listing
		Remark   string
	}
	if err != nil || json.Unmarshal(data, &result) != nil || result.Elements == nil || result.Remark != "" {
		return nil, ErrOffline
	}
	found := []Lead{}
	for _, row := range result.Elements {
		name := strings.Join(strings.Fields(row.Tags.Name), " ")
		segment, reason := row.opportunity()
		if segment == "" || name == "" || len(name) > 160 || row.ID <= 0 ||
			(row.Type != "node" && row.Type != "way" && row.Type != "relation") {
			continue
		}
		point := row.location
		if row.Center != nil {
			point = *row.Center
		}
		km := billing.DistanceKm(kitchen, billing.Point{Lat: point.Lat, Lng: point.Lon})
		if km > radius || point.Lat == 0 || point.Lon == 0 {
			continue
		}
		source := fmt.Sprintf("https://www.openstreetmap.org/%s/%d", row.Type, row.ID)
		found = append(found, Lead{name, source, segment, reason, math.Round(km*10) / 10})
	}
	sort.SliceStable(found, func(i, j int) bool { return found[i].Km < found[j].Km })
	seen := map[string]bool{}
	leads := []Lead{}
	for _, item := range found {
		key := strings.ToLower(item.Name)
		if !seen[key] {
			seen[key] = true
			leads = append(leads, item)
			if len(leads) == 30 {
				break
			}
		}
	}
	return leads, nil
}
