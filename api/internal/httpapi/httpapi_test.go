package httpapi_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/tesserix/tiffin-service/api/internal/analytics"
	"github.com/tesserix/tiffin-service/api/internal/auth"
	"github.com/tesserix/tiffin-service/api/internal/availability"
	"github.com/tesserix/tiffin-service/api/internal/chat"
	"github.com/tesserix/tiffin-service/api/internal/customers"
	"github.com/tesserix/tiffin-service/api/internal/delivery"
	"github.com/tesserix/tiffin-service/api/internal/httpapi"
	"github.com/tesserix/tiffin-service/api/internal/kitchen"
	"github.com/tesserix/tiffin-service/api/internal/loyalty"
	"github.com/tesserix/tiffin-service/api/internal/marketing"
	"github.com/tesserix/tiffin-service/api/internal/media"
	"github.com/tesserix/tiffin-service/api/internal/menu"
	"github.com/tesserix/tiffin-service/api/internal/orders"
	"github.com/tesserix/tiffin-service/api/internal/pii"
	"github.com/tesserix/tiffin-service/api/internal/secrets"
	"github.com/tesserix/tiffin-service/api/internal/settings"
	"github.com/tesserix/tiffin-service/api/internal/testdb"
)

type memPhotos struct{ m map[string][]byte }

func (p *memPhotos) Put(_ context.Context, key, _ string, body io.Reader) error {
	b, _ := io.ReadAll(body)
	p.m[key] = b
	return nil
}

func (p *memPhotos) Get(_ context.Context, key string) (io.ReadCloser, string, error) {
	b, ok := p.m[key]
	if !ok {
		return nil, "", media.ErrNotFound
	}
	return io.NopCloser(bytes.NewReader(b)), "image/png", nil
}

type app struct {
	t      *testing.T
	h      http.Handler
	photos *memPhotos
	logs   *bytes.Buffer
}

var pngBytes, _ = base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==")

func newApp(t *testing.T, devAuth bool) *app {
	t.Helper()
	return newAppAt(t, devAuth, time.Date(2026, 12, 20, 8, 0, 0, 0, time.FixedZone("AEDT", 11*3600)))
}

func newAppAt(t *testing.T, devAuth bool, at time.Time) *app {
	t.Helper()
	gin.SetMode(gin.TestMode)
	pool := testdb.New(t)
	now := func() time.Time { return at }
	st := settings.NewStore(pool)
	box, _ := secrets.NewBox(base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32)))
	signer, _ := auth.NewSigner("0123456789abcdef0123456789abcdef", now)
	cust := customers.NewService(pool, st, customers.DevGeocoder{})
	if err := cust.EnsureAdmins(context.Background(), []string{"samyak.rout@gmail.com"}); err != nil {
		t.Fatal(err)
	}
	photos := &memPhotos{m: map[string][]byte{}}
	logs := &bytes.Buffer{}
	kit := kitchen.NewService(pool, st)
	h := httpapi.New(httpapi.Deps{
		Marketing: &marketing.Service{Pool: pool, Config: marketing.Config{ClaudeCallback: "https://claude.ai/api/mcp/auth_callback"}},

		Menu: menu.NewService(menu.NewStore(pool), st, now), Customers: cust, Orders: orders.NewService(pool, st, now),
		Availability: availability.NewService(pool, now), Loyalty: loyalty.NewService(pool, st), Delivery: delivery.NewService(pool, st, kit, now),
		Kitchen: kit, Analytics: analytics.NewService(pool), Secrets: secrets.NewStore(pool, box),
		Settings: st, Chat: chat.NewService(pool), Photos: photos, Archive: &memPhotos{m: map[string][]byte{}}, Signer: signer, DevAuth: devAuth, Now: now, Log: slog.New(pii.NewHandler(slog.NewTextHandler(logs, nil))),
	})
	return &app{t: t, h: h, photos: photos, logs: logs}
}

func (a *app) do(method, path, token string, body any) (int, map[string]any, string) {
	a.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, rd)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	a.h.ServeHTTP(w, req)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out, w.Body.String()
}

