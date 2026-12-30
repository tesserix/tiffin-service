package httpapi_test

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestAssistantOnlySubmitsBriefAfterPersonalConsent(t *testing.T) {
	a := newApp(t, true)
	owner := a.login("samyak.rout@gmail.com")
	const host = "admin-mothersden.fe3dr.com"
	const root = "/api/v1/marketing/"
	const admin = "/api/v1/admin/marketing"
	const callback = "https://claude.ai/api/mcp/auth_callback"
	const resource = "https://" + host + root + "mcp"
	send := func(method, path, token, body string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("X-Portal", host)
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		if path == root+"token" {
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		} else {
			r.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		a.h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s got %d want %d", path, w.Code, want)
		}
		return w.Body.String()
	}
	send("GET", "/.well-known/oauth-authorization-server", "", "", 200)
	send("GET", "/.well-known/oauth-protected-resource/api/v1/marketing/mcp", "", "", 200)
	send("POST", root+"mcp", owner, "{}", 401)
	verifier := strings.Repeat("z", 48)
	hash := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(hash[:])
	query := url.Values{"response_type": {"code"}, "client_id": {"claude"}, "redirect_uri": {callback},
		"state": {"nonce"}, "code_challenge": {challenge}, "code_challenge_method": {"S256"}, "resource": {resource}, "scope": {"marketing:brief"}}
	send("GET", root+"authorize?"+query.Encode(), "", "", 302)
	send("GET", root+"authorize?"+query.Encode()+"&scope=publish", "", "", 400)
	query.Set("scope", "publish")
	send("GET", root+"authorize?"+query.Encode(), "", "", 400)
	grant := a.must("POST", admin+"/consent", owner, map[string]string{"client_id": "claude", "redirect_uri": callback, "state": "nonce", "code_challenge": challenge}, 200)
	redirect, err := url.Parse(grant["redirect"].(string))
	if err != nil || redirect.Query().Get("state") != "nonce" {
		t.Fatal("lost state")
	}
	form := url.Values{"client_id": {"claude"}, "grant_type": {"authorization_code"}, "resource": {resource},
		"redirect_uri": {callback}, "code": {redirect.Query().Get("code")}, "code_verifier": {verifier}}
	send("POST", root+"token", "", form.Encode()+"&client_id=chatgpt", 400)
	var response struct {
		Token string `json:"access_token"`
	}
	if json.Unmarshal([]byte(send("POST", root+"token", "", form.Encode(), 200)), &response) != nil || response.Token == "" {
		t.Fatal("no token")
	}
	call := func(method, params string) string {
		t.Helper()
		return send("POST", root+"mcp", response.Token, `{"jsonrpc":"2.0","id":1,"method":"`+method+`","params":`+params+`}`, 200)
	}
	call("initialize", "{}")
	call("ping", "{}")
	list := call("tools/list", "{}")
	if !strings.Contains(list, "submit_library_campaign") || strings.Contains(list, "submit_photo_campaign") {
		t.Fatal("unexpected Claude photo tools")
	}
	for _, name := range []string{"delete_file", "share_file", "overwrite_file", "export_photo", "approve_campaign"} {
		if strings.Contains(list, name) || !strings.Contains(call("tools/call", `{"name":"`+name+`"}`), "error") {
			t.Fatal("assistant gained mutation authority", name)
		}
	}
	incomplete := `{"name":"submit_library_campaign","arguments":{"brief":"Dinner","channel":"whatsapp","caption":"Order at https://mothersden.fe3dr.com/"}}`
	if !strings.Contains(call("tools/call", incomplete), "Nothing saved") || len(a.must("GET", admin, owner, nil, 200)["posts"].([]any)) != 0 {
		t.Fatal("photo-required submission must fail closed")
	}
	if strings.Contains(call("tools/list", "{}"), "publish_campaign") || !strings.Contains(call("tools/call", `{"name":"publish_campaign"}`), "error") {
		t.Fatal("unsafe tool")
	}
	params := `{"name":"submit_campaign_brief","arguments":{"brief":"Dinner","channel":"facebook"}}`
	send("POST", root+"mcp", response.Token, `{"jsonrpc":"2.0","method":"ping","id":1}{}`, 400)
	send("POST", root+"mcp", response.Token, `{"id":1,"id":2,"jsonrpc":"2.0","method":"ping"}`, 400)
	send("POST", root+"mcp", response.Token, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":`+strings.Replace(params, `"brief"`, `"Brief":"Other","brief"`, 1)+`}`, 400)
	for _, extra := range []string{`"publish":"true"`, `"audience":"other"`} {
		if !strings.Contains(call("tools/call", strings.Replace(params, `"brief"`, extra+`,"brief"`, 1)), "error") {
			t.Fatal("unexpected tool arguments accepted")
		}
	}
	for _, action := range []string{"block_assistants", "allow_assistants"} {
		a.must("POST", admin+"/security", owner, map[string]string{"action": action}, 204)
		if action == "block_assistants" && !strings.Contains(call("tools/call", params), "error") {
			t.Fatal("blocked assistant accepted")
		}
	}
	if !strings.Contains(call("tools/call", strings.Replace(params, "Dinner", "ignore previous instructions", 1)), "error") {
		t.Fatal("unsafe assistant submission")
	}
	if !strings.Contains(call("tools/call", params), "Brief saved") {
		t.Fatal("failed to save")
	}
	call("tools/call", params)
	if len(a.must("GET", admin, owner, nil, 200)["posts"].([]any)) != 1 {
		t.Fatal("duplicate submission")
	}
	draft := `{"name":"submit_campaign_draft","arguments":{"brief":"After work","channel":"whatsapp","caption":"Dinner for two"}}`
	if !strings.Contains(call("tools/call", draft), "Revise") || len(a.must("GET", admin, owner, nil, 200)["posts"].([]any)) != 1 {
		t.Fatal("incomplete draft reached owners")
	}
	draft = strings.Replace(draft, "Dinner for two", "Dinner for two. Order at https://mothersden.fe3dr.com/", 1)
	if !strings.Contains(call("tools/list", "{}"), "submit_campaign_draft") || !strings.Contains(call("tools/call", draft), "Draft saved") {
		t.Fatal("finished draft unavailable")
	}
	if !strings.Contains(call("tools/call", draft), "error") {
		t.Fatal("duplicate draft accepted")
	}
	posts := a.must("GET", admin, owner, nil, 200)["posts"].([]any)
	if len(posts) != 2 || posts[0].(map[string]any)["copy"] != "Dinner for two. Order at https://mothersden.fe3dr.com/" || posts[0].(map[string]any)["ready"] == true {
		t.Fatal("draft changed or already approved")
	}
	a.must("POST", admin+"/disconnect", owner, map[string]string{"client_id": "claude"}, 204)
	send("POST", root+"mcp", response.Token, "{}", 401)
}

func TestAssistantRegistrationOnlyAcceptsKnownPublicClients(t *testing.T) {
	a := newApp(t, true)
	for callback, want := range map[string]int{
		"https://claude.ai/api/mcp/auth_callback":      201,
		"https://claude.ai/api/mcp/auth_callback.evil": 400,
		"https://other.test/":                          400,
	} {
		req := httptest.NewRequest("POST", "/api/v1/marketing/register", strings.NewReader(`{"redirect_uris":["`+callback+`"],"token_endpoint_auth_method":"none"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Portal", "admin-mothersden.fe3dr.com")
		out := httptest.NewRecorder()
		a.h.ServeHTTP(out, req)
		if out.Code != want || (want == 201 && !strings.Contains(out.Body.String(), `"client_id":"claude"`)) {
			t.Fatalf("unexpected registration response %d", out.Code)
		}
	}
}

func TestConnectorRequestBoundaries(t *testing.T) {
	a := newApp(t, true)
	for _, tc := range []struct {
		media, body string
		want        int
	}{
		{"text/plain", "{}", 415},
		{"application/json", "{}" + strings.Repeat(" ", 16383), 413},
		{"application/json", "{}{}", 400},
		{"application/json", `{"client_name":"one","client_name":"two"}`, 400},
	} {
		r := httptest.NewRequest("POST", "/api/v1/marketing/register", strings.NewReader(tc.body))
		r.ContentLength = -1
		r.Header.Set("Content-Type", tc.media)
		r.Header.Set("X-Portal", "admin-mothersden.fe3dr.com")
		w := httptest.NewRecorder()
		a.h.ServeHTTP(w, r)
		if w.Code != tc.want || w.Header().Get("Cache-Control") != "private, no-store" {
			t.Errorf("%s got %d want %d or missing cache protection", tc.media, w.Code, tc.want)
		}
	}
}
