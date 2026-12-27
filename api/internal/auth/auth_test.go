package auth_test

import (
	"testing"
	"time"

	"github.com/tesserix/tiffin-service/api/internal/auth"
)

const key = "0123456789abcdef0123456789abcdef"

func TestIssueVerifyRoundTrip(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	s, _ := auth.NewSigner(key, func() time.Time { return now })
	tok, _ := s.Issue("u1", "a@x.com", time.Hour)
	c, err := s.Verify(tok)
	if err != nil || c.Sub != "u1" || c.Email != "a@x.com" {
		t.Fatalf("claims = %+v, %v", c, err)
	}
}

func TestRejectsExpiredTamperedAndForeignTokens(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	s, _ := auth.NewSigner(key, func() time.Time { return now })
	tok, _ := s.Issue("u1", "a@x.com", time.Hour)
	later, _ := auth.NewSigner(key, func() time.Time { return now.Add(2 * time.Hour) })
	other, _ := auth.NewSigner("ffffffffffffffffffffffffffffffff", func() time.Time { return now })
	for name, v := range map[string]func() error{
		"expired":  func() error { _, err := later.Verify(tok); return err },
		"foreign":  func() error { _, err := other.Verify(tok); return err },
		"tampered": func() error { _, err := s.Verify("x" + tok); return err },
		"garbage":  func() error { _, err := s.Verify("nope"); return err },
		"empty":    func() error { _, err := s.Verify(""); return err },
	} {
		if v() == nil {
			t.Errorf("%s token was accepted", name)
		}
	}
}

func TestShortKeyRejected(t *testing.T) {
	if _, err := auth.NewSigner("short", time.Now); err == nil {
		t.Fatal("short key must be rejected")
	}
}

func TestPictureBelongsToOneSession(t *testing.T) {
	s, _ := auth.NewSigner(key, time.Now)
	const photo = "https://lh3.googleusercontent.com/a/avatar"
	token, _ := s.IssueWithPicture("one", "one@example.test", photo, time.Hour)
	other, _ := s.Issue("two", "two@example.test", time.Hour)
	first, err := s.Verify(token)
	second, err2 := s.Verify(other)
	if err != nil || err2 != nil || first.Picture != photo || second.Picture != "" {
		t.Fatal("unexpected session picture")
	}
}
