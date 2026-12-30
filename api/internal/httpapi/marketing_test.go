package httpapi_test

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMarketingRequiresAuthorAndAnotherCurrentOwner(t *testing.T) {
	a := newApp(t, true)
	owner := a.login("samyak.rout@gmail.com")
	peer := a.login("second@example.test")
	const path = "/api/v1/admin/marketing"
	a.must("GET", path, "", nil, 401)
	a.must("GET", path, peer, nil, 403)
	a.must("GET", path+"/leads", peer, nil, 403)
	a.must("PUT", "/api/v1/admin/team", owner, map[string]any{"email": "second@example.test", "owner": true}, 204)
	third := a.login("third@example.test")
	for _, email := range []string{"third@example.test", "fourth@example.test"} {
		a.must("PUT", "/api/v1/admin/team", owner, map[string]any{"email": email, "owner": true}, 204)
	}
	post := map[string]any{"id": "b1111111-1111-4111-8111-111111111111", "action": "save", "channel": "whatsapp", "brief": "Lunch", "copy": "Our lunch menu is ready."}
	a.must("POST", path, owner, post, 204)
	act := func(user, action string, rev, status int) {
		t.Helper()
		a.must("POST", path, user, map[string]any{"action": action, "id": post["id"], "revision": rev, "comment": "Check wording"}, status)
	}
	act(peer, "approve", 1, 204)
	act(third, "approve", 1, 204)
	act(peer, "handoff", 1, 409)
	act(peer, "changes", 1, 204)
	act(owner, "approve", 1, 204)
	act(owner, "approve", 1, 204)
	act(owner, "handoff", 1, 409)
	act(peer, "comment", 1, 204)
	act(owner, "handoff", 1, 409)
	post["copy"], post["revision"] = "Explore our lunch menu.", 1
	a.must("POST", path, peer, post, 204)
	act(owner, "approve", 1, 409)
	act(peer, "approve", 2, 204)
	act(owner, "handoff", 2, 409)
	act(owner, "approve", 2, 204)
	board := a.must("GET", path, owner, nil, 200)
	row := board["posts"].([]any)[0].(map[string]any)
	if row["ready"] != true || len(row["events"].([]any)) < 4 || row["copy"] != post["copy"] {
		t.Fatal(row)
	}
	act(owner, "publish", 2, 409)
	act(owner, "handoff", 2, 204)
	act(peer, "handoff", 2, 409)
}

func TestMarketingRejectsSpoofedDraftsAndOfflineGeneration(t *testing.T) {
	a := newApp(t, true)
	owner := a.login("samyak.rout@gmail.com")
	const path = "/api/v1/admin/marketing"
	post := map[string]any{"id": "b1111111-1111-4111-8111-111111111111", "action": "save", "channel": "unknown", "brief": "Lunch", "copy": "Order lunch"}
	a.must("POST", path, owner, post, 400)
	post["channel"], post["copy"] = "facebook", "https://untrusted.example/offer"
	a.must("POST", path, owner, post, 400)
	a.must("POST", path+"/draft", owner, map[string]string{"brief": "Lunch", "channel": "whatsapp"}, 503)
	if len(a.must("GET", path, owner, nil, 200)["posts"].([]any)) != 0 {
		t.Fatal("invalid draft was saved")
	}
}

func TestMealInterestsAreExplicitAndRevocable(t *testing.T) {
	a := newApp(t, true)
	owner := a.login("samyak.rout@gmail.com")
	user := a.login("reader@example.test")
	peer := a.login("other@example.test")
	const me = "/api/v1/me/meal-updates"
	const list = "/api/v1/admin/marketing/subscribers"
	a.must("GET", me, "", nil, 401)
	a.must("GET", list, peer, nil, 403)
	a.must("PUT", me, user, map[string]string{"interest": "solo"}, 400)
	a.must("PUT", me, user, map[string]any{"interest": "unknown", "consent": true}, 400)
	for _, topic := range []string{"solo", "two", "student"} {
		a.must("PUT", me, user, map[string]any{"interest": topic, "consent": true, "email": "other@example.test"}, 204)
		if a.must("GET", me, peer, nil, 200)["interest"] != "" {
			t.Fatal("cross-account preference")
		}
		rows := a.must("GET", list, owner, nil, 200)["subscribers"].([]any)
		if len(rows) != 1 || rows[0].(map[string]any)["email"] != "reader@example.test" || rows[0].(map[string]any)["interest"] != topic {
			t.Fatal("invalid subscriber")
		}
	}
	a.must("DELETE", me, user, nil, 204)
	if len(a.must("GET", list, owner, nil, 200)["subscribers"].([]any)) != 0 {
		t.Fatal("withdrawal ignored")
	}
}

func TestMarketingTaskEnvelope(t *testing.T) {
	a := newApp(t, true)
	const path = "/internal/archive"
	a.must("POST", path, "", map[string]string{"job": "marketing-due"}, 403)
	for _, tc := range []struct {
		body string
		want string
	}{
		{`{"job":"marketing-due"}`, `{"jobs":[],"ok":true}`},
		{`{"job":"marketing-send","Item":{"id":"bad","revision":1}}`, `{"ok":false}`},
		{`{"job":"marketing-send","Item":{"id":"b1111111-1111-4111-8111-111111111111","revision":1}}`, `{"ok":true}`},
	} {
		req := httptest.NewRequest("POST", path, strings.NewReader(tc.body))
		req.Header.Set("X-Amzn-Request-Context", "null")
		out := httptest.NewRecorder()
		a.h.ServeHTTP(out, req)
		if out.Body.String() != tc.want {
			t.Fatalf("unexpected task response %s", out.Body.String())
		}
	}
}