func (a *app) login(email string) string {
	a.t.Helper()
	code, out, raw := a.do("POST", "/api/v1/auth/dev", "", map[string]string{"email": email, "name": email})
	if code != 200 {
		a.t.Fatalf("login %s: %d %s", email, code, raw)
	}
	return out["token"].(string)
}

func (a *app) must(method, path, token string, body any, want int) map[string]any {
	a.t.Helper()
	code, out, raw := a.do(method, path, token, body)
	if code != want {
		a.t.Fatalf("%s %s = %d, want %d: %s", method, path, code, want, raw)
	}
	return out
}

func TestUnauthenticatedAndNonAdminAreKeptOutOfOwnerRoutes(t *testing.T) {
	a := newApp(t, true)
	if code, _, _ := a.do("GET", "/api/v1/me", "", nil); code != 401 {
		t.Fatalf("no token /me = %d, want 401", code)
	}
	if code, _, _ := a.do("GET", "/api/v1/admin/items", "", nil); code != 401 {
		t.Fatalf("no token admin = %d, want 401", code)
	}
	if code, _, _ := a.do("GET", "/api/v1/admin/items", "garbage", nil); code != 401 {
		t.Fatalf("bad token admin = %d, want 401", code)
	}
	stranger := a.login("someone.else@gmail.com")
	for _, p := range []string{"/api/v1/admin/items", "/api/v1/admin/queue", "/api/v1/admin/customers", "/api/v1/admin/secrets", "/api/v1/admin/analytics", "/api/v1/admin/inventory"} {
		if code, _, _ := a.do("GET", p, stranger, nil); code != 403 {
			t.Fatalf("customer %s = %d, want 403", p, code)
		}
	}
	owner := a.login("Samyak.Rout@gmail.com")
	a.must("GET", "/api/v1/admin/items", owner, nil, 200)
}

func TestDevLoginRouteDoesNotExistWhenDisabled(t *testing.T) {
	a := newApp(t, false)
	if code, _, _ := a.do("POST", "/api/v1/auth/dev", "", map[string]string{"email": "x@y.com"}); code != 404 {
		t.Fatalf("dev login with auth disabled = %d, want 404", code)
	}
}

func TestOrderJourneyFromMenuToKitchenToCancellation(t *testing.T) {
	a := newApp(t, true)
	owner := a.login("samyak.rout@gmail.com")
	cust := a.login("asha@example.com")

	item := a.liveItem(owner, map[string]any{"name": "Dal thali", "kind": "thali", "price_cents": 1400, "active": true})
	id := item["id"].(string)
	a.must("PUT", "/api/v1/admin/menu/2026-12-22", owner, map[string]any{"item_ids": []string{id}}, 204)
	a.must("PUT", "/api/v1/admin/menu/2027-02-01", owner, map[string]any{"item_ids": []string{id}}, 400)

	menuOut := a.must("GET", "/api/v1/menu", "", nil, 200)
	if days := menuOut["days"].([]any); len(days) != 1 {
		t.Fatalf("menu days = %v, want 1", days)
	}

	order := map[string]any{"payment_method": "cod", "days": []any{map[string]any{"date": "2026-12-22", "lines": []any{map[string]any{"item_id": id, "qty": 2}}}}}
	a.must("POST", "/api/v1/orders", cust, order, 400)
	a.must("PUT", "/api/v1/me", cust, map[string]any{"name": "Asha", "phone": "0400111222"}, 200)
	a.must("PUT", "/api/v1/me/address", cust, map[string]any{"line1": "1 Swan St", "suburb": "Richmond", "postcode": "3121"}, 200)
	a.must("PUT", "/api/v1/me/address", cust, map[string]any{"line1": "1 Nowhere", "suburb": "X", "postcode": "0000"}, 400)

	q := a.must("POST", "/api/v1/orders/quote", cust, order, 200)
	if q["total_cents"].(float64) != 2800 {
		t.Fatalf("quote = %v, want 2800", q)
	}
	placed := a.must("POST", "/api/v1/orders", cust, order, 201)
	dayID := placed["days"].([]any)[0].(map[string]any)["id"].(string)

	queue := a.must("GET", "/api/v1/admin/queue?date=2026-12-22", owner, nil, 200)
	cards := queue["cards"].([]any)
	if len(cards) != 1 || cards[0].(map[string]any)["phone_masked"] != "•••••••222" {
		t.Fatalf("queue = %v", queue)
	}
	a.must("POST", "/api/v1/admin/queue/"+dayID+"/status", owner, map[string]any{"status": "preparing"}, 409)
	a.must("POST", "/api/v1/admin/queue/"+dayID+"/status", owner, map[string]any{"status": "accepted"}, 204)

	stranger := a.login("mallory@example.com")
	a.must("POST", "/api/v1/order-days/"+dayID+"/cancel", stranger, nil, 404)
	res := a.must("POST", "/api/v1/order-days/"+dayID+"/cancel", cust, map[string]string{"reason": "Plans changed"}, 200)
	if res["fee_cents"].(float64) != 0 {
		t.Fatalf("cancel 2 days ahead fee = %v, want 0", res["fee_cents"])
	}
	mine := a.must("GET", "/api/v1/orders", cust, nil, 200)
	if mine["orders"].([]any)[0].(map[string]any)["days"].([]any)[0].(map[string]any)["cancel_reason"] != "Plans changed" {
		t.Fatal("missing customer reason")
	}
	if st := mine["orders"].([]any)[0].(map[string]any)["days"].([]any)[0].(map[string]any)["status"]; st != "cancelled" {
		t.Fatalf("status = %v, want cancelled", st)
	}
	a.must("POST", "/api/v1/order-days/"+dayID+"/cancel", cust, nil, 409)
}

