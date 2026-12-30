// Package marketing manages Mother’s Den campaign review and publication.
package marketing

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tesserix/tiffin-service/api/internal/db"
)

var (
	ErrInput    = errors.New("check the brief, channel, post length and links. Use only approved Mother’s Den links")
	ErrConflict = errors.New("refresh the campaign and check the revision, owner approvals and destination")
	ErrOffline  = errors.New("connection unavailable. Check the integration settings or compose manually")
	ErrDelivery = errors.New("delivery is unconfirmed. Check the destination before creating another post")
	uuid        = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)
	link        = regexp.MustCompile(`(?i)[a-z]+://|[\p{L}0-9-]+\.[\p{L}]{2,}\b`)
)

type Service struct {
	Pool *pgxpool.Pool
	Config
}

type Input struct {
	Model     string     `json:"model"`
	ID        string     `json:"id"`
	Action    string     `json:"action"`
	Revision  int        `json:"revision"`
	Channel   string     `json:"channel"`
	Brief     string     `json:"brief"`
	Copy      string     `json:"copy"`
	Review    string     `json:"review"`
	Comment   string     `json:"comment"`
	Image     string     `json:"image"`
	Scheduled *time.Time `json:"scheduled"`
	Template  string     `json:"template"`
	Skill     string     `json:"skill"`
}

type Actor struct {
	ID, Email string
}

func (s *Service) owner(ctx context.Context, who Actor, fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `select set_config('md.actor',$1,true),set_config('md.email',$2,true),
			set_config('md.scope','vendor',true),pg_advisory_xact_lock(124908,13)`, who.ID, who.Email); err != nil {
			return err
		}
		var ok bool
		if err := tx.QueryRow(ctx, "select md_vendor()").Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return ErrConflict
		}
		return fn(tx)
	})
}

func (s *Service) Board(ctx context.Context, who Actor) (json.RawMessage, error) {
	var data json.RawMessage
	err := s.owner(ctx, who, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `with posts as (
			select p.id,p.revision,p.channel,p.brief,p.caption as copy,p.source,p.review,p.image,p.exported,p.destination,
				coalesce(p.scheduled<now()-interval '15 minutes',false) expired,p.scheduled,p.updated,p.state,p.receipt,marketing_ready(p.id) ready,
				p.team_version<>(select coalesce(max(id),0) from role_changes) team_changed,
				coalesce((select jsonb_agg(jsonb_build_object('revision',e.revision,'action',e.action,'name',u.name,
					'mine',e.actor=md_actor(),'comment',e.comment,'created',e.created) order by e.id)
					from marketing_events e join users u on u.id=e.actor where e.post=p.id),'[]') events
			from marketing_posts p where p.state<>'archived' order by (p.state='review') desc,p.updated desc limit 100
		) select jsonb_build_object('owners',(select count(*) from team_members where owner),
			'connections',coalesce((select jsonb_object_agg(client,expires) from marketing_grants where actor=md_actor() and token_hash is not null and expires>now()),'{}'),
			'posts',coalesce((select jsonb_agg(posts order by (state='review') desc,updated desc) from posts),'[]'))`).Scan(&data)
	})
	return data, err
}

func validCopy(channel, caption string) bool {
	limit := 3000
	if channel == "facebook" {
		limit = 400
	} else if channel != "whatsapp" {
		return false
	}
	remaining := withoutCampaignLinks(caption)
	return !link.MatchString(remaining) && len([]rune(caption)) <= limit
}

type delivery struct {
	ID, Channel, Copy, Image string
}

