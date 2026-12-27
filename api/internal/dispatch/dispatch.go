// Package dispatch publishes committed events in per-conversation or per-order order.
package dispatch

import (
	"context"
	"errors"
	"strconv"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tesserix/tiffin-service/api/internal/db"
)

type sender interface {
	SendMessage(context.Context, *sqs.SendMessageInput, ...func(*sqs.Options)) (*sqs.SendMessageOutput, error)
}

type Service struct {
	pool   *pgxpool.Pool
	client sender
	url    string
}

func New(ctx context.Context, pool *pgxpool.Pool, url string) (*Service, error) {
	cfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, err
	}
	return &Service{pool: pool, client: sqs.NewFromConfig(cfg), url: url}, nil
}

// Flush holds only an outbox row while awaiting SQS. A concurrent invocation
// may dispatch unrelated streams, but cannot overtake a pending predecessor.
func (s *Service) Flush(ctx context.Context, limit int) error {
	ctx = db.DeliveryWorker(ctx)
	for range limit {
		err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
			var id int64
			var stream, body string
			err := tx.QueryRow(ctx, `select id,stream,payload::text from delivery_outbox a
				where published_at is null and not exists(select from delivery_outbox b
				where b.stream=a.stream and b.id<a.id and b.published_at is null)
				order by id limit 1 for update skip locked`).Scan(&id, &stream, &body)
			if err != nil {
				return err
			}
			_, err = s.client.SendMessage(ctx, &sqs.SendMessageInput{
				QueueUrl:               &s.url,
				MessageBody:            &body,
				MessageGroupId:         &stream,
				MessageDeduplicationId: aws.String(stream + "-" + strconv.FormatInt(id, 10)),
			})
			if err != nil {
				return err
			}
			_, err = tx.Exec(ctx, "update delivery_outbox set published_at=now(),payload=null where id=$1", id)
			return err
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
	}
	return nil
}
