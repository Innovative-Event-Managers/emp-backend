// Package migrator applies the database migrations.
package migrator

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
)

// The lock wait is 150 seconds, because goose takes the retry period in seconds.
// The startup probe permits 180 seconds for the first ping, the lock wait and
// the migrations together.
const (
	migrateTimeout   = 165 * time.Second
	lockRetrySeconds = 2
	lockRetries      = 75
)

//go:embed ddls/*/*.sql
var ddls embed.FS

// yearFS lets goose find the files in the year folders, because goose reads only one folder.
type yearFS struct{ embed.FS }

var _ fs.GlobFS = yearFS{}

func (f yearFS) Glob(pattern string) ([]string, error) {
	return fs.Glob(f.FS, "ddls/*/"+pattern)
}

// Migrator applies the migrations to the database of its pool.
type Migrator struct {
	pool *pgxpool.Pool
}

// New makes a Migrator for the pool.
func New(pool *pgxpool.Pool) *Migrator {
	return &Migrator{pool: pool}
}

// Up applies the new migrations. A PostgreSQL advisory lock makes sure
// that only one copy of the service changes the database at a time.
func (m *Migrator) Up(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, migrateTimeout)
	defer cancel()

	provider, err := m.provider()
	if err != nil {
		return err
	}
	defer func() {
		if err := provider.Close(); err != nil {
			slog.WarnContext(ctx, "close the migration connection", "error", err)
		}
	}()

	results, err := provider.Up(ctx)
	if err != nil {
		return fmt.Errorf("apply the migrations: %w", err)
	}
	for _, r := range results {
		slog.InfoContext(ctx, "migration applied", "version", r.Source.Version, "duration", r.Duration.String())
	}
	return nil
}

// provider makes the goose provider. The caller closes it, and that closes its connection.
func (m *Migrator) provider() (*goose.Provider, error) {
	locker, err := lock.NewPostgresSessionLocker(lock.WithLockTimeout(lockRetrySeconds, lockRetries))
	if err != nil {
		return nil, fmt.Errorf("make the lock: %w", err)
	}

	db := stdlib.OpenDBFromPool(m.pool)
	provider, err := goose.NewProvider(goose.DialectPostgres, db, yearFS{FS: ddls}, goose.WithSessionLocker(locker))
	if err != nil {
		return nil, errors.Join(fmt.Errorf("prepare the migrations: %w", err), db.Close())
	}
	return provider, nil
}
