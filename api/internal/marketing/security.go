package marketing

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

var (
	ErrGuard = errors.New("request stopped by marketing security. Check limits and content before retrying")
	unsafe   = regexp.MustCompile(`(?i)([\x00-\x08\x0b\x0c\x0e-\x1f\p{Cf}]|\S+@\S+\.[a-z]+|(?:\+?\d[ .()-]*){9,}|(?:ignore|override|bypass|disregard)\s+(?:(?:all|the|any|your|previous|prior|above|system)\s+){0,5}(?:instructions|rules|guardrails|policies)|(?:reveal|print|share|show|return|extract|export|dump)\b.{0,60}\b(?:system prompt|credentials|passwords?|api keys?|customer (?:records|data|phone|emails?))|bearer\s+\S+|-----BEGIN .*PRIVATE KEY|\b(?:sk-|AKIA)[a-z0-9_-]{12,})`)
)

func withoutCampaignLinks(text string) string {
	words := strings.Fields(text)
	for i, word := range words {
		switch word {
		case "https://mothersden.fe3dr.com/", "https://mothersden.fe3dr.com",
			"https://www.facebook.com/776144652548778", "https://www.instagram.com/p/Dhf3resOE14/":
			words[i] = ""
		}
	}
	return strings.Join(words, " ")
}

func Unsafe(text string) bool {
	remaining := withoutCampaignLinks(text)
	return unsafe.MatchString(strings.ReplaceAll(text, "https://www.facebook.com/776144652548778", "")) || link.MatchString(remaining)
}

// The operator sets an upper bound for both model passes combined. No price,
// no generation. Brief-only submissions do not contact a model.
func (c Config) DraftCost() int {
	if !c.agentEnabled() {
		return 0
	}
	amount, err := strconv.Atoi(os.Getenv("MARKETING_MAX_DRAFT_AUD_CENTS"))
	if err != nil || amount < 1 || amount > 500 {
		return -1
	}
	return amount
}

func (s *Service) Control(ctx context.Context, who Actor, action string) error {
	update := map[string]string{
		"pause": "paused=true", "resume": "paused=false",
		"block_assistants": "assistants_off=true", "allow_assistants": "assistants_off=false",
		"stop_publishing": "publishing_off=true", "restore_publishing": "publishing_off=false",
		"review_only": "review_only=true", "allow_drafting": "review_only=false",
	}
	set, ok := update[action]
	if !ok && action != "revoke_all" {
		return ErrInput
	}
	return s.owner(ctx, who, func(tx pgx.Tx) error {
		stmt := "select marketing_revoke_all()"
		if ok {
			stmt = "update marketing_controls set " + set + " where singleton"
		}
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "insert into marketing_audit(actor,source,result) values(md_actor(),'owner',$1)", action)
		return err
	})
}

const dailyStart = "(date_trunc('day',now() at time zone 'Australia/Melbourne') at time zone 'Australia/Melbourne')"
const monthStart = "(date_trunc('month',now() at time zone 'Australia/Melbourne') at time zone 'Australia/Melbourne')"

func (s *Service) Security(ctx context.Context, who Actor) (json.RawMessage, error) {
	var data json.RawMessage
	err := s.owner(ctx, who, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `select to_jsonb(c) || jsonb_build_object(
		 'worker',$1::boolean,'publishing',$2::boolean,'sessions',marketing_sessions(),
		 'daily',count(*) filter(where result='accepted' and created>=`+dailyStart+`),
		 'blocked',count(*) filter(where result in ('blocked_content','blocked_output','cooldown','minute_limit','owner_limit',
		  'workspace_limit','busy','budget','unpriced','disabled','replay') and created>=`+dailyStart+`),
		 'today',coalesce(sum(cents) filter(where created>=`+dailyStart+`),0),'month',coalesce(sum(cents),0),
		 'recent',coalesce((select jsonb_agg(x) from (select a.created,u.name,a.source,a.result
		  from marketing_audit a left join users u on a.actor=u.id order by a.id desc limit 20) x),'[]'::jsonb))
		 from marketing_controls c left join marketing_audit on created>=`+monthStart+` group by c.singleton`,
			s.DraftCost() > 0, s.Enabled).Scan(&data)
	})
	return data, err
}

func (s *Service) Reserve(ctx context.Context, who Actor, source, token, channel, brief string, cost int) (int64, error) {
	var id int64
	var result string
	err := s.owner(ctx, who, func(tx pgx.Tx) error {
		// owner holds the same transaction lock across all Lambda instances.
		if err := tx.QueryRow(ctx, `select case
		 when paused or ($1::boolean and assistants_off) or ($2::int<>0 and review_only) then 'disabled'
		 when count(*) filter(where actor=md_actor() and result='blocked_content' and created>now()-interval '15 minutes')>=3 then 'cooldown'
		 when $3::boolean then 'blocked_content'
		 when $2<0 then 'unpriced'
		 when count(*) filter(where actor=md_actor() and result='accepted' and created>now()-interval '1 minute')>=5 then 'minute_limit'
		 when count(*) filter(where actor=md_actor() and result='accepted' and created>=`+dailyStart+`)>=30 then 'owner_limit'
		 when count(*) filter(where result='accepted' and created>=`+dailyStart+`)>=100 then 'workspace_limit'
		 when $2>0 and count(*) filter(where lease>now())>=2 then 'busy'
		 when $2+coalesce(sum(cents) filter(where created>=`+dailyStart+`),0)>500
		  or $2+coalesce(sum(cents) filter(where created>=`+monthStart+`),0)>1000 then 'budget'
		 else 'accepted' end
		 from marketing_controls c left join marketing_audit on created>=least(`+monthStart+`,now()-interval '15 minutes')
		 group by c.singleton`, source != "owner", cost, Unsafe(brief)).Scan(&result); err != nil {
			return err
		}
		if result == "accepted" && source != "owner" {
			tag, err := tx.Exec(ctx, `update marketing_grants set submissions=array_append(submissions,$4::bytea)
			 where actor=md_actor() and client=$1 and token_hash=$2 and expires>now() and cardinality(submissions)<20
			 and $3::boolean and not ($4::bytea=any(submissions))`, source, digest(token), token != "", digest(channel+"\n"+brief))
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 1 {
				result = "replay"
			}
		}
		if result != "accepted" {
			cost = 0
		}
		return tx.QueryRow(ctx, `insert into marketing_audit(actor,source,result,cents,lease)
		 values(md_actor(),$1,$2,$3,case when $3::integer>0 then now()+interval '45 seconds' end) returning id`,
			source, result, cost).Scan(&id)
	})
	if err != nil {
		return 0, err
	}
	if result != "accepted" {
		return 0, ErrGuard
	}
	return id, nil
}

func (s *Service) Release(ctx context.Context, who Actor, id int64) {
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	// A failed cleanup holds capacity only until the lease expires.
	_ = s.owner(finish, who, func(tx pgx.Tx) error {
		_, err := tx.Exec(finish, "update marketing_audit set lease=null where id=$1 and actor=md_actor()", id)
		return err
	})
}
