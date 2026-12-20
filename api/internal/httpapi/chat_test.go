package httpapi_test

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestChatEndToEndIsPrivateIdempotentAndMasked(t *testing.T) {
	a := newApp(t, true)
	owner := a.login("samyak.rout@gmail.com")
	asha := a.login("asha.kapoor@example.com")
	ravi := a.login("ravi.menon@example.com")
	secret := "My number is 0400111222, cutoff passed for today?"

	first := a.must("POST", "/api/v1/chat/messages", asha, map[string]any{"client_msg_id": "asha-msg-0001", "body": secret}, 201)
	if first["duplicate"] != false {
		t.Fatalf("first send = %v", first)
	}
	retry := a.must("POST", "/api/v1/chat/messages", asha, map[string]any{"client_msg_id": "asha-msg-0001", "body": secret}, 200)
	if retry["duplicate"] != true || retry["message"].(map[string]any)["id"] != first["message"].(map[string]any)["id"] {
		t.Fatalf("retry = %v, want the original message flagged duplicate", retry)
	}
	a.must("POST", "/api/v1/chat/messages", asha, map[string]any{"client_msg_id": "asha-msg-0001", "body": "different"}, 409)
	a.must("POST", "/api/v1/chat/messages", asha, map[string]any{"client_msg_id": "x", "body": "hi"}, 400)
	a.must("POST", "/api/v1/chat/messages", asha, map[string]any{"client_msg_id": "asha-msg-0002", "body": "  "}, 400)

	inbox := a.must("GET", "/api/v1/admin/chat/threads", owner, nil, 200)
	threads := inbox["threads"].([]any)
	if len(threads) != 1 {
		t.Fatalf("inbox = %v", inbox)
	}
	row := threads[0].(map[string]any)
	if name := row["name"].(string); strings.Contains(name, "asha.kapoor") || strings.Contains(strings.ToLower(name), "kapoor") {
		t.Fatalf("inbox name %q should be masked", name)
	}
	if row["unread"].(float64) != 1 {
		t.Fatalf("owner unread = %v", row["unread"])
	}
	tid := row["thread_id"].(string)

	a.must("POST", "/api/v1/admin/chat/threads/"+tid+"/accept", owner, map[string]any{"ticket": row["ticket"]}, 204)
	reply := a.must("POST", "/api/v1/admin/chat/threads/"+tid+"/messages", owner, map[string]any{"client_msg_id": "owner-msg-0001", "body": "Yes, we can fit one more."}, 201)
	if reply["message"].(map[string]any)["from"] != "owner" {
		t.Fatalf("reply = %v", reply)
	}

	mine := a.must("GET", "/api/v1/chat", asha, nil, 200)
	msgs := mine["messages"].([]any)
	if len(msgs) != 2 || mine["unread"].(float64) != 1 || mine["thread_id"] != tid {
		t.Fatalf("asha sees %v", mine)
	}
	last := msgs[1].(map[string]any)["seq"].(float64)
	a.must("POST", "/api/v1/chat/read", asha, map[string]any{"up_to": last}, 204)
	if again := a.must("GET", "/api/v1/chat?after=2147483647", asha, nil, 200); again["unread"].(float64) != 0 || len(again["messages"].([]any)) != 0 {
		t.Fatalf("after read = %v", again)
	}

	other := a.must("GET", "/api/v1/chat", ravi, nil, 200)
	if len(other["messages"].([]any)) != 0 || other["thread_id"] == tid {
		t.Fatalf("ravi sees asha's thread: %v", other)
	}
	if strings.Contains(a.logs.String(), "0400111222") || strings.Contains(a.logs.String(), "cutoff passed") {
		t.Fatal("message text leaked into the logs")
	}
}

func TestChatOwnerEndpointsAreOwnerOnly(t *testing.T) {
	a := newApp(t, true)
	asha := a.login("asha.kapoor@example.com")
	a.must("POST", "/api/v1/chat/messages", asha, map[string]any{"client_msg_id": "asha-msg-0001", "body": "hello"}, 201)
	tid := a.must("GET", "/api/v1/chat", asha, nil, 200)["thread_id"].(string)
	ravi := a.login("ravi.menon@example.com")
	for _, c := range []struct{ method, path string }{
		{"GET", "/api/v1/admin/chat/threads"},
		{"GET", "/api/v1/admin/chat/threads/" + tid},
		{"POST", "/api/v1/admin/chat/threads/" + tid + "/messages"},
		{"POST", "/api/v1/admin/chat/threads/" + tid + "/read"},
	} {
		if code, _, _ := a.do(c.method, c.path, ravi, map[string]any{"client_msg_id": "ravi-msg-0001", "body": "x"}); code != 403 {
			t.Errorf("customer %s %s = %d, want 403", c.method, c.path, code)
		}
		if code, _, _ := a.do(c.method, c.path, "", nil); code != 401 {
			t.Errorf("anonymous %s %s = %d, want 401", c.method, c.path, code)
		}
	}
	for _, c := range []struct{ method, path string }{{"GET", "/api/v1/chat"}, {"POST", "/api/v1/chat/messages"}, {"POST", "/api/v1/chat/read"}} {
		if code, _, _ := a.do(c.method, c.path, "", nil); code != 401 {
			t.Errorf("anonymous %s %s = %d, want 401", c.method, c.path, code)
		}
	}
}

