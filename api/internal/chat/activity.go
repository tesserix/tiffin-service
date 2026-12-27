package chat

import (
	"context"
	"time"
)

// The guarded update serializes expiry with sends and manual completion.
func (s *Service) Expire(ctx context.Context, now time.Time) error {
	tag, err := s.pool.Exec(ctx, `update chat_threads set agent=null,state='ended',revision=revision+1
 where state='active' and reply_due <= $1`, now)
	if err == nil && tag.RowsAffected() > 0 {
		s.hub.notify(inboxKey)
	}
	return err
}

// Empty threadID means the authenticated customer's own thread.
// Only the assigned staff member can participate on the team route.
func (s *Service) Typing(ctx context.Context, user, threadID string, value *bool) (bool, error) {
	scope := "user_id=$1"
	args := []any{user}
	own, peer := "customer_typing_until", "agent_typing_until"
	if threadID != "" {
		scope = "agent=$1 and id::text=$2"
		args = append(args, threadID)
		own, peer = peer, own
	}
	if value != nil {
		deadline := "null"
		if *value {
			deadline = "now()+interval '4 seconds'"
		}
		_, err := s.pool.Exec(ctx, "update chat_threads set "+own+"="+deadline+" where state='active' and "+scope, args...)
		return false, err
	}
	var typing bool
	err := s.pool.QueryRow(ctx, "select exists(select from chat_threads where state='active' and "+scope+" and "+peer+">now())", args...).Scan(&typing)
	return typing, err
}

// A new visit gets a separate room even when it reuses the same conversation.
func (s *Service) LiveRoom(ctx context.Context, id, actor string, staff bool) (string, error) {
	var room string
	err := s.pool.QueryRow(ctx, `select id::text||'-'||ticket::text from chat_threads
		where id::text=$1 and state='active' and (case when $3 then agent else user_id end)=$2`, id, actor, staff).Scan(&room)
	return room, err
}

type Receipt struct {
	Delivered int64 `json:"delivered"`
	Read      int64 `json:"read"`
}

func (s *Service) PeerReceipt(ctx context.Context, id, role string) (Receipt, error) {
	var r Receipt
	query := "select owner_delivered_seq,owner_read_seq from chat_threads where id::text=$1"
	if role == Owner {
		query = "select customer_delivered_seq,customer_read_seq from chat_threads where id::text=$1"
	}
	err := s.pool.QueryRow(ctx, query, id).Scan(&r.Delivered, &r.Read)
	r.Delivered = max(r.Read, r.Delivered)
	return r, err
}

func (s *Service) MarkDelivered(ctx context.Context, id, role string, seq int64) error {
	col := "customer_delivered_seq"
	if role == Owner {
		col = "owner_delivered_seq"
	}
	_, err := s.pool.Exec(ctx, "update chat_threads set "+col+"=greatest("+col+",least(last_seq,$2)) where id::text=$1", id, seq)
	return err
}
