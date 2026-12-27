package customers

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"

	"github.com/tesserix/tiffin-service/api/internal/billing"
)

type locationTransport func(*http.Request) (*http.Response, error)

func (f locationTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestAmazonLocation(t *testing.T) {
	const result = `{"ResultItems":[{"PlaceId":"example","PlaceType":"PointAddress","Title":"test","Position":[145.123,-37.8],"Address":{"Country":{"Code2":"AU","Code3":"AUS"},"AddressNumber":"12","Street":"Example Street","Locality":"Box Hill","PostalCode":"3128"}}]}`
	body := result
	calls := 0
	client := &http.Client{Transport: locationTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		raw, _ := io.ReadAll(req.Body)
		if strings.Contains(req.URL.Host, "places.geo") {
			if !strings.Contains(string(raw), "AUS") || (strings.Contains(req.URL.Path, "geocode") && !strings.Contains(string(raw), "Storage")) {
				t.Fatal("expected Australian storage-mode geocoding")
			}
		} else if !strings.Contains(req.URL.Host, "routes.geo") || !strings.Contains(string(raw), "[145.123,-37.8]") {
			t.Fatal("wrong route coordinates")
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	loc := NewLocation(aws.Config{Region: "ap-south-1", Credentials: credentials.NewStaticCredentialsProvider("fixture", "fixture", ""), HTTPClient: client})
	ctx := context.Background()
	for _, line := range []string{"14 Example St", "12 Wrong Street"} {
		if _, err := loc.Locate(ctx, line, "Box Hill", "3128"); !errors.Is(err, ErrUnserviceable) {
			t.Fatal("accepted a mismatched street or number")
		}
	}
	if _, err := loc.Locate(ctx, "12 Example St", "Box Hill", "3129"); !errors.Is(err, ErrUnserviceable) {
		t.Fatal("accepted the wrong postcode")
	}
	to, err := loc.Locate(ctx, "Unit 3, 12 Example St", "Box Hill", "3128")
	if err != nil {
		t.Fatal(err)
	}
	body = strings.ReplaceAll(strings.ReplaceAll(result, "AUS", "NZL"), "AU", "NZ")
	if choices, err := loc.Suggest(ctx, "12 Example", to); err != nil || len(choices) != 0 {
		t.Fatal("non-Australian suggestion")
	}
	body = result
	if choices, err := loc.Suggest(ctx, "3/12 Example", to); err != nil || len(choices) != 1 || choices[0].Line1 != "3/12 Example Street" {
		t.Fatal("missing Australian unit suggestion")
	}
	body = `{"Routes":[{"Summary":{"Distance":5001,"Duration":600}}]}`
	from := billing.Point{Lat: -37.84, Lng: 145.12}
	for range 2 {
		if km, err := loc.DriveKm(ctx, from, to); err != nil || km != 5.001 {
			t.Fatalf("incorrect road distance %v, %v", km, err)
		}
	}
	if calls != 7 {
		t.Fatalf("expected one route lookup, %d total calls", calls)
	}
	body = strings.ReplaceAll(strings.ReplaceAll(result, "AUS", "NZL"), "AU", "NZ")
	if choices, err := loc.Suggest(ctx, "12 Example", to); err != nil || len(choices) != 0 {
		t.Fatal("non-Australian suggestion")
	}
	body = result
	if choices, err := loc.Suggest(ctx, "3/12 Example", to); err != nil || len(choices) != 1 || choices[0].Line1 != "3/12 Example Street" {
		t.Fatal("missing Australian unit suggestion")
	}
	body = `{"Routes":[]}`
	if _, err := loc.DriveKm(ctx, to, from); err == nil {
		t.Fatal("missing route must not give free delivery")
	}
}
