// Package db opens the pool and applies embedded migrations.
package db

import (
	"context"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tesserix/tiffin-service/api/migrations"
)

type identity struct{ id, email, scope string }
type identityKey struct{}

func CustomerScoped(ctx context.Context) bool {
	who, _ := ctx.Value(identityKey{}).(identity)
	return who.scope == "customer"
}

func VerifiedLogin(ctx context.Context, email string) context.Context {
	return context.WithValue(ctx, identityKey{}, identity{"", strings.ToLower(strings.TrimSpace(email)), "login"})
}

func WithActor(ctx context.Context, id, email string, vendor bool) context.Context {
	scope := "customer"
	if vendor {
		scope = "vendor"
	}
	return context.WithValue(ctx, identityKey{}, identity{id, email, scope})
}

func WorkerScoped(ctx context.Context) bool {
	who, _ := ctx.Value(identityKey{}).(identity)
	return who.scope == "fulfilment"
}

func Fulfilment(ctx context.Context) context.Context {
	who, _ := ctx.Value(identityKey{}).(identity)
	if who.scope != "vendor" {
		return ctx
	}
	who.scope = "fulfilment"
	return context.WithValue(ctx, identityKey{}, who)
}

func Connect(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("parse pool configuration: %w", err)
	}
	// Every checkout overwrites all three settings, including anonymous
	// requests. A failed setup discards the connection before any query.
	cfg.PrepareConn = func(ctx context.Context, conn *pgx.Conn) (bool, error) {
		who, _ := ctx.Value(identityKey{}).(identity)
		_, err := conn.Exec(ctx, "select set_config('md.actor',$1,false),set_config('md.email',$2,false),set_config('md.scope',$3,false)", who.id, who.email, who.scope)
		return err == nil, err
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("open pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return pool, nil
}

func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	if _, err := pool.Exec(ctx, `create table if not exists schema_migrations (name text primary key)`); err != nil {
		return fmt.Errorf("create migrations table: %w", err)
	}
	names, err := fs.Glob(migrations.FS, "*.sql")
	if err != nil {
		return fmt.Errorf("list migrations: %w", err)
	}
	sort.Strings(names)
	for _, name := range names {
		var done bool
		if err := pool.QueryRow(ctx, `select exists(select 1 from schema_migrations where name = $1)`, name).Scan(&done); err != nil {
			return fmt.Errorf("check migration %s: %w", name, err)
		}
		if done {
			continue
		}
		sql, err := migrations.FS.ReadFile(name)
		if err != nil {
			return fmt.Errorf("read migration %s: %w", name, err)
		}
		err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, string(sql)); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `insert into schema_migrations (name) values ($1)`, name)
			return err
		})
		if err != nil {
			return fmt.Errorf("apply migration %s: %w", name, err)
		}
	}
	return nil
}

// ArchiveWorker grants access only to the transactional order archive queue.
func ArchiveWorker(ctx context.Context) context.Context {
	return context.WithValue(ctx, identityKey{}, identity{"", "", "archive"})
}

// DeliveryWorker is limited to the notification outbox.
func DeliveryWorker(ctx context.Context) context.Context {
	return context.WithValue(ctx, identityKey{}, identity{"", "", "delivery"})
}

// AcceptanceWorker enables only the scheduled transition of due deliveries.
func AcceptanceWorker(ctx context.Context) context.Context {
	return context.WithValue(ctx, identityKey{}, identity{"", "", "acceptance"})
}

// MarketingWorker allows only approved delivery claims and receipts.
func MarketingWorker(ctx context.Context) context.Context {
	return context.WithValue(ctx, identityKey{}, identity{"", "", "marketing"})
}

func MarketingClients(ctx context.Context) context.Context {
	return context.WithValue(ctx, identityKey{}, identity{"", "", "marketing_clients"})
}

// ReleaseIdle returns database slots before Lambda freezes the process.
// An acquired connection belongs to another operation and must not be closed.
func ReleaseIdle(pool *pgxpool.Pool) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	for _, idle := range pool.AcquireAllIdle(ctx) {
		_ = idle.Hijack().Close(ctx)
	}
}
