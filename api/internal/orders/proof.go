package orders

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

var ErrProofClosed = errors.New("receipt already submitted or delivery no longer eligible")

// Serialize with edits and cancellation. A failed upload leaves the day retryable.
func (s *Service) AttachProof(ctx context.Context, userID, dayID string, data []byte, store ArchiveStore) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		d, err := lockDay(ctx, tx, userID, dayID)
		if err != nil {
			return err
		}
		if d.paymentMethod != "payid" || d.status == "cancelled" || d.status == "delivered" {
			return ErrProofClosed
		}
		key := "private/payid/" + rand.Text() + ".jpg"
		tag, err := tx.Exec(ctx, `update order_days set payid_proof_key=$2
			where id=$1 and payid_proof_key is null`, d.orderDayID, key)
		if err != nil {
			return fmt.Errorf("attach proof: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrProofClosed
		}
		return store.Put(ctx, key, "image/jpeg", bytes.NewReader(data))
	})
}

func (s *Service) ProofKey(ctx context.Context, dayID string) (string, error) {
	var key string
	err := s.pool.QueryRow(ctx, `select payid_proof_key from order_days
		where id::text=$1 and payid_proof_key is not null`, dayID).Scan(&key)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return key, err
}
