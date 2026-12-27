package dispatch

import (
	"context"
	"errors"
	"testing"
	"time"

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

type parallelQueue struct {
	started chan string
	release chan struct{}
}

func (q *parallelQueue) SendMessage(ctx context.Context, in *sqs.SendMessageInput, _ ...func(*sqs.Options)) (*sqs.SendMessageOutput, error) {
	q.started <- *in.MessageGroupId
	select {
	case <-q.release:
		return &sqs.SendMessageOutput{}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func TestIndependentStreamsOverlap(t *testing.T) {
	pool := testdb.New(t)
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	if _, err := pool.Exec(ctx, `insert into delivery_outbox(stream,payload) values ('a','{}'),('a','{}'),('b','{}')`); err != nil {
		t.Fatal(err)
	}
	q := &parallelQueue{make(chan string, 3), make(chan struct{})}
	s := &Service{pool: pool, client: q, url: "fixture"}
	done := make(chan error, 1)
	go func() { done <- s.Flush(ctx, 2) }()
	seen := map[string]bool{}
	for range 2 {
		select {
		case stream := <-q.started:
			seen[stream] = true
		case <-ctx.Done():
			t.Fatal("unrelated order blocked by a slow stream")
		}
	}
	close(q.release)
	if err := <-done; err != nil || !seen["a"] || !seen["b"] {
		t.Fatal("expected exactly one event from each independent stream")
	}
}

type partialQueue struct{}

func (partialQueue) SendMessage(_ context.Context, in *sqs.SendMessageInput, _ ...func(*sqs.Options)) (*sqs.SendMessageOutput, error) {
	if *in.MessageGroupId == "blocked" {
		return nil, errors.New("temporarily unavailable")
	}
	return &sqs.SendMessageOutput{}, nil
}

func TestPartialFailureCommitsSuccessfulStreamOnly(t *testing.T) {
	pool := testdb.New(t)
	ctx := t.Context()
	if _, err := pool.Exec(ctx, `insert into delivery_outbox(stream,payload) values ('blocked','{}'),('blocked','{}'),('ok','{}')`); err != nil {
		t.Fatal(err)
	}
	s := &Service{pool: pool, client: partialQueue{}, url: "fixture"}
	if s.Flush(ctx, 3) == nil {
		t.Fatal("missing publish failure")
	}
	var pending, sent int
	err := pool.QueryRow(ctx, `select
		count(*) filter (where stream='blocked' and published_at is null and payload is not null),
		count(*) filter (where stream='ok' and published_at is not null and payload is null)
		from delivery_outbox`).Scan(&pending, &sent)
	if err != nil || pending != 2 || sent != 1 {
		t.Fatal("lost pending events or replayed a successful sibling")
	}
}