func multipartFile(name string, data []byte) (*bytes.Buffer, string) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	fw, _ := w.CreateFormFile("file", name)
	_, _ = fw.Write(data)
	_ = w.Close()
	return &buf, w.FormDataContentType()
}

func TestPhotoUploadValidatesTypeAndServesPublicly(t *testing.T) {
	a := newApp(t, true)
	owner := a.login("samyak.rout@gmail.com")
	item := a.must("POST", "/api/v1/admin/items", owner, map[string]any{"name": "Paneer", "kind": "item", "price_cents": 900, "active": true}, 201)
	id := item["id"].(string)
	if item["active"] != false {
		t.Fatalf("a new item must start as a draft: %v", item)
	}

	upload := func(token, name string, data []byte) *httptest.ResponseRecorder {
		body, ct := multipartFile(name, data)
		req := httptest.NewRequest("POST", "/api/v1/admin/items/"+id+"/photos", body)
		req.Header.Set("Content-Type", ct)
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		a.h.ServeHTTP(w, req)
		return w
	}
	if w := upload(owner, "x.png", []byte("<html>not an image</html>")); w.Code != 400 {
		t.Fatalf("non-image upload = %d, want 400", w.Code)
	}
	if w := upload(a.login("c@example.com"), "x.png", pngBytes); w.Code != 403 {
		t.Fatalf("customer upload = %d, want 403", w.Code)
	}
	w := upload(owner, "x.png", pngBytes)
	if w.Code != 201 {
		t.Fatalf("upload = %d %s", w.Code, w.Body.String())
	}
	var out map[string]string
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	if !strings.HasSuffix(out["photo_key"], ".png") {
		t.Fatalf("key = %q", out["photo_key"])
	}
	get := httptest.NewRecorder()
	a.h.ServeHTTP(get, httptest.NewRequest("GET", "/media/"+out["photo_key"], nil))
	if get.Code != 200 || !bytes.Equal(get.Body.Bytes(), pngBytes) {
		t.Fatalf("media get = %d", get.Code)
	}
	miss := httptest.NewRecorder()
	a.h.ServeHTTP(miss, httptest.NewRequest("GET", "/media/missing.png", nil))
	if miss.Code != 404 {
		t.Fatalf("missing media = %d, want 404", miss.Code)
	}
}

