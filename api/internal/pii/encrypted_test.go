package pii

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
)

func TestEncryptedLogsOnlyCarryApprovedValues(t *testing.T) {
	key := bytes.Repeat([]byte{4}, 32)
	var out bytes.Buffer
	h, err := Encrypted(&out, key)
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(h).With("name", "Asha")
	for range 2 {
		log.Info("request", "status", 200, "address", "9 Secret St", "err", "raw details")
	}
	block, _ := aes.NewCipher(key)
	box, _ := cipher.NewGCMWithRandomNonce(block)
	decoder := json.NewDecoder(&out)
	var previous []byte
	for range 2 {
		var entry struct {
			Time string `json:"time"`
			Data []byte `json:"data"`
		}
		if err := decoder.Decode(&entry); err != nil || entry.Time == "" || bytes.Equal(previous, entry.Data) {
			t.Fatal("missing timestamp or repeated ciphertext")
		}
		b, err := box.Open(nil, nil, entry.Data, []byte(entry.Time))
		if err != nil || !strings.Contains(string(b), "request") || strings.ContainsAny(string(b), "AS9") || strings.Contains(string(b), "raw details") {
			t.Fatal("unexpected encrypted payload")
		}
		if _, err := box.Open(nil, nil, entry.Data, []byte("altered")); err == nil {
			t.Fatal("timestamp not authenticated")
		}
		previous = entry.Data
	}
}
