package marketing

import (
	"encoding/base64"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/tesserix/tiffin-service/api/internal/secrets"
	"github.com/tesserix/tiffin-service/api/internal/testdb"
)

func TestWorkspaceConsent(t *testing.T) {
	ctx := t.Context()
	box, err := secrets.NewBox(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if err != nil {
		t.Fatal(err)
	}
	store := secrets.NewStore(testdb.New(t), box)
	cfg := RuntimeConfig()
	const callback = "https://admin-mothersden.fe3dr.com/admin/marketing"
	for _, tc := range []struct {
		provider, target, group, token string
		app                            map[string]string
	}{
		{"drive", "folder", "", "drive-refresh", map[string]string{"client": "test.apps.googleusercontent.com", "secret": "fixture"}},
		{"facebook", "123", "", "page-token", map[string]string{"client": "1234", "secret": "fixture", "version": "v25.0"}},
		{"whatsapp", "456", "group", "business-token", map[string]string{"client": "1234", "secret": "fixture", "version": "v25.0", "config": "999"}},
	} {
		t.Run(tc.provider, func(t *testing.T) {
			if err := SaveConnection(ctx, store, tc.provider+"_app", tc.app); err != nil {
				t.Fatal(err)
			}
			start := func() url.Values {
				t.Helper()
				link, err := StartConsent(ctx, store, "owner", tc.provider, callback, tc.target, tc.group)
				if err != nil {
					t.Fatal(err)
				}
				u, err := url.Parse(link)
				if err != nil || strings.Contains(link, "fixture") || u.Query().Get("state") == "" {
					t.Fatal("unsafe redirect")
				}
				return u.Query()
			}
			q := start()
			state := q.Get("state")
			if err := cfg.FinishConsent(ctx, store, "other", tc.provider, callback, state, "code"); err != ErrInput {
				t.Fatal("another owner could finish")
			}
			allow := false
			cfg.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
				raw := ""
				switch r.URL.Path {
				case "/token", "/v25.0/oauth/access_token":
					if r.Method != "POST" || r.URL.RawQuery != "" || r.PostFormValue("client_secret") != "fixture" {
						t.Fatal("credentials must stay in the token POST")
					}
					if tc.provider == "drive" && base64.RawURLEncoding.EncodeToString(digest(r.PostFormValue("code_verifier"))) != q.Get("code_challenge") {
						t.Fatal("PKCE mismatch")
					}
					raw = `{"access_token":"business-token","refresh_token":"drive-refresh","scope":"https://www.googleapis.com/auth/drive.readonly"}`
				case "/drive/v3/files/folder":
					raw = `{"id":"folder","mimeType":"application/vnd.google-apps.folder","capabilities":{"canListChildren":true}}`
				case "/v25.0/123":
					raw = `{"id":"123","access_token":"page-token"}`
				case "/v25.0/456":
					raw = `{"id":"456","display_phone_number":"fixture"}`
				default:
					t.Fatal("unexpected provider request")
				}
				if r.Method == "GET" && (!allow || r.Header.Get("Authorization") != "Bearer business-token") {
					raw = "{}"
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(raw))}, nil
			})
			finish := func() error { return cfg.FinishConsent(ctx, store, "owner", tc.provider, callback, state, "code") }
			if finish() == nil {
				t.Fatal("inaccessible destination accepted")
			}
			allow = true
			q = start()
			state = q.Get("state")
			if err := finish(); err != nil {
				t.Fatal(err)
			}
			if finish() == nil {
				t.Fatal("replay accepted")
			}
			value, err := store.Get(ctx, "marketing_"+tc.provider)
			if err != nil || !strings.Contains(value, tc.token) {
				t.Fatal("missing provider credential")
			}
			state = start().Get("state")
			if err := DisconnectProvider(ctx, store, tc.provider); err != nil || finish() == nil {
				t.Fatal("disconnect must invalidate pending authorization")
			}
		})
	}
}
