// Package store accesses Postgres with pgx. Queries are handwritten here;
// they can move to sqlc once the schema settles.
package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

//go:embed migrations/*.sql
var migrations embed.FS

var (
	ErrNotFound  = errors.New("not found")
	ErrNameTaken = errors.New("alias already in use in this namespace")
	ErrConflict  = errors.New("duplicate record")
)

// DBTX is what a pool and a transaction have in common.
type DBTX interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Queries runs queries on the pool or on a transaction.
type Queries struct{ db DBTX }

type Store struct {
	*Queries
	pool *pgxpool.Pool
}

// Open connects to Postgres. When schema is not empty, every connection uses
// it as its search_path, so the gateway's tables (and goose's version table)
// live in that schema instead of public. This lets several apps share one
// database, each with its own schema and user. The schema is created if it
// does not exist yet.
func Open(ctx context.Context, url, schema string) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	if schema != "" {
		cfg.ConnConfig.RuntimeParams["search_path"] = pgx.Identifier{schema}.Sanitize()
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("connecting to Postgres: %w", err)
	}
	if schema != "" {
		if err := ensureSchema(ctx, pool, schema); err != nil {
			pool.Close()
			return nil, err
		}
	}
	return &Store{Queries: &Queries{db: pool}, pool: pool}, nil
}

// ensureSchema creates the schema when it is missing. It checks first, so a
// user that owns an existing schema but cannot create schemas still starts.
func ensureSchema(ctx context.Context, pool *pgxpool.Pool, schema string) error {
	var exists bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_namespace WHERE nspname = $1)`, schema).Scan(&exists); err != nil {
		return fmt.Errorf("checking schema %q: %w", schema, err)
	}
	if exists {
		return nil
	}
	if _, err := pool.Exec(ctx, "CREATE SCHEMA "+pgx.Identifier{schema}.Sanitize()); err != nil {
		return fmt.Errorf("creating schema %q: %w", schema, err)
	}
	return nil
}

func (s *Store) Close() { s.pool.Close() }

// PoolStat exposes the connection pool statistics for metrics.
func (s *Store) PoolStat() *pgxpool.Stat { return s.pool.Stat() }

// Migrate applies the embedded migrations with goose.
func (s *Store) Migrate(ctx context.Context) error {
	db := stdlib.OpenDBFromPool(s.pool)
	defer func(db *sql.DB) { _ = db.Close() }(db)
	goose.SetBaseFS(migrations)
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	goose.SetLogger(goose.NopLogger())
	return goose.UpContext(ctx, db, "migrations")
}

// InTx runs fn in a transaction; an error rolls everything back.
func (s *Store) InTx(ctx context.Context, fn func(q *Queries) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		return fn(&Queries{db: tx})
	})
}

func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func uniqueViolation(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505"
}
