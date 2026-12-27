package dispatch

import (
	"context"
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/sqs"

	"github.com/tesserix/tiffin-service/api/internal/testdb"
)

type queue struct{ keys []string }

func (q *queue) SendMessage(_ context.Context, in *sqs.SendMessageInput, _ ...func(*sqs.Options)) (*sqs.SendMessageOutput, error) {
	q.keys = append(q.keys, *in.MessageDeduplicationId)
	if len(q.keys) == 1 {
		return nil, errors.New("lost acknowledgement")
	}
	return &sqs.SendMessageOutput{}, nil
}

func TestOrderedRetry(t *testing.T) {
	pool := testdb.New(t)
	ctx := t.Context()
	if _, err := pool.Exec(ctx, `insert into delivery_outbox(stream,payload) values ('one','{}'),('one','{}')`); err != nil {
		t.Fatal(err)
	}
	q := &queue{}
	s := &Service{pool: pool, client: q, url: "fixture"}
	if s.Flush(ctx, 2) == nil {
		t.Fatal("expected failed first publish")
	}
	if err := s.Flush(ctx, 4); err != nil {
		t.Fatal(err)
	}
	if len(q.keys) != 3 || q.keys[0] != q.keys[1] || q.keys[1] == q.keys[2] {
		t.Fatal("retries must use the same deduplication key")
	}
	var count int
	if err := pool.QueryRow(ctx, "select count(*) from delivery_outbox where payload is not null or published_at is null").Scan(&count); err != nil || count != 0 {
		t.Fatal("published payload retained")
	}
}
