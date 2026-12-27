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

func (s *Service) Assigned(ctx context.Context, id, agent string, assigned *bool) error {
	return s.pool.QueryRow(ctx, `select exists(select from chat_threads
		where id::text=$1 and state='active' and agent=$2)`, id, agent).Scan(assigned)
}
