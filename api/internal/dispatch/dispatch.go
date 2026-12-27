// Package dispatch publishes committed events in per-conversation or per-order order.
package dispatch

import (
	"context"
	"errors"
	"strconv"
	"sync"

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

type event struct {
	id           int64
	stream, body string
}

// Flush locks only the first unpublished row per stream. Independent sends
// share a transaction, but only the caller uses its database connection.
func (s *Service) Flush(ctx context.Context, limit int) error {
	ctx = db.DeliveryWorker(ctx)
	for limit > 0 {
		var count int
		var sendErr error
		err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `select id,stream,payload::text from delivery_outbox a
				where published_at is null and not exists(select from delivery_outbox b
				where b.stream=a.stream and b.id<a.id and b.published_at is null)
				order by id limit $1 for update skip locked`, min(limit, 4))
			if err != nil {
				return err
			}
			batch, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (event, error) {
				var e event
				err := row.Scan(&e.id, &e.stream, &e.body)
				return e, err
			})
			if err != nil {
				return err
			}
			count = len(batch)
			results := make([]error, count)
			var group sync.WaitGroup
			for i, e := range batch {
				group.Go(func() {
					_, results[i] = s.client.SendMessage(ctx, &sqs.SendMessageInput{
						QueueUrl:               &s.url,
						MessageBody:            &e.body,
						MessageGroupId:         &e.stream,
						MessageDeduplicationId: aws.String(e.stream + "-" + strconv.FormatInt(e.id, 10)),
					})
				})
			}
			group.Wait()
			var sent []int64
			for i, err := range results {
				if err == nil {
					sent = append(sent, batch[i].id)
				}
			}
			sendErr = errors.Join(results...)
			if len(sent) == 0 {
				return nil
			}
			_, err = tx.Exec(ctx, "update delivery_outbox set published_at=now(),payload=null where id=any($1)", sent)
			return err
		})
		if err != nil {
			return err
		}
		if count == 0 || sendErr != nil {
			return sendErr
		}
		limit -= count
	}
	return nil
}
