package customers

import (
	"context"
	"fmt"
	"net/mail"
	"strings"

	"github.com/jackc/pgx/v5"
)

type Member struct {
	Email  string `json:"email"`
	Owner  bool   `json:"owner"`
	Chef   bool   `json:"chef"`
	Driver bool   `json:"driver"`
}

func (s *Service) Member(ctx context.Context, email string) (Member, error) {
	m := Member{Email: strings.ToLower(email)}
	err := s.pool.QueryRow(ctx, `select exists(select from admin_emails where email=$1),
		exists(select from chef_emails where email=$1),exists(select from driver_emails where email=$1)`, m.Email).
		Scan(&m.Owner, &m.Chef, &m.Driver)
	return m, err
}

func (s *Service) Team(ctx context.Context) ([]Member, error) {
	rows, err := s.pool.Query(ctx, "select email,owner,chef,driver from team_members order by email")
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Member])
}

func (s *Service) SetMember(ctx context.Context, id, email string, m Member) error {
	m.Email = strings.ToLower(strings.TrimSpace(m.Email))
	addr, err := mail.ParseAddress(m.Email)
	if err != nil || addr.Address != m.Email || strings.EqualFold(email, m.Email) || !strings.Contains(m.Email, ".") {
		return fmt.Errorf("%w: use another team member’s Google email", ErrInvalid)
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// The database rechecks the signed actor against the allowlist under the team lock.
		if _, err := tx.Exec(ctx, `select set_config('md.actor',$1,true),set_config('md.email',$2,true),set_config('md.scope','vendor',true)`, id, strings.ToLower(email)); err != nil {
			return err
		}
		var changed bool
		if err := tx.QueryRow(ctx, "select set_team_member($1,$2,$3,$4)", m.Email, m.Owner, m.Chef, m.Driver).Scan(&changed); err != nil {
			return err
		}
		if !changed {
			return ErrInvalid
		}
		return nil
	})
}