func TestMarketingSecretsAreWriteOnlyAndScoped(t *testing.T) {
	a := newApp(t, true)
	owner := a.login("samyak.rout@gmail.com")
	other := a.login("reader@example.test")
	const path = "/api/v1/admin/marketing/connections/"
	const status = "/api/v1/admin/marketing/status"
	const marker = "private-refresh-fixture"
	fields := map[string]string{"folder": "folder-id", "client": "client-id", "secret": "fixture", "refresh": marker}
	a.must("PUT", path+"drive", other, fields, 403)
	a.must("PUT", path+"drive", owner, map[string]string{"folder": "bad/path"}, 400)
	a.must("PUT", path+"other", owner, fields, 400)
	a.must("PUT", "/api/v1/admin/secrets/marketing_drive", owner, map[string]string{"value": "bad"}, 400)
	a.must("PUT", path+"drive", owner, fields, 204)
	a.must("PUT", path+"chatgpt", owner, map[string]string{"callback": "https://untrusted.example/callback"}, 400)
	a.must("PUT", path+"chatgpt", owner, map[string]string{"callback": "https://chatgpt.com/connector/oauth/fixture"}, 204)
	a.must("PUT", path+"facebook", owner, map[string]string{"page": "123", "token": marker, "version": "v25.0"}, 204)
	code, data, raw := a.do("GET", status, owner, nil)
	if code != 200 || data["drive"] != true || data["chatgpt"] != true || data["facebook"] != "" || strings.Contains(raw, marker) {
		t.Fatal("missing connection, exposed token or accidental publishing")
	}
	if strings.Contains(a.logs.String(), marker) {
		t.Fatal("sensitive log")
	}
	a.must("GET", path+"drive", owner, nil, 404)
}

func TestProviderConsentOwnerBoundary(t *testing.T) {
	a := newApp(t, true)
	owner := a.login("samyak.rout@gmail.com")
	other := a.login("reader@example.test")
	const base = "/api/v1/admin/marketing/"
	const path = base + "connections/drive"
	const marker = "fixture-private-value"
	app := map[string]string{"client": "fixture.apps.googleusercontent.com", "secret": marker}
	target := map[string]string{"target": "folder-id"}
	a.must("POST", path+"/start", owner, target, 503)
	a.must("PUT", path+"_app", other, app, 403)
	a.must("PUT", path+"_app", owner, app, 204)
	a.must("POST", path+"/start", other, target, 403)
	a.must("POST", path+"/start", owner, map[string]string{"target": "../bad"}, 400)
	_, data, raw := a.do("POST", path+"/start", owner, target)
	redirect, ok := data["url"].(string)
	if !ok || !strings.HasPrefix(redirect, "https://accounts.google.com/") || strings.Contains(raw, marker) {
		t.Fatal("unexpected consent response")
	}
	a.must("POST", path+"/finish", owner, map[string]string{"state": "wrong", "code": marker}, 400)
	a.must("DELETE", path, other, nil, 403)
	a.must("DELETE", path+"_app", owner, nil, 400)
	a.must("DELETE", path, owner, nil, 204)
	status := a.must("GET", base+"status", owner, nil, 200)
	if status["drive_app"] != true || status["drive"] != false || strings.Contains(a.logs.String(), marker) {
		t.Fatal("disconnect should retain registration without exposing credentials")
	}
}

func TestMarketingEmergencyControls(t *testing.T) {
	a := newApp(t, true)
	owner := a.login("samyak.rout@gmail.com")
	other := a.login("reader@example.test")
	const path = "/api/v1/admin/marketing/security"
	a.must("GET", path, other, nil, 403)
	a.must("POST", path, other, map[string]string{"action": "pause"}, 403)
	a.must("POST", path, owner, map[string]string{"action": "enable_everything"}, 400)
	for _, action := range []string{"pause", "resume", "block_assistants", "allow_assistants", "stop_publishing", "review_only", "revoke_all"} {
		a.must("POST", path, owner, map[string]string{"action": action}, 204)
	}
	info := a.must("GET", path, owner, nil, 200)
	if info["review_only"] != true || info["publishing_off"] != true || info["worker"] != false {
		t.Fatal("wrong control state")
	}
}

func TestWhatsAppReviewGroupIsPrivateAndSeparateFromPublishing(t *testing.T) {
	a := newApp(t, true)
	owner := a.login("samyak.rout@gmail.com")
	customer := a.login("customer@example.test")
	const path = "/api/v1/admin/marketing/review-group"
	const invite = "https://chat.whatsapp.com/ABCDEFGHIJKLMNOPQRSTUV"
	body := map[string]string{"invite": invite + "?mode=gi_t"}
	a.must("GET", path, "", nil, 401)
	a.must("GET", path, customer, nil, 403)
	a.must("PUT", path, customer, body, 403)
	a.must("GET", path, owner, nil, 404)
	for _, bad := range []string{"http://chat.whatsapp.com/ABCDEFGHIJKLMNOPQRSTUV", invite + "/other", invite + "?next=bad", "https://chat.whatsapp.com.other.test/ABCDEFGHIJKLMNOPQRSTUV"} {
		a.must("PUT", path, owner, map[string]string{"invite": bad}, 400)
	}
	a.must("PUT", path, owner, body, 204)
	code, status, raw := a.do("GET", "/api/v1/admin/marketing/status", owner, nil)
	if code != 200 || status["review_group"] != true || strings.Contains(raw, "ABCDEFGHIJKLMNOPQRSTUV") || status["whatsapp_saved"] == true {
		t.Fatal("review invite leaked or changed publishing configuration")
	}
	if a.must("GET", path, owner, nil, 200)["invite"] != invite {
		t.Fatal("expected canonical group link")
	}
}
