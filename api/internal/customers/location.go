package customers

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/geoplaces"
	places "github.com/aws/aws-sdk-go-v2/service/geoplaces/types"
	"github.com/aws/aws-sdk-go-v2/service/georoutes"

	"github.com/tesserix/tiffin-service/api/internal/billing"
)

var ErrLocation = errors.New("delivery lookup unavailable, please try again")

type drive struct {
	km      float64
	expires time.Time
}

type Location struct {
	places *geoplaces.Client
	routes *georoutes.Client
	mu     sync.Mutex
	cache  map[[2]billing.Point]drive
}

func NewLocation(cfg aws.Config) *Location {
	cfg.RetryMaxAttempts = 2
	return &Location{places: geoplaces.NewFromConfig(cfg), routes: georoutes.NewFromConfig(cfg), cache: make(map[[2]billing.Point]drive)}
}

type Suggestion struct {
	Line1    string `json:"line1"`
	Suburb   string `json:"suburb"`
	State    string `json:"state"`
	Postcode string `json:"postcode"`
}

func street(a *places.Address) (Suggestion, bool) {
	if a == nil || a.Country == nil || (aws.ToString(a.Country.Code3) != "AUS" && aws.ToString(a.Country.Code2) != "AU") ||
		a.AddressNumber == nil || a.Street == nil || !auPostcode.MatchString(aws.ToString(a.PostalCode)) {
		return Suggestion{}, false
	}
	s := Suggestion{Line1: *a.AddressNumber + " " + *a.Street, Suburb: aws.ToString(a.Locality), Postcode: *a.PostalCode}
	if a.Region != nil {
		s.State = aws.ToString(a.Region.Code)
	}
	return s, s.Suburb != ""
}

var unit = regexp.MustCompile(`(?i)^(?:(?:unit|apt|apartment|flat|suite|shop)\s*)?[a-z0-9-]+\s*[/,]\s*`)

func (l *Location) Suggest(ctx context.Context, query string, bias billing.Point) ([]Suggestion, error) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	prefix := unit.FindString(query)
	out, err := l.places.Autocomplete(ctx, &geoplaces.AutocompleteInput{
		QueryText: aws.String(strings.TrimPrefix(query, prefix)), MaxResults: aws.Int32(5),
		AdditionalFeatures: []places.AutocompleteAdditionalFeature{"Core"},
		BiasPosition:       []float64{bias.Lng, bias.Lat},
		Filter:             &places.AutocompleteFilter{IncludeCountries: []string{"AUS"}, IncludePlaceTypes: []places.AutocompleteFilterPlaceType{"PointAddress", "InterpolatedAddress"}},
	})
	if err != nil {
		return nil, ErrLocation
	}
	results := []Suggestion{}
	for _, item := range out.ResultItems {
		if s, ok := street(item.Address); ok {
			s.Line1 = prefix + s.Line1
			results = append(results, s)
		}
	}
	return results, nil
}

func (s *Service) Suggest(ctx context.Context, query string) ([]Suggestion, error) {
	query = strings.TrimSpace(query)
	if len(query) < 4 || len(query) > 180 || strings.ContainsAny(query, "\r\n") {
		return nil, ErrInvalid
	}
	cfg, err := s.settings.Get(ctx)
	if err != nil {
		return nil, err
	}
	if loc, ok := s.geo.(*Location); ok {
		return loc.Suggest(ctx, query, cfg.Kitchen)
	}
	return []Suggestion{}, nil
}

func canonical(s string) string {
	words := strings.Fields(strings.ToLower(strings.ReplaceAll(s, ".", "")))
	if len(words) > 0 {
		last := len(words) - 1
		if long := map[string]string{"rd": "road", "st": "street", "ave": "avenue", "ct": "court", "dr": "drive", "pde": "parade", "cres": "crescent", "ln": "lane", "hwy": "highway", "pl": "place", "tce": "terrace"}[words[last]]; long != "" {
			words[last] = long
		}
	}
	return strings.Join(words, " ")
}

func (l *Location) Locate(ctx context.Context, line, suburb, postcode string) (billing.Point, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	line = unit.ReplaceAllString(line, "")
	out, err := l.places.Geocode(ctx, &geoplaces.GeocodeInput{
		QueryText:  aws.String(line + ", " + suburb + " " + postcode + ", Australia"),
		Filter:     &places.GeocodeFilter{IncludeCountries: []string{"AUS"}, IncludePlaceTypes: []places.GeocodeFilterPlaceType{"PointAddress", "InterpolatedAddress"}},
		MaxResults: aws.Int32(5), IntendedUse: "Storage",
	})
	if err != nil {
		return billing.Point{}, ErrLocation
	}
	for _, item := range out.ResultItems {
		a, ok := street(item.Address)
		if !ok || aws.ToBool(item.AddressNumberCorrected) || a.Postcode != postcode || !strings.EqualFold(a.Suburb, suburb) ||
			canonical(a.Line1) != canonical(line) || len(item.Position) != 2 {
			continue
		}
		return billing.Point{Lat: item.Position[1], Lng: item.Position[0]}, nil
	}
	return billing.Point{}, ErrUnserviceable
}

func (l *Location) DriveKm(ctx context.Context, from, to billing.Point) (float64, error) {
	key := [2]billing.Point{from, to}
	l.mu.Lock()
	hit := l.cache[key]
	l.mu.Unlock()
	if time.Now().Before(hit.expires) {
		return hit.km, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	out, err := l.routes.CalculateRoutes(ctx, &georoutes.CalculateRoutesInput{
		Origin: []float64{from.Lng, from.Lat}, Destination: []float64{to.Lng, to.Lat},
		TravelMode: "Car", OptimizeRoutingFor: "ShortestRoute",
	})
	if err != nil {
		return 0, ErrLocation
	}
	if len(out.Routes) == 0 || out.Routes[0].Summary == nil || out.Routes[0].Summary.Distance < 0 {
		return 0, ErrUnserviceable
	}
	km := float64(out.Routes[0].Summary.Distance) / 1000
	if km == 0 && billing.DistanceKm(from, to) > 0.2 {
		return 0, ErrUnserviceable
	}
	l.mu.Lock()
	if len(l.cache) >= 256 {
		clear(l.cache)
	}
	l.cache[key] = drive{km, time.Now().Add(15 * time.Minute)}
	l.mu.Unlock()
	return km, nil
}

var ErrVerifyAddress = errors.New("save your delivery address again to verify the street location")

// Legacy addresses were all assigned one of nine exact postcode centres.
func LegacyPoint(pt billing.Point) bool {
	for _, centre := range devPostcodes {
		if pt == centre {
			return true
		}
	}
	return false
}
