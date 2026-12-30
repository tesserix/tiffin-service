package marketing

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/credentials"
)

type transport func(*http.Request) (*http.Response, error)

func (fn transport) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }

func TestProviderBoundaries(t *testing.T) {
	s := &Service{Config: Config{Page: "123", Graph: "v25.0", PageToken: "fixture", Enabled: true}}
	if s.destination("whatsapp") != "" || s.destination("facebook") != "123" {
		t.Fatal("unexpected destination")
	}
	s.client = &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != "https://graph.facebook.com/v25.0/123/feed" || r.Method != "POST" ||
			r.Header.Get("Authorization") != "Bearer fixture" || r.FormValue("message") != "Lunch" {
			t.Fatal("wrong request")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"id":"123_45"}`))}, nil
	})}
	if got, err := s.publish(context.Background(), delivery{Channel: "facebook", Copy: "Lunch"}); err != nil || got != "123_45" {
		t.Fatal(got, err)
	}
}

func TestDraftKeepsReviewConcernsAndRejectsUntrustedLinks(t *testing.T) {
	s := &Service{Config: Config{Worker: "https://worker.internal", WorkerToken: "fixture"}}
	s.client = &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/v1/draft" || r.Header.Get("Authorization") != "Bearer fixture" {
			t.Fatal("wrong agent")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"copy":"Order lunch","review":"Confirm serving date"}`))}, nil
	})}
	d, err := s.Draft(context.Background(), Input{Brief: "Lunch", Channel: "facebook"}, nil)
	if err != nil || d.Review != "Confirm serving date" || validCopy("facebook", "https://mothersden.fe3dr.com.other.test/") {
		t.Fatal(d, err)
	}
}

func TestOnlyBrandDestination(t *testing.T) {
	for _, text := range []string{"Order at otherbrand.example", "www.example.test", "https://mothersden.fe3dr.com/https://elsewhere.com", "mailto:contact@example.org"} {
		if validCopy("facebook", text) {
			t.Fatal(text)
		}
	}
	if !validCopy("whatsapp", "View our menu\nhttps://mothersden.fe3dr.com/") {
		t.Fatal("brand link rejected")
	}
}

func TestReviewerMustReturnSubmittedCaption(t *testing.T) {
	c := Config{Worker: "https://worker.internal", WorkerToken: "fixture"}
	c.client = &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), `"caption":"Original"`) {
			t.Fatal("missing submitted caption")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"copy":"Rewrite","review":"Fine"}`))}, nil
	})}
	if _, err := c.Draft(t.Context(), Input{Channel: "whatsapp", Brief: "Family meal", Copy: "Original"}, nil); err == nil {
		t.Fatal("silent rewrite accepted")
	}
}

func TestPrivateWorkerBoundaries(t *testing.T) {
	cfg := RuntimeConfig()
	cfg.Worker = privateWorker
	if cfg.agentEnabled() {
		t.Fatal("missing identity")
	}
	if _, err := cfg.Draft(t.Context(), Input{Brief: "Dinner", Channel: "whatsapp", Model: "untrusted"}, nil); err == nil {
		t.Fatal("unexpected model")
	}
	if len(cfg.Routes()) != 0 {
		t.Fatal("routes available before configuration")
	}
}

func TestSoloInvocation(t *testing.T) {
	t.Setenv("MARKETING_MODELS", "vertex-chat,unknown")
	t.Setenv("MARKETING_MAX_DRAFT_AUD_CENTS", "50")
	cfg := RuntimeConfig()
	cfg.Worker, cfg.soloID, cfg.soloSecret = privateWorker, "fixture", "private"
	cfg.Identity = credentials.NewStaticCredentialsProvider("test", "test", "")
	if routes := cfg.Routes(); len(routes) != 1 || routes[0] != "vertex-chat" {
		t.Fatal(routes)
	}
	calls := 0
	cfg.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		calls++
		body, _ := io.ReadAll(r.Body)
		reply := `{"access_token":"ephemeral","token_type":"Bearer"}`
		if calls == 1 {
			user, pass, ok := r.BasicAuth()
			if !ok || user != "fixture" || pass != "private" || r.URL.String() != tokenEndpoint {
				t.Fatal("unexpected token request")
			}
		} else {
			if r.URL.String() != privateWorker || !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 ") ||
				!strings.Contains(string(body), `"token":"ephemeral"`) || strings.Contains(string(body), "private") {
				t.Fatal("invalid invocation")
			}
			reply = `{"copy":"Dinner","review":"Check menu","held":true}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(reply))}, nil
	})
	in := Input{Channel: "whatsapp", Brief: "Dinner", Model: "bedrock-chat"}
	if _, err := cfg.Draft(t.Context(), in, nil); err == nil || calls != 0 {
		t.Fatal("unapproved route")
	}
	in.Model = "vertex-chat"
	if d, err := cfg.Draft(t.Context(), in, nil); err != nil || !d.Held || calls != 2 {
		t.Fatal(d, err, calls)
	}
}