func TestSecretsAreWriteOnlyOverHTTP(t *testing.T) {
	a := newApp(t, true)
	owner := a.login("samyak.rout@gmail.com")
	a.must("PUT", "/api/v1/admin/secrets/stripe_secret_key", owner, map[string]any{"value": "sk_test_topsecret"}, 204)
	code, _, raw := a.do("GET", "/api/v1/admin/secrets", owner, nil)
	if code != 200 || !strings.Contains(raw, "stripe_secret_key") || strings.Contains(raw, "topsecret") {
		t.Fatalf("list = %d %s", code, raw)
	}
	a.must("PUT", "/api/v1/admin/secrets/Bad%20Name", owner, map[string]any{"value": "x"}, 400)
}

func TestSettingsRejectBrokenPolicy(t *testing.T) {
	a := newApp(t, true)
	owner := a.login("samyak.rout@gmail.com")
	cfg := a.must("GET", "/api/v1/admin/settings", owner, nil, 200)
	cfg["delivery_bands"] = []any{map[string]any{"max_km": 7, "cents": 0}}
	a.must("PUT", "/api/v1/admin/settings", owner, cfg, 400)
}

func TestMenuMarksDaysPastTheOrderCutoffAsClosed(t *testing.T) {
	a := newAppAt(t, true, time.Date(2026, 12, 20, 10, 0, 0, 0, time.FixedZone("AEDT", 11*3600)))
	owner := a.login("samyak.rout@gmail.com")
	item := a.liveItem(owner, map[string]any{"name": "Dal", "kind": "item", "price_cents": 1000, "active": true})
	for _, d := range []string{"2026-12-20", "2026-12-21"} {
		a.must("PUT", "/api/v1/admin/menu/"+d, owner, map[string]any{"item_ids": []string{item["id"].(string)}}, 204)
	}
	days := a.must("GET", "/api/v1/menu", "", nil, 200)["days"].([]any)
	if len(days) != 2 || days[0].(map[string]any)["open"] != false || days[1].(map[string]any)["open"] != true {
		t.Fatalf("days = %v, want today closed (2h before delivery) and tomorrow open", days)
	}
}

func (a *app) placeOrderAs(owner, email string) (dayID, custID string) {
	a.t.Helper()
	cust := a.login(email)
	item := a.liveItem(owner, map[string]any{"name": "Dal thali", "kind": "thali", "price_cents": 1400, "active": true})
	id := item["id"].(string)
	a.must("PUT", "/api/v1/admin/menu/2026-12-22", owner, map[string]any{"item_ids": []string{id}}, 204)
	a.must("PUT", "/api/v1/me", cust, map[string]any{"name": "Asha Kapoor", "phone": "0400111222"}, 200)
	a.must("PUT", "/api/v1/me/address", cust, map[string]any{"line1": "1 Swan St", "suburb": "Richmond", "postcode": "3121", "instructions": "gate code 4321"}, 200)
	placed := a.must("POST", "/api/v1/orders", cust, map[string]any{"payment_method": "cod", "days": []any{map[string]any{"date": "2026-12-22", "lines": []any{map[string]any{"item_id": id, "qty": 1}}}}}, 201)
	me := a.must("GET", "/api/v1/me", cust, nil, 200)
	return placed["days"].([]any)[0].(map[string]any)["id"].(string), me["user"].(map[string]any)["id"].(string)
}

func TestOwnerListViewsNeverExposeRawContactDetails(t *testing.T) {
	a := newApp(t, true)
	owner := a.login("samyak.rout@gmail.com")
	a.placeOrderAs(owner, "asha.kapoor@example.com")
	for _, p := range []string{"/api/v1/admin/queue?date=2026-12-22", "/api/v1/admin/customers", "/api/v1/admin/reviews", "/api/v1/admin/analytics?to=2026-12-31"} {
		code, _, raw := a.do("GET", p, owner, nil)
		if code != 200 {
			t.Fatalf("%s = %d", p, code)
		}
		for _, leak := range []string{"asha.kapoor@example.com", "0400111222", "1 Swan St", "gate code 4321", "Kapoor"} {
			if strings.Contains(raw, leak) {
				t.Fatalf("%s leaks %q: %s", p, leak, raw)
			}
		}
	}
}

