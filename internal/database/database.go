// Package database opens the PostgreSQL pool and runs the migrations.
package database

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"time"

	"github.com/exaring/otelpgx"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
)

// Four copies in prod use 48 of the 100 connections of pg-prod. During an
// update there is one more copy, thus 60.
const (
	maxConns        = 12
	maxConnIdleTime = 5 * time.Minute
	pingTimeout     = 10 * time.Second
)

// The lock wait is 150 seconds, because goose takes the retry period in seconds.
// The startup probe permits 180 seconds for the first ping, the lock wait and
// the migrations together.
const (
	migrateTimeout   = 165 * time.Second
	lockRetrySeconds = 2
	lockRetries      = 75
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// Open makes the connection pool and makes sure that the database answers.
func Open(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		// The pgx error can contain a part of the URL, so do not return it.
		return nil, errors.New("DATABASE_URL is not a valid PostgreSQL URL")
	}
	cfg.MaxConns = maxConns
	cfg.MaxConnIdleTime = maxConnIdleTime
	// Only a query that belongs to a request gets a trace. The trace has the SQL text with $1,
	// but not the parameters. Do not add otelpgx.WithIncludeQueryParameters.
	// The trace also has the text of a database error, and that text can contain an input value.
	// Before you add a query with personal data, examine otelpgx.WithSpanErrorFilter.
	cfg.ConnConfig.Tracer = otelpgx.NewTracer(otelpgx.WithDisableConnectionDetailsInAttributes())

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("make the pool: %w", err)
	}
	pingCtx, cancel := context.WithTimeout(ctx, pingTimeout)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping: %w", err)
	}
	return pool, nil
}

// Migrate applies the new migrations. A PostgreSQL advisory lock makes sure
// that only one copy of the service changes the database at a time.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	ctx, cancel := context.WithTimeout(ctx, migrateTimeout)
	defer cancel()

	files, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		return fmt.Errorf("read the migration files: %w", err)
	}
	locker, err := lock.NewPostgresSessionLocker(lock.WithLockTimeout(lockRetrySeconds, lockRetries))
	if err != nil {
		return fmt.Errorf("make the lock: %w", err)
	}

	db := stdlib.OpenDBFromPool(pool)
	defer func() {
		if err := db.Close(); err != nil {
			slog.Warn("close the migration connection", "error", err)
		}
	}()

	provider, err := goose.NewProvider(goose.DialectPostgres, db, files, goose.WithSessionLocker(locker))
	if err != nil {
		return fmt.Errorf("prepare the migrations: %w", err)
	}
	results, err := provider.Up(ctx)
	if err != nil {
		return fmt.Errorf("apply the migrations: %w", err)
	}
	for _, r := range results {
		slog.Info("migration applied", "version", r.Source.Version, "duration", r.Duration.String())
	}
	return nil
}
