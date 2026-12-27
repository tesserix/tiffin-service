package chat

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/tesserix/tiffin-service/api/internal/db"
)

var ErrQueue = errors.New("chat unavailable: accept the first waiting chat and finish your active chat before taking another")

// The ticket identifies this visit, so an old end request cannot close a reopened thread.
func (s *Service) Transition(ctx context.Context, id, user string, ticket int64, accept bool) error {
	query := `update chat_threads set agent=null,state='ended', revision=revision+1
 where id::text=$1 and agent=$2 and ticket=$3 and state='active'`
	if accept {
		query = `update chat_threads set agent=$2,state='active',revision=revision+1
 where id::text=$1 and state='waiting' and ticket=$3
 and ticket=(select min(ticket) from chat_threads where state='waiting')`
	}
	tag, err := s.pool.Exec(ctx, query, id, user, ticket)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" || err == nil && tag.RowsAffected() == 0 {
		return ErrQueue
	}
	if err == nil {
		s.hub.notify(inboxKey)
	}
	return err
}

type Event struct {
	ID      int64     `json:"id"`
	Kind    string    `json:"kind"`
	Subject string    `json:"subject"`
	Seen    bool      `json:"seen"`
	At      time.Time `json:"at"`
}

type Feed struct {
	Events   []Event `json:"events"`
	State    string  `json:"state"`
	Position int     `json:"position"`
	Waiting  int     `json:"waiting"`
}

func (s *Service) Feed(ctx context.Context, user string, staff bool) (Feed, error) {
	var f Feed
	if !staff {
		query := `select state,
 case when state='waiting' then (select count(*) from chat_threads where state in ('active','waiting') and ticket<=t.ticket) else 0 end,
 case when state='waiting' then (select count(*) from chat_threads where state='waiting' and ticket<=t.ticket) else 0 end
 from chat_threads t where user_id=$1`
		if db.CustomerScoped(ctx) {
			query = `select state, case when state='waiting' then coalesce(q.position,0) else 0 end,
 case when state='waiting' then coalesce(q.waiting,0) else 0 end
 from chat_threads left join queue_position q on true where user_id=$1`
		}
		err := s.pool.QueryRow(ctx, query, user).Scan(&f.State, &f.Position, &f.Waiting)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return f, err
		}
	}
	rows, err := s.pool.Query(ctx, `select id,kind,subject,seen,created_at from notifications where recipient=$1 and staff=$2 order by id desc limit 50`, user, staff)
	if err != nil {
		return f, err
	}
	f.Events, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Event, error) {
		var e Event
		return e, r.Scan(&e.ID, &e.Kind, &e.Subject, &e.Seen, &e.At)
	})
	return f, err
}

func (s *Service) Seen(ctx context.Context, user string, staff bool, ids []int64) error {
	_, err := s.pool.Exec(ctx, `update notifications set seen=true where recipient=$1 and staff=$2 and id=any($3) and not seen`, user, staff, ids)
	return err
}