func TestContactRevealIsOwnerOnlyAndReturnsFullDetails(t *testing.T) {
	a := newApp(t, true)
	owner := a.login("samyak.rout@gmail.com")
	dayID, custID := a.placeOrderAs(owner, "asha.kapoor@example.com")
	stranger := a.login("mallory@example.com")
	a.must("POST", "/api/v1/admin/queue/"+dayID+"/contact", stranger, nil, 403)
	a.must("POST", "/api/v1/admin/customers/"+custID+"/contact", stranger, nil, 403)
	d := a.must("POST", "/api/v1/admin/queue/"+dayID+"/contact", owner, nil, 200)
	if d["phone"] != "0400111222" || d["address"] != "1 Swan St, Richmond 3121" || d["instructions"] != "gate code 4321" {
		t.Fatalf("day contact = %v", d)
	}
	c := a.must("POST", "/api/v1/admin/customers/"+custID+"/contact", owner, nil, 200)
	if c["email"] != "asha.kapoor@example.com" {
		t.Fatalf("customer contact = %v", c)
	}
}

func TestLogsNeverContainPersonalData(t *testing.T) {
	a := newApp(t, true)
	owner := a.login("samyak.rout@gmail.com")
	dayID, custID := a.placeOrderAs(owner, "asha.kapoor@example.com")
	a.must("POST", "/api/v1/admin/queue/"+dayID+"/contact", owner, nil, 200)
	a.must("POST", "/api/v1/admin/customers/"+custID+"/contact", owner, nil, 200)
	a.do("POST", "/api/v1/auth/dev", "", map[string]string{"email": "not-an-email"})
	a.do("PUT", "/api/v1/me/address", a.login("zed@example.com"), map[string]any{"line1": "9 Secret Rd", "suburb": "Nowhere", "postcode": "0000"})
	out := a.logs.String()
	if !strings.Contains(out, "request") {
		t.Fatal("expected access logs")
	}
	for _, leak := range []string{"asha.kapoor@example.com", "zed@example.com", "samyak.rout@gmail.com", "0400111222", "Swan St", "Secret Rd", "gate code", "Bearer", dayID, custID} {
		if strings.Contains(out, leak) {
			t.Fatalf("log contains %q:\n%s", leak, out)
		}
	}
}

func TestItemImagesStayBetweenOneAndFive(t *testing.T) {
	a := newApp(t, true)
	owner := a.login("samyak.rout@gmail.com")
	id := a.must("POST", "/api/v1/admin/items", owner, map[string]any{"name": "Paneer", "kind": "item", "price_cents": 900}, 201)["id"].(string)
	put := func() (int, string) {
		body, ct := multipartFile("x.png", pngBytes)
		req := httptest.NewRequest("POST", "/api/v1/admin/items/"+id+"/photos", body)
		req.Header.Set("Content-Type", ct)
		req.Header.Set("Authorization", "Bearer "+owner)
		w := httptest.NewRecorder()
		a.h.ServeHTTP(w, req)
		var out map[string]string
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out["photo_key"]
	}
	item := map[string]any{"name": "Paneer", "kind": "item", "price_cents": 900, "active": true}
	a.must("PUT", "/api/v1/admin/items/"+id, owner, item, 400)

	var keys []string
	for i := 0; i < 5; i++ {
		code, key := put()
		if code != 201 {
			t.Fatalf("image %d = %d", i+1, code)
		}
		keys = append(keys, key)
	}
	if code, _ := put(); code != 400 {
		t.Fatalf("sixth image = %d, want 400", code)
	}
	a.must("PUT", "/api/v1/admin/items/"+id, owner, item, 200)

	a.must("PUT", "/api/v1/admin/items/"+id+"/photos", owner, map[string]any{"keys": []string{keys[2], keys[0]}}, 204)
	listed := a.must("GET", "/api/v1/admin/items", owner, nil, 200)["items"].([]any)
	got := listed[0].(map[string]any)
	if got["photo_key"] != keys[2] || len(got["photos"].([]any)) != 2 {
		t.Fatalf("reorder/trim not applied: %v", got)
	}
	a.must("DELETE", "/api/v1/admin/items/"+id+"/photos/"+keys[2], owner, nil, 204)
	a.must("DELETE", "/api/v1/admin/items/"+id+"/photos/"+keys[0], owner, nil, 400)
	a.must("DELETE", "/api/v1/admin/items/"+id+"/photos/nope.png", owner, nil, 404)
	if code, _, _ := a.do("DELETE", "/api/v1/admin/items/"+id+"/photos/"+keys[0], a.login("c@example.com"), nil); code != 403 {
		t.Fatalf("customer delete = %d, want 403", code)
	}
}

