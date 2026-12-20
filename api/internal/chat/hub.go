package chat

import (
	"context"
	"sync"
	"time"
)

// hub wakes long-polling readers in this process; a multi-instance deployment needs Postgres LISTEN/NOTIFY behind the same interface.
type hub struct {
	mu      sync.Mutex
	waiters map[string]map[chan struct{}]struct{}
}

func newHub() *hub { return &hub{waiters: map[string]map[chan struct{}]struct{}{}} }

func (h *hub) subscribe(key string) (<-chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	h.mu.Lock()
	if h.waiters[key] == nil {
		h.waiters[key] = map[chan struct{}]struct{}{}
	}
	h.waiters[key][ch] = struct{}{}
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		delete(h.waiters[key], ch)
		if len(h.waiters[key]) == 0 {
			delete(h.waiters, key)
		}
		h.mu.Unlock()
	}
}

func (h *hub) notify(keys ...string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, k := range keys {
		for ch := range h.waiters[k] {
			select {
			case ch <- struct{}{}:
			default:
			}
		}
	}
}

// poll subscribes before checking so a message landing between the check and the wait is never missed.
func poll[T any](ctx context.Context, h *hub, key string, wait time.Duration, fetch func() (T, bool, error)) (T, error) {
	ch, cancel := h.subscribe(key)
	defer cancel()
	timer := time.NewTimer(wait)
	defer timer.Stop()
	for {
		v, ready, err := fetch()
		if err != nil || ready || wait <= 0 {
			return v, err
		}
		select {
		case <-ch:
		case <-timer.C:
			v, _, err = fetch()
			return v, err
		case <-ctx.Done():
			return v, ctx.Err()
		}
	}
}
