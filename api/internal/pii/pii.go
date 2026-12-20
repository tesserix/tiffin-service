// Package pii masks personal data for responses and scrubs it from logs.
package pii

import (
	"context"
	"log/slog"
	"regexp"
	"strings"
)

var (
	emailRe = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
	phoneRe = regexp.MustCompile(`\+?\d[\d ()\-]{7,}\d`)

	isoDateRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

	sensitiveKeys = map[string]bool{
		"email": true, "phone": true, "name": true, "address": true, "address_text": true, "line1": true,
		"suburb": true, "postcode": true, "instructions": true, "comment": true, "customer": true, "token": true, "authorization": true,
	}
)

func MaskEmail(e string) string {
	if e == "" {
		return ""
	}
	local, domain, ok := strings.Cut(e, "@")
	host, tld, dot := strings.Cut(domain, ".")
	if !ok || local == "" || !dot || host == "" {
		return "***"
	}
	return local[:1] + "***@" + host[:1] + "***." + tld
}

func digitOnly(r rune) rune {
	if r >= '0' && r <= '9' {
		return r
	}
	return -1
}

func MaskPhone(p string) string {
	digits := strings.Map(digitOnly, p)
	if digits == "" {
		return ""
	}
	if len(digits) <= 3 {
		return strings.Repeat("•", len(digits))
	}
	return strings.Repeat("•", len(digits)-3) + digits[len(digits)-3:]
}

// ShortName keeps the first name and the initial of the last, e.g. "Asha K.".
func ShortName(n string) string {
	if strings.Contains(n, "@") {
		return MaskEmail(strings.TrimSpace(n))
	}
	parts := strings.Fields(n)
	switch len(parts) {
	case 0:
		return ""
	case 1:
		return parts[0]
	}
	last := []rune(parts[len(parts)-1])
	return parts[0] + " " + strings.ToUpper(string(last[0])) + "."
}

func Redact(s string) string {
	s = emailRe.ReplaceAllString(s, "[email]")
	return phoneRe.ReplaceAllStringFunc(s, func(m string) string {
		if isoDateRe.MatchString(m) || len(strings.Map(digitOnly, m)) < 9 {
			return m
		}
		return "[phone]"
	})
}

type handler struct{ inner slog.Handler }

// NewHandler wraps a slog handler so no email, phone or sensitive attribute reaches the log sink.
func NewHandler(inner slog.Handler) slog.Handler { return handler{inner} }

func (h handler) Enabled(ctx context.Context, l slog.Level) bool { return h.inner.Enabled(ctx, l) }

func (h handler) Handle(ctx context.Context, r slog.Record) error {
	clean := slog.NewRecord(r.Time, r.Level, Redact(r.Message), r.PC)
	r.Attrs(func(a slog.Attr) bool {
		clean.AddAttrs(scrub(a))
		return true
	})
	return h.inner.Handle(ctx, clean)
}

func (h handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	out := make([]slog.Attr, len(attrs))
	for i, a := range attrs {
		out[i] = scrub(a)
	}
	return handler{h.inner.WithAttrs(out)}
}

func (h handler) WithGroup(name string) slog.Handler { return handler{h.inner.WithGroup(name)} }

func scrub(a slog.Attr) slog.Attr {
	if sensitiveKeys[strings.ToLower(a.Key)] {
		return slog.String(a.Key, "[redacted]")
	}
	v := a.Value.Resolve()
	switch v.Kind() {
	case slog.KindGroup:
		attrs := v.Group()
		out := make([]any, len(attrs))
		for i, ga := range attrs {
			out[i] = scrub(ga)
		}
		return slog.Group(a.Key, out...)
	case slog.KindString:
		return slog.String(a.Key, Redact(v.String()))
	case slog.KindAny:
		if err, ok := v.Any().(error); ok {
			return slog.String(a.Key, Redact(err.Error()))
		}
		return slog.String(a.Key, Redact(v.String()))
	}
	return slog.Attr{Key: a.Key, Value: v}
}