// liveItem creates an item, gives it an image and puts it on sale, as the owner must.
func (a *app) liveItem(owner string, body map[string]any) map[string]any {
	a.t.Helper()
	item := a.must("POST", "/api/v1/admin/items", owner, body, 201)
	id := item["id"].(string)
	form, ct := multipartFile("x.png", pngBytes)
	req := httptest.NewRequest("POST", "/api/v1/admin/items/"+id+"/photos", form)
	req.Header.Set("Content-Type", ct)
	req.Header.Set("Authorization", "Bearer "+owner)
	w := httptest.NewRecorder()
	a.h.ServeHTTP(w, req)
	if w.Code != 201 {
		a.t.Fatalf("photo upload = %d %s", w.Code, w.Body.String())
	}
	return a.must("PUT", "/api/v1/admin/items/"+id, owner, body, 200)
}

func TestManualOrderAfterCutoff(t *testing.T) {
	a := newAppAt(t, true, time.Date(2026, 12, 20, 10, 0, 0, 0, time.FixedZone("AEDT", 11*3600)))
	owner := a.login("samyak.rout@gmail.com")
	_, id := a.placeOrderAs(owner, "late@example.com")
	u := a.login("late@example.com")
	item := a.liveItem(owner, map[string]any{"name": "Rice", "kind": "item", "price_cents": 600, "active": true})
	a.must("PUT", "/api/v1/admin/menu/2026-12-20", owner, map[string]any{"item_ids": []any{item["id"]}}, 204)
	body := map[string]any{"payment_method": "cod", "dietary": "Peanut allergy", "spice_level": "medium", "kitchen_notes": "Skip onion", "days": []any{map[string]any{"date": "2026-12-20", "lines": []any{map[string]any{"item_id": item["id"], "qty": 2}}}}}
	path := "/api/v1/admin/customers/" + id + "/orders"
	const flag = "allow_kitchen_notes"
	if a.must("GET", "/api/v1/config", "", nil, 200)[flag] != false {
		t.Fatal("extra preferences must be off by default")
	}
	a.must("POST", "/api/v1/orders/quote", u, body, 400)
	a.must("POST", "/api/v1/orders", u, body, 400)
	a.must("POST", path, owner, body, 400)
	cfg := a.must("GET", "/api/v1/admin/settings", owner, nil, 200)
	cfg[flag] = true
	a.must("PUT", "/api/v1/admin/settings", owner, cfg, 200)
	if a.must("GET", "/api/v1/config", "", nil, 200)[flag] != true {
		t.Fatal("saved preference not published")
	}
	a.must("POST", "/api/v1/orders", u, body, 409)
	a.must("POST", path, u, body, 403)
	a.must("POST", path, owner, body, 201)
	if c := a.must("GET", "/api/v1/admin/queue?date=2026-12-20", owner, nil, 200)["cards"].([]any)[0].(map[string]any); c["dietary"] != "Allergies & dietary requirements: Peanut allergy\nSpice level: medium\nSpecial requests: Skip onion" || c["total_cents"] != float64(1200) {
		t.Fatal(c)
	}
	code, _, raw := a.do("GET", "/api/v1/admin/deliveries?date=2026-12-20", owner, nil)
	if code != 200 || !strings.Contains(raw, "stops") {
		t.Fatal("missing manifest")
	}
	if strings.Contains(raw, "Peanut allergy") {
		t.Fatal("kitchen note leaked into delivery manifest")
	}
	body["dietary"] = strings.Repeat("x", 501)
	a.must("POST", path, owner, body, 400)
}

