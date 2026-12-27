// Package auth issues and checks the HMAC session tokens used by both login flows.
package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

var ErrInvalidToken = errors.New("invalid or expired token")

type Claims struct {
	Sub     string `json:"sub"`
	Email   string `json:"email"`
	Picture string `json:"picture,omitempty"`
	Exp     int64  `json:"exp"`
}

type Signer struct {
	key []byte
	now func() time.Time
}

func NewSigner(key string, now func() time.Time) (*Signer, error) {
	if len(key) < 32 {
		return nil, errors.New("signing key must be at least 32 characters")
	}
	return &Signer{key: []byte(key), now: now}, nil
}

func (s *Signer) mac(payload string) []byte {
	h := hmac.New(sha256.New, s.key)
	h.Write([]byte(payload))
	return h.Sum(nil)
}

func (s *Signer) Issue(userID, email string, ttl time.Duration) (string, error) {
	return s.IssueWithPicture(userID, email, "", ttl)
}

func (s *Signer) IssueWithPicture(userID, email, picture string, ttl time.Duration) (string, error) {
	raw, err := json.Marshal(Claims{Sub: userID, Email: email, Picture: picture, Exp: s.now().Add(ttl).Unix()})
	if err != nil {
		return "", err
	}
	payload := base64.RawURLEncoding.EncodeToString(raw)
	return payload + "." + base64.RawURLEncoding.EncodeToString(s.mac(payload)), nil
}

func (s *Signer) Verify(token string) (Claims, error) {
	payload, sig, ok := strings.Cut(token, ".")
	if !ok {
		return Claims{}, ErrInvalidToken
	}
	got, err := base64.RawURLEncoding.DecodeString(sig)
	if err != nil || !hmac.Equal(got, s.mac(payload)) {
		return Claims{}, ErrInvalidToken
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return Claims{}, ErrInvalidToken
	}
	var c Claims
	if err := json.Unmarshal(raw, &c); err != nil || c.Sub == "" || s.now().Unix() >= c.Exp {
		return Claims{}, ErrInvalidToken
	}
	return c, nil
}
