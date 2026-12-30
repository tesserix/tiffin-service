package httpapi_test

import "testing"

func TestMarketingRequiresEveryCurrentOwnerAndFreshApprovals(t *testing.T) {
	a := newApp(t, true)
	owner := a.login("samyak.rout@gmail.com")
	peer := a.login("second@example.test")
	const path = "/api/v1/admin/marketing"
	a.must("GET", path, "", nil, 401)
	a.must("GET", path, peer, nil, 403)
	a.must("PUT", "/api/v1/admin/team", owner, map[string]any{"email": "second@example.test", "owner": true}, 204)
	post := map[string]any{"id": "b1111111-1111-4111-8111-111111111111", "action": "save", "channel": "whatsapp", "brief": "Lunch", "copy": "Our lunch menu is ready."}
	a.must("POST", path, owner, post, 204)
	act := func(user, action string, rev, status int) {
		t.Helper()
		a.must("POST", path, user, map[string]any{"action": action, "id": post["id"], "revision": rev, "comment": "Check wording"}, status)
	}
	act(owner, "approve", 1, 204)
	act(owner, "approve", 1, 204)
	act(owner, "handoff", 1, 409)
	act(peer, "comment", 1, 204)
	act(peer, "changes", 1, 204)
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
