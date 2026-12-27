package loyalty

import (
	"context"
	"fmt"
)

// ReferralStats exposes progress without revealing other customers' identities.
type ReferralStats struct {
	Pending   int     `json:"pending_referrals"`
	Completed int     `json:"completed_referrals"`
	Points    int     `json:"referral_points"`
	Invited   bool    `json:"welcome_pending"`
	Bonuses   []int32 `json:"referral_bonuses"`
}

func (s *Service) referralStats(ctx context.Context, userID string, stats *ReferralStats) error {
	err := s.pool.QueryRow(ctx, `select count(*) filter (where qualified_at is null),
		count(qualified_at), coalesce(sum(inviter_points),0),
		exists(select from referrals where friend_id=$1 and qualified_at is null), referral_bonuses()
		from referrals where inviter_id=$1`, userID).Scan(&stats.Pending, &stats.Completed, &stats.Points, &stats.Invited, &stats.Bonuses)
	if err != nil {
		return fmt.Errorf("load referral progress: %w", err)
	}
	return nil
}
