package httpapi_test

import (
	"bytes"
	"image"
	"image/png"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPrivateCampaignPhotoApprovalBoundary(t *testing.T) {
	a := newApp(t, true)
	owner := a.login("samyak.rout@gmail.com")
	peer := a.login("peer@example.test")
	const path = "/api/v1/admin/marketing"
	request := func(method, suffix, token string, body []byte, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, path+suffix, bytes.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "image/png")
		w := httptest.NewRecorder()
		a.h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s got %d want %d", suffix, w.Code, want)
		}
		if want == 200 && !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
			t.Fatal("private asset is cacheable")
		}
		return w.Body.String()
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 10, 10))); err != nil {
		t.Fatal(err)
	}
	request("POST", "/photos", peer, buf.Bytes(), 403)
	request("POST", "/photos", owner, []byte("invalid"), 400)
	raw := request("POST", "/photos", owner, buf.Bytes(), 200)
	key := strings.TrimSuffix(strings.TrimPrefix(raw, `{"key":"`), `"}`)
	if !strings.HasPrefix(key, "private:") {
		t.Fatal("missing private photo")
	}
	request("GET", "/assets?image="+key, peer, nil, 403)
	request("GET", "/assets?image="+key, owner, nil, 200)
	a.must("GET", "/media/"+key, "", nil, 404)
	a.must("PUT", "/api/v1/admin/team", owner, map[string]any{"email": "peer@example.test", "owner": true}, 204)
	const id = "b1111111-1111-4111-8111-111111111111"
	input := map[string]any{"id": id, "action": "save", "brief": "Dinner", "copy": "Dinner for two", "image": key, "channel": "whatsapp"}
	a.must("POST", path, owner, input, 204)
	command := map[string]any{"id": id, "revision": 1, "action": "approve"}
	a.must("POST", path, owner, command, 204)
	a.must("POST", path+"/export", owner, command, 409)
	a.must("POST", path, peer, command, 204)
	a.must("POST", path+"/export", owner, command, 503)
	input["revision"] = 1
	a.must("POST", path, owner, input, 204)
	a.must("POST", path+"/export", owner, command, 409)
}
