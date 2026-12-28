package pii

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/json"
	"io"
	"log/slog"
	"sync"
	"time"
)

type encrypted struct {
	mu  sync.Mutex
	out io.Writer
	box cipher.AEAD
}

func Encrypted(out io.Writer, key []byte) (slog.Handler, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	box, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	return &encrypted{out: out, box: box}, nil
}

func (h *encrypted) Enabled(context.Context, slog.Level) bool { return true }

func (h *encrypted) WithAttrs([]slog.Attr) slog.Handler { return h }

func (h *encrypted) WithGroup(string) slog.Handler { return h }

func (h *encrypted) Handle(_ context.Context, record slog.Record) error {
	event := safeEvent(record.Message)
	fields := map[string]any{"event": event, "level": int(record.Level)}
	record.Attrs(func(a slog.Attr) bool {
		if event == "request" && (a.Key == "status" || a.Key == "ms") && a.Value.Kind() == slog.KindInt64 {
			fields[a.Key] = a.Value.Int64()
		}
		return true
	})
	body, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	stamp := record.Time.UTC().Format(time.RFC3339Nano)
	field := "data"
	if event == "notification dispatch failed" {
		field = "alarm"
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return json.NewEncoder(h.out).Encode(map[string]any{
		"time": stamp,
		field:  h.box.Seal(nil, nil, body, []byte(stamp)),
	})
}

func safeEvent(event string) string {
	switch event {
	case "request", "panic", "request failed", "listening", "fatal", "archive failed",
		"notification dispatch failed", "notification deferred to scheduled retry", "expire chats",
		"automatic acceptance failed", "deliveries automatically accepted", "community totals unavailable",
		"report response interrupted":
		return event
	default:
		return "other"
	}
}
