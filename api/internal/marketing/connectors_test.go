package marketing

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/tesserix/tiffin-service/api/internal/testdb"
)

func TestConsentBoundToOwnerClientAndVerifier(t *testing.T) {
	ctx := context.Background()
	s := Service{Pool: testdb.New(t), Config: Config{ChatGPTCallback: "https://chatgpt.com/connector/oauth/fixture"}}
	who := Actor{Email: "owner@example.test"}
	if err := s.Pool.QueryRow(ctx, "insert into users(email) values($1) returning id", who.Email).Scan(&who.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Pool.Exec(ctx, "insert into admin_emails values($1)", who.Email); err != nil {
		t.Fatal(err)
	}
	verifier := strings.Repeat("x", 52)
	hash := sha256.Sum256([]byte(verifier))
	req := Consent{Client: "chatgpt", Redirect: s.ChatGPTCallback, Challenge: base64.RawURLEncoding.EncodeToString(hash[:])}
	code, err := s.Consent(ctx, who, req)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Exchange(ctx, req.Client, req.Redirect, code, strings.Repeat("y", 52)); err == nil {
		t.Fatal("wrong verifier allowed")
	}
	token, err := s.Exchange(ctx, req.Client, req.Redirect, code, verifier)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Exchange(ctx, req.Client, req.Redirect, code, verifier); err == nil {
		t.Fatal("code reused")
	}
	if actor, client, err := s.Principal(ctx, token); err != nil || actor != who || client != req.Client {
		t.Fatal("unexpected principal")
	}
	if err := s.Disconnect(ctx, who, req.Client); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Principal(ctx, token); err == nil {
		t.Fatal("revocation ignored")
	}
}
