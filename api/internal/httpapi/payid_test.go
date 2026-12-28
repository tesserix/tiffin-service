package httpapi_test

import (
	"bytes"
	"image"
	"image/png"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOwnerChatIdentity(t *testing.T) {
	a := newApp(t, true)
	owner := a.login("samyak.rout@gmail.com")
	u := a.login("mila@example.test")
	a.must("PUT", "/api/v1/me", u, map[string]any{"name": "Mila Kaur", "phone": "0400111222"}, 200)
	a.must("POST", "/api/v1/chat/messages", u, map[string]any{"client_msg_id": "question1", "body": "Hi"}, 201)
	id := a.must("GET", "/api/v1/chat", u, nil, 200)["thread_id"].(string)
	path := "/api/v1/admin/chat/threads/" + id + "/identity"
	a.must("POST", path, u, nil, 403)
	info := a.must("POST", path, owner, nil, 200)
	if info["name"] != "Mila Kaur" || len(info) != 1 {
		t.Fatal(info)
	}
}

func TestPayIDAtDelivery(t *testing.T) {
	a := newApp(t, true)
	owner := a.login("samyak.rout@gmail.com")
	_, id := a.placeOrderAs(owner, "pay@example.test")
	u := a.login("pay@example.test")
	menu := a.must("GET", "/api/v1/menu", "", nil, 200)["days"].([]any)[0].(map[string]any)
	item := menu["items"].([]any)[0].(map[string]any)["id"]
	body := map[string]any{"payment_method": "payid", "days": []any{map[string]any{"date": "2026-12-22", "lines": []any{map[string]any{"item_id": item, "qty": 1}}}}}
	const settings = "/api/v1/admin/settings"
	cfg := a.must("GET", settings, owner, nil, 200)
	a.must("POST", "/api/v1/orders", u, body, 400)
	cfg["payid"] = "invalid"
	cfg["payid_name"] = "Test Kitchen"
	a.must("PUT", settings, owner, cfg, 400)
	cfg["payid"] = "payments@example.test"
	a.must("PUT", settings, owner, cfg, 200)
	a.must("POST", "/api/v1/orders/quote", u, body, 200)
	o := a.must("POST", "/api/v1/orders", u, body, 201)
	if o["payid"] != cfg["payid"] || o["payid_name"] != cfg["payid_name"] {
		t.Fatal(o)
	}
	day := o["days"].([]any)[0].(map[string]any)
	ref := day["payment_reference"].(string)
	if !strings.Contains(ref, strings.ToUpper(o["id"].(string)[:8])) || len(ref) < 10 || day["collect_cents"] != float64(1400) {
		t.Fatal(day)
	}
	proof := "/api/v1/order-days/" + day["id"].(string) + "/payid-proof"
	view := "/api/v1/admin/queue/" + day["id"].(string) + "/payid-proof"
	upload := func(token string, data []byte, want int) {
		t.Helper()
		file, ct := multipartFile("proof.png", data)
		req := httptest.NewRequest("POST", proof, file)
		req.Header.Set("Content-Type", ct)
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		a.h.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("upload status %d want %d", w.Code, want)
		}
	}
	var img bytes.Buffer
	if err := png.Encode(&img, image.NewRGBA(image.Rect(0, 0, 12, 12))); err != nil {
		t.Fatal(err)
	}
	upload(u, []byte("invalid"), 400)
	upload(a.login("other@example.test"), img.Bytes(), 404)
	upload(u, img.Bytes(), 204)
	upload(u, img.Bytes(), 409)
	a.must("GET", view, u, nil, 403)
	if code, _, raw := a.do("GET", view, owner, nil); code != 200 || len(raw) == 0 {
		t.Fatal("owner could not read private receipt")
	}
	cfg["payid"] = "replacement@example.test"
	a.must("PUT", settings, owner, cfg, 200)
	_, _, raw := a.do("GET", "/api/v1/orders", u, nil)
	if !strings.Contains(raw, "payments@example.test") {
		t.Fatal("recipient changed for existing order")
	}
	cards := a.must("GET", "/api/v1/admin/queue?date=2026-12-22", owner, nil, 200)["cards"].([]any)
	found := false
	for _, card := range cards {
		c := card.(map[string]any)
		if c["id"] == day["id"] {
			found = c["has_payid_proof"] == true && c["payment_reference"] == ref && c["collect_cents"] == day["collect_cents"]
		}
	}
	if !found {
		t.Fatal(cards)
	}
	totals := func(due, sales float64) {
		t.Helper()
		f := a.must("GET", "/api/v1/admin/finance?from=2026-12-01&to=2026-12-31", owner, nil, 200)
		if f["cash_to_collect_cents"] != float64(1400) || f["payid_to_collect_cents"] != due || f["sales_cents"] != sales {
			t.Fatal(f)
		}
		run := a.must("GET", "/api/v1/admin/deliveries?date=2026-12-22", owner, nil, 200)
		if run["remaining_cash_cents"] != float64(1400) {
			t.Fatal("PayID counted as cash")
		}
	}
	totals(1400, 0)
	path := "/api/v1/admin/queue/" + day["id"].(string) + "/status"
	for _, status := range []string{"accepted", "preparing", "ready", "out_for_delivery"} {
		a.must("POST", path, owner, map[string]any{"status": status}, 204)
	}
	delivered := map[string]any{"status": "delivered"}
	a.must("POST", path, owner, delivered, 409)
	delivered["payid_received"] = true
	a.must("POST", path, u, delivered, 403)
	a.must("POST", path, owner, delivered, 204)
	totals(0, 1400)
	invoice := "/api/v1/orders/" + o["id"].(string) + "/invoice"
	if code, _, raw := a.do("GET", invoice, u, nil); code != 200 || !strings.HasPrefix(raw, "%PDF-") {
		t.Fatal("expected private PDF")
	}
	a.must("GET", invoice, owner, nil, 404)
	a.must("GET", invoice, a.login("other@example.test"), nil, 404)
	a.must("GET", invoice, "", nil, 401)
	a.must("GET", "/api/v1/admin/orders?days=30", u, nil, 403)
	a.must("POST", path, owner, delivered, 409)
	a.must("POST", "/api/v1/admin/customers/"+id+"/orders", owner, body, 201)
}
