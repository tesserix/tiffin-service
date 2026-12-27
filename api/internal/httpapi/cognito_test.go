package httpapi

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tesserix/tiffin-service/api/internal/auth"
)

func TestCognitoLogin(t *testing.T) {
	r := New(Deps{CognitoID: "test-client", Now: time.Now, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	call := func(method, path, portal string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("X-Portal", portal)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	const host = "mothersden.fe3dr.com"
	if got := call("POST", "/api/v1/auth/dev", host).Code; got != 404 {
		t.Fatalf("dev login returned %d", got)
	}
	if got := call("GET", "/api/v1/auth/google", "evil.example").Code; got != 400 {
		t.Fatalf("unknown portal returned %d", got)
	}
	w := call("GET", "/api/v1/auth/google?next=//evil.example", host)
	u, err := url.Parse(w.Header().Get("Location"))
	if err != nil || u.Scheme != "https" || u.Host != "login.fe3dr.com" || u.Path != "/oauth2/authorize" {
		t.Fatal("wrong authorization endpoint")
	}
	q := u.Query()
	if q.Get("identity_provider") != "Google" || q.Get("redirect_uri") != "https://"+host+"/api/v1/auth/callback" ||
		q.Get("client_id") != "test-client" || q.Get("state") == "" || q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" {
		t.Fatal("missing Google, callback or PKCE binding")
	}
	cookies := w.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].Secure || !cookies[0].HttpOnly || cookies[0].Domain != "" || cookies[0].SameSite != http.SameSiteLaxMode {
		t.Fatal("flow cookie must be private to this host")
	}
	invite := call("GET", "/api/v1/auth/google?ref=md-1234-5678&next=/rewards", host)
	if !strings.HasSuffix(invite.Result().Cookies()[0].Value, "./rewards.MD-1234-5678") || strings.Contains(invite.Header().Get("Location"), "1234-5678") {
		t.Fatal("keep referral attribution inside the private flow cookie")
	}
	if got := call("GET", "/api/v1/auth/google?ref=bad", host).Header().Get("Location"); got != "/login?error=referral" {
		t.Fatal("malformed invite must allow correction before creating the account")
	}
	if got := call("GET", "/api/v1/auth/callback?code=x&state=bad", host).Header().Get("Location"); got != "/login?error=google" {
		t.Fatalf("unexpected callback redirect %q", got)
	}
}

func TestVerifiedGoogleProfile(t *testing.T) {
	for _, raw := range []string{
		`{"email":"owner@example.test","email_verified":false,"sub":"1"}`,
		`{"email":"owner@example.test","sub":"1"}`,
		`{"email_verified":true,"sub":"1"}`,
	} {
		if _, err := verifiedProfile([]byte(raw)); err == nil {
			t.Fatal("accepted unverified or missing email")
		}
	}
	p, err := verifiedProfile([]byte(`{"email":"owner@example.test","sub":"1","email_verified":true}`))
	if err != nil || p.Email != "owner@example.test" {
		t.Fatal("verified Google profile rejected")
	}
}

func TestProductionPortalBoundaries(t *testing.T) {
	r := New(Deps{CognitoID: "test-client", OriginKey: "edge", Now: time.Now, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	for _, tc := range []struct {
		method, path, key, origin string
		want                      int
	}{
		{"GET", "/auth/google", "", "", 403},
		{"POST", "/auth/logout", "edge", "https://other.fe3dr.com", 403},
		{"POST", "/auth/logout", "edge", "https://" + customerHost, 204},
		{"GET", "/admin/items", "edge", "", 403},
		{"GET", "/me", "edge", "", 401},
	} {
		req := httptest.NewRequest(tc.method, "/api/v1"+tc.path, nil)
		req.Header.Set("X-Portal", customerHost)
		req.Header.Set("X-Origin-Key", tc.key)
		req.Header.Set("X-Mothersden", "1")
		req.Header.Set("Origin", tc.origin)
		req.Header.Set("Authorization", "Bearer ignored")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != tc.want {
			t.Errorf("%s %s returned %d, want %d", tc.method, tc.path, w.Code, tc.want)
		}
		if tc.path == "/me" && w.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatal("personal responses must never be cached")
		}
	}
}

func TestPortalDestinations(t *testing.T) {
	for _, path := range []string{"//evil.example", "/admin", "/chat?date=bad", "/checkout/../admin"} {
		if destination(customerHost, path) != "/" {
			t.Errorf("unexpected return path %q", path)
		}
	}
	if destination(customerHost, "/address") != "/address" || destination(customerHost, "/chat?date=2027-01-02") != "/chat?date=2027-01-02" || destination(vendorHost, "/checkout") != "/admin" {
		t.Fatal("lost chat date or vendor landing")
	}
}

func TestSwitchAccountThroughCognito(t *testing.T) {
	r := New(Deps{CognitoID: "test-client", Now: time.Now, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	for _, host := range []string{customerHost, vendorHost} {
		for _, origin := range []string{"https://" + host, "https://other.fe3dr.com"} {
			req := httptest.NewRequest("POST", "/api/v1/auth/switch", nil)
			req.Header.Set("X-Portal", host)
			req.Header.Set("Origin", origin)
			req.Header.Set("X-Mothersden", "1")
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if origin != "https://"+host {
				if w.Code != 403 || len(w.Result().Cookies()) != 0 {
					t.Fatal("cross-origin request affected sign-in")
				}
				continue
			}
			if w.Code != 200 {
				t.Fatalf("account switch returned %d", w.Code)
			}
			var response struct {
				URL string `json:"url"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			u, err := url.Parse(response.URL)
			if err != nil || u.Scheme != "https" || u.Host != "login.fe3dr.com" || u.Path != "/logout" ||
				u.Query().Get("client_id") != "test-client" || u.Query().Get("logout_uri") != "https://"+host+"/api/v1/auth/google" {
				t.Fatal("unexpected sign-out destination")
			}
			cookies := w.Result().Cookies()
			if len(cookies) != 1 || cookies[0].Name != sessionKey || cookies[0].MaxAge >= 0 {
				t.Fatal("local session not cleared")
			}
		}
	}
}

func TestGoogleProviderRequiresAccountSelection(t *testing.T) {
	r := New(Deps{CognitoID: "test-client", GoogleID: "example.apps.googleusercontent.com", Now: time.Now, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	values := url.Values{
		"client_id":     {"example.apps.googleusercontent.com"},
		"redirect_uri":  {"https://login.fe3dr.com/oauth2/idpresponse"},
		"state":         {"cognito-state"},
		"response_type": {"code"},
		"scope":         {"openid email profile"},
		"nonce":         {"fixture"},
		"login_hint":    {"wrong@example.test"},
	}
	redirect := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", "/api/v1/auth/choose?"+values.Encode(), nil)
		req.Header.Set("X-Portal", customerHost)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	w := redirect()
	u, err := url.Parse(w.Header().Get("Location"))
	if w.Code != 302 || err != nil || u.Scheme != "https" || u.Host != "accounts.google.com" || u.Path != "/o/oauth2/v2/auth" {
		t.Fatal("expected Google sign-in")
	}
	q := u.Query()
	if q.Get("prompt") != "select_account" || q.Get("state") != "cognito-state" || q.Get("nonce") != "fixture" || q.Has("login_hint") {
		t.Fatal("missing picker or incorrect OAuth binding")
	}
	values.Set("redirect_uri", "https://untrusted.example/")
	if redirect().Code != 400 {
		t.Fatal("unexpected callback accepted")
	}
	values.Set("redirect_uri", "https://login.fe3dr.com/oauth2/idpresponse")
	values.Set("client_id", "different")
	if redirect().Code != 400 {
		t.Fatal("wrong Google client accepted")
	}
}

func TestGooglePictureIsOptionalAndRestricted(t *testing.T) {
	const good = "https://lh3.googleusercontent.com/a/photo=s96-c"
	for _, photo := range []string{good, "", "http://lh3.googleusercontent.com/a/photo", good + strings.Repeat("a", 1024),
		"https://lh3.googleusercontent.com.example.test/a", "https://x@lh3.googleusercontent.com/a", "https://lh3.googleusercontent.com:444/a"} {
		raw, _ := json.Marshal(map[string]any{"sub": "one", "email": "one@example.test", "email_verified": true, "picture": photo})
		p, err := verifiedProfile(raw)
		if err != nil || (photo == good && p.Picture != good) || (photo != good && p.Picture != "") {
			t.Fatal("invalid picture handling")
		}
	}
}

func TestNativeLogin(t *testing.T) {
	r := New(Deps{CognitoID: "test-client", GoogleID: "google", Now: time.Now, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	start := func(host string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/api/v1/auth/mobile/start", nil)
		req.Header.Set("X-Portal", host)
		req.Header.Set("X-Mothersden", "1")
		req.Header.Set("Origin", "https://"+host)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	if start(vendorHost).Code != 403 {
		t.Fatal("unexpected login origin")
	}
	w := start(customerHost)
	var flow struct{ URL, State, Verifier string }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &flow) != nil || len(flow.Verifier) < 43 || flow.State == "" || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
		t.Fatal("missing private mobile flow")
	}
	u, err := url.Parse(flow.URL)
	if err != nil || u.Host != "login.fe3dr.com" || u.Query().Get("redirect_uri") != "app.tesserix.tiffin://callback" || u.Query().Get("state") != flow.State || u.Query().Get("code_challenge_method") != "S256" || strings.Contains(flow.URL, flow.Verifier) {
		t.Fatal("incorrect mobile authorization binding")
	}
}

func TestPortalSessionLifetime(t *testing.T) {
	now := time.Unix(1700000000, 0)
	signer, err := auth.NewSigner(strings.Repeat("x", 32), func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{Deps: Deps{Signer: signer}}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/api/v1/auth/callback", nil)
	s.startPortalSession(c, "fixture", "customer@example.test", "", "/")
	cookies := w.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != sessionKey {
		t.Fatal("missing portal session")
	}
	session := cookies[0]
	if session.MaxAge != 43200 || !session.Secure || !session.HttpOnly || session.Domain != "" ||
		session.Path != "/" || session.SameSite != http.SameSiteLaxMode {
		t.Errorf("expected a persistent private 12-hour cookie, got MaxAge=%d", session.MaxAge)
	}
	now = now.Add(12*time.Hour - time.Second)
	if claims, err := signer.Verify(session.Value); err != nil || claims.Sub != "fixture" || claims.Mobile {
		t.Error("portal token expired early or lost its identity")
	}
	now = now.Add(time.Second)
	if _, err := signer.Verify(session.Value); err == nil {
		t.Error("expired session accepted")
	}
}
