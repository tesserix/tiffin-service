package httpapi_test

import (
	"fmt"
	"os"
	"sort"
	"sync"
	"testing"
	"time"
)

func TestGuestCatalogueBoundary(t *testing.T) {
	a := newApp(t, false)
	for _, path := range []string{"menu", "config", "reviews", "rewards"} {
		a.must("GET", "/api/v1/"+path, "", nil, 200)
	}
	for _, path := range []string{"orders", "orders/quote"} {
		a.must("POST", "/api/v1/"+path, "", map[string]any{}, 401)
	}
	a.must("GET", "/api/v1/orders", "", nil, 401)
}

func TestOrderBurst(t *testing.T) {
	if os.Getenv("ORDER_LOAD") != "isolated" {
		t.Skip("hosted isolated load job only")
	}
	for _, users := range []int{50, 100, 1000} {
		t.Run(fmt.Sprint(users), func(t *testing.T) {
			runOrderBurst(t, users)
		})
	}
}

func runOrderBurst(t *testing.T, users int) {
	a := newApp(t, true)
	owner := a.login("samyak.rout@gmail.com")
	item := a.liveItem(owner, map[string]any{"name": "Rice", "kind": "item", "price_cents": 450, "active": true})
	a.must("PUT", "/api/v1/admin/menu/2026-12-22", owner, map[string]any{"item_ids": []string{item["id"].(string)}}, 204)
	tokens := make([]string, users)
	for i := range users {
		token := a.login(fmt.Sprintf("fixture%d@example.test", i))
		tokens[i] = token
		a.must("PUT", "/api/v1/me", token, map[string]string{"name": "Fixture", "phone": fmt.Sprintf("0400%06d", i)}, 200)
		a.must("PUT", "/api/v1/me/address", token, map[string]string{"line1": "1 Test St", "suburb": "Richmond", "postcode": "3121"}, 200)
	}
	order := map[string]any{"request_id": "same-attempt-per-user", "payment_method": "cod", "days": []any{map[string]any{"date": "2026-12-22", "lines": []any{map[string]any{"item_id": item["id"], "qty": 1}}}}}
	ids := make([]string, users)
	elapsed := make([]time.Duration, users)
	gate := make(chan struct{})
	var group sync.WaitGroup
	for i, token := range tokens {
		group.Go(func() {
			<-gate
			start := time.Now()
			status, result, _ := a.do("POST", "/api/v1/orders", token, order)
			elapsed[i] = time.Since(start)
			id, _ := result["id"].(string)
			if status != 201 || id == "" {
				t.Errorf("checkout %d returned %d", i, status)
				return
			}
			ids[i] = id
			if i%10 == 0 {
				code, replay, _ := a.do("POST", "/api/v1/orders", token, order)
				if code != 201 || replay["id"] != id {
					t.Errorf("retry %d did not return the original order", i)
				}
			}
		})
	}
	start := time.Now()
	close(gate)
	group.Wait()
	total := time.Since(start)
	unique := make(map[string]bool)
	for _, id := range ids {
		unique[id] = true
	}
	start = time.Now()
	queue := a.must("GET", "/api/v1/admin/queue?date=2026-12-22", owner, nil, 200)
	if len(unique) != users || len(queue["cards"].([]any)) != users {
		t.Fatal("order or queue count mismatch")
	}
	queueTime := time.Since(start)
	sort.Slice(elapsed, func(i, j int) bool { return elapsed[i] < elapsed[j] })
	percentile := func(p int) time.Duration {
		return elapsed[(users*p+99)/100-1]
	}
	t.Logf("%d checkouts + %d retries: total=%s p50=%s p95=%s p99=%s queue=%s",
		users, (users+9)/10, total, percentile(50), percentile(95), percentile(99), queueTime)
}
