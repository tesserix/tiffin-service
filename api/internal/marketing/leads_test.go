package marketing

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/tesserix/tiffin-service/api/internal/billing"
)

func TestLocalProspects(t *testing.T) {
	cfg := RuntimeConfig()
	cfg.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "overpass-api.de" || strings.Contains(r.FormValue("data"), "-37.81234") {
			t.Fatal("unexpected provider or kitchen location shared")
		}
		body := `{"elements":[
			{"type":"way","id":4,"center":{"lat":-37.85,"lon":144.9},"tags":{"name":"Local Hub","amenity":"community_centre","phone":"private"}},
			{"type":"node","id":5,"lat":-37.814,"lon":144.9,"tags":{"name":"Team Space","office":"coworking","email":"private"}},
			{"type":"node","id":6,"lat":-37.814,"lon":144.9,"tags":{"name":"Team Space","office":"coworking"}},
			{"type":"node","id":7,"lat":-38.1,"lon":144.9,"tags":{"name":"Too far","office":"company"}},
			{"type":"node","id":8,"lat":-37.814,"lon":144.9,"tags":{"name":"Unrelated","amenity":"school"}}
		]}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	got, err := cfg.Leads(context.Background(), billing.Point{Lat: -37.81234, Lng: 144.9}, 10)
	if err != nil || len(got) != 2 || got[0].Name != "Team Space" || got[1].Source != "https://www.openstreetmap.org/way/4" {
		t.Fatal(got, err)
	}
	raw, _ := json.Marshal(got)
	if strings.Contains(string(raw), "private") {
		t.Fatal("personal contact included")
	}
}
