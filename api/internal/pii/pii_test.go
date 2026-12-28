package pii_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/tesserix/tiffin-service/api/internal/pii"
)

func TestMaskers(t *testing.T) {
	t.Parallel()
	cases := []struct{ name, got, want string }{
		{"email", pii.MaskEmail("asha.kapoor@example.com"), "a***@e***.com"},
		{"short email", pii.MaskEmail("a@b.io"), "a***@b***.io"},
		{"not an email", pii.MaskEmail("nonsense"), "***"},
		{"empty email", pii.MaskEmail(""), ""},
		{"phone", pii.MaskPhone("0400 111 222"), "•••••••222"},
		{"short phone", pii.MaskPhone("12"), "••"},
		{"empty phone", pii.MaskPhone(""), ""},
		{"two names", pii.ShortName("Asha Kapoor"), "Asha K."},
		{"one name", pii.ShortName("Asha"), "Asha"},
		{"padded", pii.ShortName("  tom   walker  "), "tom W."},
		{"blank name", pii.ShortName(" "), ""},
		{"name that is an email", pii.ShortName("asha@example.com"), "a***@e***.com"},
	}
	for _, tc := range cases {
		if tc.got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, tc.got, tc.want)
		}
	}
}

func TestRedactRemovesEmailsAndPhoneNumbersFromFreeText(t *testing.T) {
	t.Parallel()
	in := `ERROR: duplicate key value violates unique constraint "users_email_key" Key (email)=(asha@example.com) already exists; call +61 400 111 222 or 0400111222`
	out := pii.Redact(in)
	for _, leak := range []string{"asha@example.com", "400 111 222", "0400111222"} {
		if strings.Contains(out, leak) {
			t.Fatalf("redacted text still contains %q: %s", leak, out)
		}
	}
	if !strings.Contains(out, "users_email_key") {
		t.Fatalf("redaction removed useful context: %s", out)
	}
	if got := pii.Redact("order 2026-12-21 total 3700"); got != "order 2026-12-21 total 3700" {
		t.Fatalf("redaction mangled harmless text: %s", got)
	}
}

func TestLogHandlerRedactsValuesErrorsAndSensitiveKeys(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	log := slog.New(pii.NewHandler(slog.NewTextHandler(&buf, nil)))
	log.With("email", "x@y.com").LogAttrs(context.Background(), slog.LevelError, "user asha@example.com failed",
		slog.String("detail", "phone 0400111222"),
		slog.String("phone", "anything"),
		slog.String("address", "1 Swan St"),
		slog.Any("err", errors.New("Key (email)=(bob@example.com) exists")),
		slog.Group("req", slog.String("name", "Asha Kapoor"), slog.String("path", "/api/v1/orders")),
	)
	out := buf.String()
	for _, leak := range []string{"x@y.com", "asha@example.com", "0400111222", "anything", "1 Swan St", "bob@example.com", "Asha Kapoor"} {
		if strings.Contains(out, leak) {
			t.Fatalf("log still contains %q:\n%s", leak, out)
		}
	}
	if !strings.Contains(out, "/api/v1/orders") {
		t.Fatalf("harmless attributes were dropped:\n%s", out)
	}
}

func TestLogHandlerRejectsUntrustedFields(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(pii.NewHandler(slog.NewJSONHandler(&buf, nil)))
	logger.With("sessionCookie", "private-fixture").Error("private-fixture",
		"payload", map[string]string{"notes": "private-fixture"},
		"err", errors.New("private-fixture"),
		slog.Group("request", "cancel_reason", "private-fixture", "path", "/api/v1/orders?token=private-fixture"))
	if strings.Contains(buf.String(), "private-fixture") {
		t.Fatal("untrusted data reached log sink")
	}
}
