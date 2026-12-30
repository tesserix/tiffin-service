package marketing

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"net/url"
	"regexp"

	"github.com/jackc/pgx/v5"
)

type Consent struct {
	Client    string `json:"client_id"`
	Redirect  string `json:"redirect_uri"`
	Challenge string `json:"code_challenge"`
}

func (c Config) callback(client string) string {
	raw := map[string]string{"claude": c.ClaudeCallback, "chatgpt": c.ChatGPTCallback}[client]
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Fragment != "" || u.RawQuery != "" || u.Path == "" {
		return ""
	}
	if (client == "chatgpt" && u.Host == "chatgpt.com") || (client == "claude" && (u.Host == "claude.ai" || u.Host == "claude.com")) {
		return raw
	}
	return ""
}

func (c Config) Allowed(req Consent) bool {
	challenge, err := base64.RawURLEncoding.Strict().DecodeString(req.Challenge)
	return err == nil && len(challenge) == 32 && c.Registered(req.Client, req.Redirect)
}

func (c Config) Registered(client, redirect string) bool {
	return redirect != "" && redirect == c.callback(client)
}

func digest(value string) []byte {
	b := sha256.Sum256([]byte(value))
	return b[:]
}

func (s *Service) Consent(ctx context.Context, who Actor, req Consent) (string, error) {
	if !s.Allowed(req) {
		return "", ErrInput
	}
	code := rand.Text() + rand.Text()
	err := s.owner(ctx, who, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `insert into marketing_grants(actor,client,callback,challenge,code_hash,expires)
			values($1,$2,$3,$4,$5,now()+interval '2 minutes')
			on conflict(actor,client) do update set callback=excluded.callback,challenge=excluded.challenge,
			code_hash=excluded.code_hash,token_hash=null,submissions='{}',expires=excluded.expires`, who.ID, req.Client, req.Redirect, req.Challenge, digest(code))
		return err
	})
	return code, err
}

var verifierPattern = regexp.MustCompile(`^[A-Za-z0-9._~-]{43,128}$`)

func (s *Service) Exchange(ctx context.Context, client, redirect, code, verifier string) (string, error) {
	if !verifierPattern.MatchString(verifier) || redirect == "" || redirect != s.callback(client) || code == "" {
		return "", ErrInput
	}
	token := rand.Text() + rand.Text()
	var ok bool
	err := s.Pool.QueryRow(ctx, "select marketing_exchange($1,$2,$3,$4,$5)", client, redirect, digest(code),
		base64.RawURLEncoding.EncodeToString(digest(verifier)), digest(token)).Scan(&ok)
	if err != nil || !ok {
		return "", ErrInput
	}
	return token, nil
}

func (s *Service) Principal(ctx context.Context, token string) (Actor, string, error) {
	var who Actor
	var client, redirect string
	err := s.Pool.QueryRow(ctx, "select * from marketing_principal($1)", digest(token)).Scan(&who.ID, &who.Email, &client, &redirect)
	if err != nil || redirect == "" || s.callback(client) != redirect {
		return Actor{}, "", ErrInput
	}
	return who, client, nil
}

func (s *Service) Disconnect(ctx context.Context, who Actor, client string) error {
	return s.owner(ctx, who, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "delete from marketing_grants where actor=$1 and client=$2", who.ID, client)
		return err
	})
}

// ReserveBrief bounds paid requests per grant and rejects replay before model use.
func (s *Service) ReserveBrief(ctx context.Context, who Actor, token, channel, brief string) error {
	return s.owner(ctx, who, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `update marketing_grants set submissions=array_append(submissions,$3::bytea)
			where actor=$1 and token_hash=$2 and expires>now() and cardinality(submissions)<20
			and not ($3::bytea=any(submissions))`, who.ID, digest(token), digest(channel+"\n"+brief))
		if err != nil || tag.RowsAffected() != 1 {
			return ErrConflict
		}
		return nil
	})
}
