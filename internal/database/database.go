// Package database opens the PostgreSQL pool.
package database

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/exaring/otelpgx"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Four copies in prod use 48 of the 100 connections of pg-prod. During an
// update there is one more copy, thus 60.
const (
	maxConns        = 12
	maxConnIdleTime = 5 * time.Minute
	pingTimeout     = 10 * time.Second
)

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