func (s *Service) Act(ctx context.Context, who Actor, in Input, source string) error {
	in.Comment, in.Brief, in.Copy = strings.TrimSpace(in.Comment), strings.TrimSpace(in.Brief), strings.TrimSpace(in.Copy)
	if !uuid.MatchString(in.ID) || in.Revision < 0 || len([]rune(in.Comment)) > 1000 {
		return ErrInput
	}
	if in.Action == "save" && in.Image != "" {
		if _, _, err := s.Image(ctx, in.Image); err != nil {
			return err
		}
	}
	var send delivery
	return s.owner(ctx, who, func(tx pgx.Tx) error {
		var rev int
		var ready bool
		var state, dest string
		var scheduled *time.Time
		err := tx.QueryRow(ctx, `select revision,state,marketing_ready(id),channel,caption,image,destination,scheduled
			from marketing_posts where id=$1 for update`, in.ID).Scan(&rev, &state, &ready, &send.Channel, &send.Copy, &send.Image, &dest, &scheduled)
		if errors.Is(err, pgx.ErrNoRows) {
			if in.Action != "save" || in.Revision != 0 {
				return ErrConflict
			}
		} else if err != nil {
			return err
		} else if rev != in.Revision || state != "review" {
			return ErrConflict
		}
		switch in.Action {
		case "save":
			if in.Brief == "" || len([]rune(in.Brief)) > 1000 || !validCopy(in.Channel, in.Copy) || len([]rune(in.Review)) > 1200 ||
				(in.Image != "" && !privateKey.MatchString(in.Image) && (!assetKey.MatchString(in.Image) || !s.driveEnabled())) {
				return ErrInput
			}
			dest = s.destination(in.Channel)
			if in.Scheduled != nil && (dest == "" || in.Copy == "" || !in.Scheduled.After(time.Now())) {
				return ErrInput
			}
			rev++
			_, err = tx.Exec(ctx, `insert into marketing_posts(id,revision,author,brief,channel,caption,destination,image,review,source,scheduled,team_version)
				values($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,(select coalesce(max(id),0) from role_changes))
				on conflict(id) do update set revision=excluded.revision,author=excluded.author,brief=excluded.brief,
				channel=excluded.channel,caption=excluded.caption,destination=excluded.destination,image=excluded.image,
				export_id='',exported=false,review=excluded.review,scheduled=excluded.scheduled,team_version=excluded.team_version,updated=clock_timestamp()`,
				in.ID, rev, who.ID, in.Brief, in.Channel, in.Copy, dest, in.Image, in.Review, source, in.Scheduled)
			in.Comment = in.Copy
		case "comment", "changes":
			if in.Comment == "" {
				return ErrInput
			}
		case "approve":
			if send.Copy == "" || (scheduled != nil && !scheduled.After(time.Now())) {
				return ErrConflict
			}
			in.Comment = ""
		case "archive", "handoff", "publish":
			next := "archived"
			if in.Action != "archive" {
				if !ready || scheduled != nil || dest != s.destination(send.Channel) {
					return ErrConflict
				}
				next = "handoff"
				if in.Action == "publish" {
					if dest == "" {
						return ErrConflict
					}
					next = "review"
				}
			}
			_, err = tx.Exec(ctx, `update marketing_posts set state=$2,updated=clock_timestamp(),
				scheduled=case when $3 then clock_timestamp() else scheduled end where id=$1`, in.ID, next, in.Action == "publish")
		default:
			return ErrInput
		}
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		_, err = tx.Exec(ctx, `insert into marketing_events(post,revision,actor,action,comment)
			values($1,$2,$3,$4,$5) on conflict do nothing`, in.ID, rev, who.ID, in.Action, in.Comment)
		return err
	})
}

type Job struct {
	ID       string `json:"id"`
	Revision int    `json:"revision"`
}

func (s *Service) Due(ctx context.Context) ([]Job, error) {
	rows, err := s.Pool.Query(db.MarketingWorker(ctx), "select * from marketing_due_jobs($1,$2)",
		s.destination("facebook"), s.destination("whatsapp"))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Job])
}

func (s *Service) Dispatch(ctx context.Context, item Job) error {
	if !uuid.MatchString(item.ID) || item.Revision < 1 {
		return ErrInput
	}
	var job delivery
	err := s.Pool.QueryRow(db.MarketingWorker(ctx), "select * from marketing_take($1,$2,$3,$4)",
		item.ID, item.Revision, s.destination("facebook"), s.destination("whatsapp")).
		Scan(&job.ID, &job.Channel, &job.Copy, &job.Image)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return s.deliver(ctx, job)
}

func (s *Service) deliver(ctx context.Context, job delivery) error {
	receipt, err := s.publish(ctx, job)
	if err != nil {
		receipt = ""
	}
	finish, cancel := context.WithTimeout(db.MarketingWorker(context.WithoutCancel(ctx)), 3*time.Second)
	defer cancel()
	if _, err := s.Pool.Exec(finish, "select marketing_finish($1,$2)", job.ID, receipt); err != nil || receipt == "" {
		return ErrDelivery
	}
	return nil
}