func TestManualCapExceptionAndPrivateOrderEvents(t *testing.T) {
	a := newApp(t, true)
	owner := a.login("samyak.rout@gmail.com")
	_, id := a.placeOrderAs(owner, "full@example.test")
	u := a.login("full@example.test")
	other := a.login("another@example.test")
	item := a.liveItem(owner, map[string]any{"name": "Rice", "kind": "item", "price_cents": 500, "active": true})
	a.must("PUT", "/api/v1/admin/menu/2026-12-22", owner, map[string]any{"item_ids": []any{item["id"]}}, 204)
	path := "/api/v1/admin/customers/" + id + "/orders"
	capPath := "/api/v1/admin/availability/2026-12-22"
	a.must("PUT", capPath, owner, map[string]any{"max_meals": 1}, 204)
	body := map[string]any{"payment_method": "cod", "spice_level": "hot", "days": []any{map[string]any{"date": "2026-12-22", "lines": []any{map[string]any{"item_id": item["id"], "qty": 2}}}}}
	a.must("POST", "/api/v1/orders", u, body, 409)
	placed := a.must("POST", path, owner, body, 201)
	day := placed["days"].([]any)[0].(map[string]any)["id"].(string)
	a.must("POST", "/api/v1/admin/queue/"+day+"/status", owner, map[string]any{"status": "accepted"}, 204)
	a.must("PUT", capPath, owner, map[string]any{"closed": true}, 204)
	a.must("POST", path, owner, body, 409)
	events := func(user string) []any {
		return a.must("GET", "/api/v1/notifications", user, nil, 200)["events"].([]any)
	}
	if len(events(other)) != 0 {
		t.Fatal("foreign order disclosed")
	}
	ev := events(u)[0].(map[string]any)
	if ev["kind"] != "order.accepted" {
		t.Fatal(ev)
	}
	ack := map[string]any{"ids": []any{ev["id"]}}
	a.must("POST", "/api/v1/notifications/read", other, ack, 204)
	if events(u)[0].(map[string]any)["seen"] != false {
		t.Fatal("foreign receipt changed")
	}
	a.must("POST", "/api/v1/notifications/read", u, ack, 204)
	if events(u)[0].(map[string]any)["seen"] != true {
		t.Fatal("receipt not saved")
	}
}

func TestOwnerCancellationWithReason(t *testing.T) {
	a := newApp(t, true)
	owner := a.login("samyak.rout@gmail.com")
	id, _ := a.placeOrderAs(owner, "customer@example.test")
	customer := a.login("customer@example.test")
	path := "/api/v1/admin/queue/" + id + "/cancel"
	body := map[string]string{"reason": " Kitchen closed "}
	a.must("POST", path, customer, body, 403)
	a.must("POST", path, owner, map[string]string{"reason": "  "}, 400)
	a.must("POST", path, owner, map[string]string{"reason": strings.Repeat("x", 401)}, 400)
	result := a.must("POST", path, owner, body, 200)
	if result["fee_cents"] != float64(0) {
		t.Fatal("owner cancellation charged a fee")
	}
	a.must("POST", path, owner, body, 409)
	orders := a.must("GET", "/api/v1/orders", customer, nil, 200)["orders"].([]any)
	day := orders[0].(map[string]any)["days"].([]any)[0].(map[string]any)
	queue := a.must("GET", "/api/v1/admin/queue?date=2026-12-22", owner, nil, 200)
	for _, record := range []map[string]any{day, queue["cards"].([]any)[0].(map[string]any)} {
		if record["status"] != "cancelled" || record["cancel_reason"] != "Kitchen closed" || record["cancelled_by"] != "admin" {
			t.Fatal("missing cancellation details")
		}
	}
}
