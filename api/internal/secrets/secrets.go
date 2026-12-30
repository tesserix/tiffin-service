// Package secrets keeps product secrets AES-GCM encrypted in the product database.
package secrets

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound = errors.New("secret not set")
	ErrInvalid  = errors.New("invalid secret")
	namePattern = regexp.MustCompile(`^[a-z0-9_]{1,64}$`)
)

// Box seals values with a 32-byte data key; in AWS that key is unwrapped from KMS at startup.
type Box struct{ aead cipher.AEAD }

func NewBox(b64Key string) (*Box, error) {
	key, err := base64.StdEncoding.DecodeString(b64Key)
	if err != nil || len(key) != 32 {
		return nil, errors.New("secrets key must be 32 bytes, base64 encoded")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("init cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("init gcm: %w", err)
	}
	return &Box{aead: aead}, nil
}

func (b *Box) seal(name string, plain []byte) ([]byte, error) {
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("nonce: %w", err)
	}
	return b.aead.Seal(nonce, nonce, plain, []byte(name)), nil
}

func (b *Box) open(name string, sealed []byte) ([]byte, error) {
	n := b.aead.NonceSize()
	if len(sealed) < n {
		return nil, errors.New("ciphertext too short")
	}
	plain, err := b.aead.Open(nil, sealed[:n], sealed[n:], []byte(name))
	if err != nil {
		return nil, fmt.Errorf("decrypt: %w", err)
	}
	return plain, nil
}

type Entry struct {
	Name      string    `json:"name"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Store struct {
	pool *pgxpool.Pool
	box  *Box
}

func NewStore(pool *pgxpool.Pool, box *Box) *Store { return &Store{pool: pool, box: box} }

func (s *Store) Put(ctx context.Context, name, value string) error {
	if !namePattern.MatchString(name) {
		return fmt.Errorf("%w: name must be 1-64 chars of a-z, 0-9, _", ErrInvalid)
	}
	if value == "" {
		return fmt.Errorf("%w: value is required", ErrInvalid)
	}
	sealed, err := s.box.seal(name, []byte(value))
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `insert into secrets (name, ciphertext) values ($1, $2)
		on conflict (name) do update set ciphertext = excluded.ciphertext, updated_at = now()`, name, sealed)
	if err != nil {
		return fmt.Errorf("store secret: %w", err)
	}
	return nil
}

func (s *Store) Get(ctx context.Context, name string) (string, error) {
	var sealed []byte
	err := s.pool.QueryRow(ctx, `select ciphertext from secrets where name = $1`, name).Scan(&sealed)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("load secret: %w", err)
	}
	plain, err := s.box.open(name, sealed)
	if err != nil {
		return "", fmt.Errorf("secret %s: %w", name, err)
	}
	return string(plain), nil
}

func (s *Store) List(ctx context.Context) ([]Entry, error) {
	rows, err := s.pool.Query(ctx, `select name, updated_at from secrets order by name`)
	if err != nil {
		return nil, fmt.Errorf("list secrets: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Entry])
}

// Selected decrypts an explicit set in one statement, under the caller's RLS scope.
func (s *Store) Selected(ctx context.Context, names []string) (map[string]string, error) {
	rows, err := s.pool.Query(ctx, "select name,ciphertext from secrets where name=any($1::text[])", names)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	values := make(map[string]string)
	for rows.Next() {
		var name string
		var sealed []byte
		if err := rows.Scan(&name, &sealed); err != nil {
			return nil, err
		}
		value, err := s.box.open(name, sealed)
		if err != nil {
			return nil, err
		}
		values[name] = string(value)
	}
	return values, rows.Err()
}

// ReplacePending commits a provider credential only if its original pending
// request still exists. A competing callback or disconnect invalidates it.
func (s *Store) ReplacePending(ctx context.Context, pending, expected, name, value string) error {
	if !namePattern.MatchString(name) || value == "" || expected == "" {
		return ErrInvalid
	}
	sealed, err := s.box.seal(name, []byte(value))
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var raw []byte
		err := tx.QueryRow(ctx, "delete from secrets where name=$1 and updated_at > now()-interval '10 minutes' returning ciphertext", pending).Scan(&raw)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		plain, err := s.box.open(pending, raw)
		if err != nil || string(plain) != expected {
			return ErrInvalid
		}
		_, err = tx.Exec(ctx, `insert into secrets(name,ciphertext) values($1,$2)
			on conflict(name) do update set ciphertext=excluded.ciphertext,updated_at=now()`, name, sealed)
		return err
	})
}

func (s *Store) Disconnect(ctx context.Context, pending, name string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		for _, key := range []string{pending, name} {
			if _, err := tx.Exec(ctx, "delete from secrets where name=$1", key); err != nil {
				return err
			}
		}
		return nil
	})
}
