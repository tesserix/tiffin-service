package httpapi_test

import (
	"strings"
	"testing"
)

func TestPublicReviewAndKitchenReply(t *testing.T) {
	a := newApp(t, true)
	owner := a.login("samyak.rout@gmail.com")
	day, buyer := a.placeOrderAs(owner, "buyer@example.test")
	token := a.login("buyer@example.test")
	customer := a.login("someone@example.test")
	a.must("PUT", "/api/v1/admin/team", owner, map[string]any{"email": "cook@example.test", "chef": true}, 204)
	cook := a.login("cook@example.test")
	for _, status := range []string{"accepted", "preparing", "ready", "out_for_delivery", "delivered"} {
		a.must("POST", "/api/v1/admin/queue/"+day+"/status", owner, map[string]string{"status": status}, 204)
	}
	order := a.must("GET", "/api/v1/orders", token, nil, 200)["orders"].([]any)[0].(map[string]any)
	d := order["days"].([]any)[0].(map[string]any)
	item := d["lines"].([]any)[0].(map[string]any)["item_id"]
	body := map[string]any{"item_id": item, "rating": 4, "chef_rating": 5, "public": true, "comment": "buyer@example.test"}
	path := "/api/v1/order-days/" + day + "/review"
	a.must("POST", path, token, body, 400)
	body["comment"] = "Wonderful dal"
	a.must("POST", path, token, body, 204)
	a.must("POST", path, token, body, 400)
	feed := a.must("GET", "/api/v1/reviews", "", nil, 200)["reviews"].([]any)
	if len(feed) != 1 {
		t.Fatal("missing public review")
	}
	id := feed[0].(map[string]any)["id"].(string)
	reply := "/api/v1/admin/reviews/" + id + "/reply"
	message := map[string]string{"message": "Thank you!"}
	a.must("POST", reply, cook, map[string]string{"message": "Email cook@example.test"}, 400)
	a.must("POST", reply, customer, message, 403)
	a.must("POST", reply, cook, message, 204)
	a.must("POST", reply, owner, map[string]string{"message": "Glad you enjoyed it"}, 204)
	_, _, raw := a.do("GET", "/api/v1/reviews", "", nil)
	for _, secret := range []string{day, buyer, "Asha", "Kapoor", "example.test", "samyak", "actor", "order_id", "user_id"} {
		if strings.Contains(raw, secret) {
			t.Fatal("identity in review feed")
		}
	}
	for _, expected := range []string{"Wonderful dal", "Mother’s Den Kitchen", "Thank you!", "Glad you enjoyed it", "Guest •••"} {
		if !strings.Contains(raw, expected) {
			t.Fatalf("missing %s", expected)
		}
	}
	a.must("POST", "/api/v1/admin/reviews/"+id+"/hide", owner, map[string]string{}, 204)
	if len(a.must("GET", "/api/v1/reviews", "", nil, 200)["reviews"].([]any)) != 0 {
		t.Fatal("hidden review still visible")
	}
}