func TestChatPollParametersAreValidatedAndLongPollWakes(t *testing.T) {
	a := newApp(t, true)
	owner := a.login("samyak.rout@gmail.com")
	asha := a.login("asha.kapoor@example.com")
	a.must("GET", "/api/v1/chat?after=abc", asha, nil, 400)
	a.must("GET", "/api/v1/chat?after=-1", asha, nil, 400)
	a.must("GET", "/api/v1/chat?wait=-3", asha, nil, 400)
	a.must("GET", "/api/v1/admin/chat/threads?since=zzz", owner, nil, 400)
	a.must("GET", "/api/v1/admin/chat/threads/00000000-0000-0000-0000-000000000000", owner, nil, 404)

	tid := a.must("GET", "/api/v1/chat", asha, nil, 200)["thread_id"].(string)
	a.must("POST", "/api/v1/chat/messages", asha, map[string]any{"client_msg_id": "question1", "body": "hi"}, 201)
	a.must("POST", "/api/v1/admin/chat/threads/"+tid+"/accept", owner, map[string]any{"ticket": 1}, 204)
	done := make(chan map[string]any, 1)
	go func() {
		_, _, raw := a.do("GET", "/api/v1/chat?after=1&wait=5", asha, nil)
		var out map[string]any
		_ = json.Unmarshal([]byte(raw), &out)
		done <- out
	}()
	a.must("POST", "/api/v1/admin/chat/threads/"+tid+"/messages", owner, map[string]any{"client_msg_id": "owner-msg-0001", "body": "ping"}, 201)
	out := <-done
	if msgs, _ := out["messages"].([]any); len(msgs) != 1 {
		t.Fatalf("long poll returned %v", out)
	}
}

func TestQueueAndNotifications(t *testing.T) {
	a := newApp(t, true)
	owner := a.login("samyak.rout@gmail.com")
	const base = "/api/v1/admin/chat/threads/"
	var ids, people []string
	for i, email := range []string{"a@example.com", "b@example.com", "c@example.com"} {
		u := a.login(email)
		people = append(people, u)
		a.must("POST", "/api/v1/chat/messages", u, map[string]any{"client_msg_id": "question1", "body": "hello"}, 201)
		ids = append(ids, a.must("GET", "/api/v1/chat", u, nil, 200)["thread_id"].(string))
		if p := a.must("GET", "/api/v1/notifications", u, nil, 200)["position"]; p != float64(i+1) {
			t.Fatal(p)
		}
	}
	act := func(i int, action, user string, code int) {
		a.must("POST", base+ids[i]+"/"+action, user, map[string]any{"ticket": i + 1}, code)
	}
	act(1, "accept", owner, 409)
	act(0, "accept", people[0], 403)
	act(0, "accept", owner, 204)
	act(1, "accept", owner, 409)
	if p := a.must("GET", "/api/v1/notifications", people[2], nil, 200)["position"]; p != float64(3) {
		t.Fatal(p)
	}
	act(0, "end", owner, 204)
	if p := a.must("GET", "/api/v1/notifications", people[2], nil, 200)["position"]; p != float64(2) {
		t.Fatal(p)
	}
	act(1, "accept", owner, 204)
	n := a.must("GET", "/api/v1/notifications", people[0], nil, 200)
	if n["state"] != "ended" || len(n["events"].([]any)) < 2 {
		t.Fatal(n)
	}
}

func TestTypingOnlyBetweenAssignedParticipants(t *testing.T) {
	a := newApp(t, true)
	u, other, owner := a.login("customer@example.test"), a.login("other@example.test"), a.login("samyak.rout@gmail.com")
	a.must("POST", "/api/v1/chat/messages", u, map[string]any{"client_msg_id": "message01", "body": "hello"}, 201)
	id := a.must("GET", "/api/v1/chat", u, nil, 200)["thread_id"].(string)
	team := "/api/v1/admin/chat/threads/" + id
	mine := "/api/v1/chat/typing"
	a.must("POST", team+"/accept", owner, map[string]any{"ticket": 1}, 204)
	typing := func(path, user string, on bool) { a.must("POST", path, user, map[string]bool{"typing": on}, 204) }
	check := func(path, user string, on bool) {
		if got := a.must("GET", path, user, nil, 200)["typing"]; got != on {
			t.Fatalf("typing=%v want %v", got, on)
		}
	}
	typing(mine, u, true)
	check(team+"/typing", owner, true)
	check(mine, u, false)
	check(mine, other, false)
	typing(team+"/typing", owner, true)
	check(mine, u, true)
	typing(mine, u, false)
	check(team+"/typing", owner, false)
	a.must("POST", team+"/messages", owner, map[string]any{"client_msg_id": "message02", "body": "reply"}, 201)
	check(mine, u, false)
	a.must("GET", team+"/typing", other, nil, 403)
}
