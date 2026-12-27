package orders

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/tesserix/tiffin-service/api/internal/db"
)

type ArchiveStore interface {
	Put(context.Context, string, string, io.Reader) error
}

// Archive retries pending revisions at deterministic keys. No S3 operation is
// part of checkout. A failed upload leaves the row eligible for another run.
func (s *Service) Archive(ctx context.Context, store ArchiveStore) error {
	ctx = db.ArchiveWorker(ctx)
	rows, err := s.pool.Query(ctx, `select revision,order_id::text,document from order_audit
		where archived_at is null order by revision limit 20`)
	if err != nil {
		return err
	}
	type entry struct {
		Revision int64
		ID       string
		Body     []byte
	}
	entries, err := pgx.CollectRows(rows, pgx.RowToStructByPos[entry])
	if err != nil {
		return err
	}
	for _, e := range entries {
		prefix := "orders/" + e.ID + "/"
		if err := store.Put(ctx, fmt.Sprintf("%s%d.json", prefix, e.Revision), "application/json", bytes.NewReader(e.Body)); err != nil {
			return err
		}
		var doc struct {
			Issued  time.Time `json:"issued_at"`
			Invoice *snapshot `json:"invoice"`
		}
		if err := json.Unmarshal(e.Body, &doc); err != nil {
			return err
		}
		if doc.Invoice != nil {
			data, err := doc.Invoice.pdf(e.ID, doc.Issued)
			if err != nil {
				return err
			}
			if err := store.Put(ctx, prefix+"invoice.pdf", "application/pdf", bytes.NewReader(data)); err != nil {
				return err
			}
		}
		if _, err := s.pool.Exec(ctx, "update order_audit set archived_at=now() where revision=$1 and archived_at is null", e.Revision); err != nil {
			return err
		}
	}
	return nil
}

type Record struct {
	ID       string    `json:"id"`
	Customer string    `json:"customer"`
	Placed   time.Time `json:"placed"`
	Method   string    `json:"method"`
	Invoiced bool      `json:"invoiced"`
	Amount   int       `json:"amount"`
	Archived bool      `json:"archived"`
}

func (s *Service) Report(ctx context.Context, days int) ([]Record, error) {
	rows, err := s.pool.Query(ctx, `select o.id::text,o.user_id::text,o.created_at,o.payment_method,
		i.order_id is not null, coalesce((select sum(total_cents) from order_days d
		where d.order_id=o.id and d.status='delivered'),0)+case when i.order_id is not null then o.owed_applied_cents else 0 end,
		(select bool_and(a.archived_at is not null) from order_audit a where a.order_id=o.id)
		from orders o left join invoices i on i.order_id=o.id
		where o.created_at>=now()-make_interval(days=>$1) order by o.created_at desc`, days)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Record])
}

func (s *Service) Export(ctx context.Context, action string) error {
	_, err := s.pool.Exec(ctx, "insert into order_exports(action) values($1)", action)
	return err
}

func (s *Service) Audit(ctx context.Context, days int) ([][]string, error) {
	rows, err := s.pool.Query(ctx, `select recorded_at::text,coalesce(actor::text,'system'),order_id::text,
		revision::text,coalesce(archived_at::text,'pending'),document::text from order_audit
		where recorded_at>=now()-make_interval(days=>$1)
		union all select recorded_at::text,actor::text,'','','',action from order_exports
		where recorded_at>=now()-make_interval(days=>$1) order by 1 desc`, days)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) ([]string, error) {
		r := make([]string, 6)
		return r, row.Scan(&r[0], &r[1], &r[2], &r[3], &r[4], &r[5])
	})
}
