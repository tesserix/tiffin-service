package secrets_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"github.com/tesserix/tiffin-service/api/internal/secrets"
	"github.com/tesserix/tiffin-service/api/internal/testdb"
)

func key(b byte) string { return base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{b}, 32)) }

func TestRoundTripAndCiphertextIsNotPlaintext(t *testing.T) {
	pool := testdb.New(t)
	box, err := secrets.NewBox(key(1))
	if err != nil {
		t.Fatal(err)
	}
	st := secrets.NewStore(pool, box)
	ctx := context.Background()
	if err := st.Put(ctx, "stripe_secret_key", "sk_test_abc123"); err != nil {
		t.Fatal(err)
	}
	got, err := st.Get(ctx, "stripe_secret_key")
	if err != nil || got != "sk_test_abc123" {
		t.Fatalf("get = %q, %v", got, err)
	}
	var raw []byte
	if err := pool.QueryRow(ctx, `select ciphertext from secrets where name = 'stripe_secret_key'`).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "sk_test_abc123") {
		t.Fatal("plaintext found in stored ciphertext")
	}
}

func TestPutOverwritesAndListNeverExposesValues(t *testing.T) {
	pool := testdb.New(t)
	box, _ := secrets.NewBox(key(1))
	st := secrets.NewStore(pool, box)
	ctx := context.Background()
	_ = st.Put(ctx, "stripe_secret_key", "one")
	_ = st.Put(ctx, "stripe_secret_key", "two")
	got, _ := st.Get(ctx, "stripe_secret_key")
	if got != "two" {
		t.Fatalf("get = %q, want two", got)
	}
	list, err := st.List(ctx)
	if err != nil || len(list) != 1 || list[0].Name != "stripe_secret_key" {
		t.Fatalf("list = %+v, %v", list, err)
	}
}

func TestWrongKeyCannotDecrypt(t *testing.T) {
	pool := testdb.New(t)
	a, _ := secrets.NewBox(key(1))
	b, _ := secrets.NewBox(key(2))
	ctx := context.Background()
	if err := secrets.NewStore(pool, a).Put(ctx, "stripe_secret_key", "v"); err != nil {
		t.Fatal(err)
	}
	if _, err := secrets.NewStore(pool, b).Get(ctx, "stripe_secret_key"); err == nil {
		t.Fatal("decrypting with a different key must fail")
	}
}

func TestMissingSecretAndBadNames(t *testing.T) {
	pool := testdb.New(t)
	box, _ := secrets.NewBox(key(1))
	st := secrets.NewStore(pool, box)
	ctx := context.Background()
	if _, err := st.Get(ctx, "stripe_secret_key"); !errors.Is(err, secrets.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
	for _, name := range []string{"", "Has Space", "../x", strings.Repeat("a", 65)} {
		if err := st.Put(ctx, name, "v"); !errors.Is(err, secrets.ErrInvalid) {
			t.Fatalf("name %q: err = %v, want ErrInvalid", name, err)
		}
	}
	if err := st.Put(ctx, "ok_name", ""); !errors.Is(err, secrets.ErrInvalid) {
		t.Fatalf("empty value: err = %v, want ErrInvalid", err)
	}
}

func TestBoxRejectsShortKey(t *testing.T) {
	if _, err := secrets.NewBox(base64.StdEncoding.EncodeToString([]byte("short"))); err == nil {
		t.Fatal("a key that is not 32 bytes must be rejected")
	}
}
