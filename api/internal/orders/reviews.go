package orders

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/tesserix/tiffin-service/api/internal/pii"
)

var privateText = regexp.MustCompile(`(?i)@|https?://|www\.|\b[0-9]{4,}\b|\b[0-9]+\s+[[:alpha:] ]+\s+(street|st|road|rd|drive|dr|ave|avenue|lane|ln|court|ct)\b|\b(my name is|my address|gate code|order #|call me|phone number)\b`)

func publicText(value string) error {
	if len([]rune(value)) > 1000 || privateText.MatchString(value) || pii.Redact(value) != value {
		return fmt.Errorf("%w: remove personal details, contact information and links before posting", ErrInvalid)
	}
	return nil
}

// PublicReviews reads only the explicitly shared projection. Never join profiles here.
func (s *Service) PublicReviews(ctx context.Context, offset int) (json.RawMessage, error) {
	var result json.RawMessage
	err := s.pool.QueryRow(ctx, `with page as (
		select * from review_public order by posted desc,id desc limit 20 offset $1
	) select jsonb_build_object('reviews',coalesce((select jsonb_agg(to_jsonb(page)-'posted' order by posted desc,id desc) from page),'[]'),
		'total',count(*),'food',round(avg(rating),1),'chef',round(avg(chef_rating),1)) from review_public`, offset).Scan(&result)
	return result, err
}

func (s *Service) Reply(ctx context.Context, id, actor, body string) error {
	body = strings.TrimSpace(body)
	if body == "" || len(body) > 2400 {
		return ErrInvalid
	}
	if err := publicText(body); err != nil {
		return err
	}
	tag, err := s.pool.Exec(ctx, `insert into review_replies(review_id,actor,message)
		select id,$2,$3 from review_public where id::text=$1 on conflict do nothing`, id, actor, body)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("%w: review unavailable or reply already posted", ErrInvalid)
	}
	return nil
}

func (s *Service) HideReview(ctx context.Context, id string) error {
	tag, err := s.pool.Exec(ctx, "update reviews set hidden=true where id::text=$1 and shared", id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
