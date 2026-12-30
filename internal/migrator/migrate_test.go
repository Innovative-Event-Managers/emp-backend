package migrator

import (
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/Innovative-Event-Managers/emp-backend/internal/database"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ddlPath = regexp.MustCompile(`^ddls/\d{4}/\d{5}_[a-z0-9_]+\.sql$`)

// TestFiles finds a file that goose would ignore, or would apply in a different order than the folders show.
func TestFiles(t *testing.T) {
	var onDisk []string
	err := fs.WalkDir(os.DirFS("."), "ddls", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if !ddlPath.MatchString(path) {
			t.Errorf("%s: the path must be ddls/YYYY/NNNNN_name.sql", path)
		}
		onDisk = append(onDisk, path)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// The pool connects only for a query, so this test needs no database.
	pool, err := pgxpool.New(t.Context(), "postgres://localhost/none")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	provider, err := New(pool).provider()
	if err != nil {
		t.Fatal(err)
	}
	defer provider.Close()

	var applied []string
	for _, s := range provider.ListSources() {
		applied = append(applied, s.Path)
	}
	// WalkDir sorts by path and goose sorts by number, so this also finds numbers that start again in a new year.
	if !slices.Equal(onDisk, applied) {
		t.Errorf("files on the disk: %v\nfiles that goose applies: %v", onDisk, applied)
	}
}

// tunnelPort is the port of "make test-db-tunnel". It is on localhost, but it goes to the shared test database.
const tunnelPort = 55433

// testDatabase is the only database name that the test accepts. The development database and the
// databases in the cluster have different names.
const testDatabase = "app_tests_only"

// isTestsOnly tells if the test can delete all data at the URL. The database must have the correct name,
// and each address that pgx can use must be on localhost and must not be the tunnel.
func isTestsOnly(url string) bool {
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		return false
	}
	for _, fallback := range cfg.Fallbacks {
		if fallback.Host != "localhost" || fallback.Port == tunnelPort {
			return false
		}
	}
	return cfg.Host == "localhost" && cfg.Port != tunnelPort && cfg.Database == testDatabase
}

func TestIsTestsOnly(t *testing.T) {
	tests := map[string]bool{
		"postgres://a:b@localhost:5432/app_tests_only":                            true,
		"postgres://a:b@db.example.com/app_tests_only":                            false,
		"postgres://a:localhost@db.example.com/app_tests_only":                    false,
		"postgres://a:b@db.example.com/app_tests_only?application_name=localhost": false,
		"postgres://a:b@localhost/app_tests_only?host=db.example.com":             false,
		"postgres://a:b@localhost,db.example.com/app_tests_only":                  false,
		"postgres://a:b@localhost:5432/app":                                       false,
		"postgres://a:b@localhost:15432/app_dev":                                  false,
		"postgres://a:b@localhost:15434":                                          false,
		"postgres://a:b@localhost/app_tests_only?dbname=app_dev":                  false,
		"not a URL localhost":                                                     false,
		"postgres://a:b@localhost:55433/app_tests_only":                           false,
		"postgres://a:b@localhost:5432,localhost:55433/app_tests_only":            false,
	}
	for url, want := range tests {
		if got := isTestsOnly(url); got != want {
			t.Errorf("isTestsOnly(%q) = %v, want %v", url, got, want)
		}
	}
}

// testPool opens the test database and makes an empty schema "public" in it.
// It deletes all data there, so it must never use a real database.
func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("TEST_DATABASE_URL is empty in CI")
		}
		t.Skip("TEST_DATABASE_URL is empty")
	}
	if !isTestsOnly(url) {
		t.Fatal("TEST_DATABASE_URL must point to the database " + testDatabase + " on localhost. Use: make test")
	}

	pool, err := database.Open(t.Context(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(t.Context(), "DROP SCHEMA public CASCADE; CREATE SCHEMA public"); err != nil {
		t.Fatal(err)
	}
	return pool
}

// TestMigrateTogether starts several copies at the same time, as the HPA can do.
func TestMigrateTogether(t *testing.T) {
	admin := testPool(t)
	ctx := t.Context()

	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			pool, err := database.Open(ctx, os.Getenv("TEST_DATABASE_URL"))
			if err != nil {
				t.Error(err)
				return
			}
			defer pool.Close()
			if err := New(pool).Up(ctx); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()

	var rows int
	if err := admin.QueryRow(ctx, "SELECT count(*) FROM platform_check").Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 1 {
		t.Fatalf("platform_check has %d rows, want 1", rows)
	}
}

// TestDown runs Up, Down and Up again. An object that stays usually makes the second Up fail,
// but IF NOT EXISTS or OR REPLACE in a migration can hide it.
func TestDown(t *testing.T) {
	m := New(testPool(t))
	if err := m.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	provider, err := m.provider()
	if err != nil {
		t.Fatal(err)
	}
	defer provider.Close()
	results, err := provider.DownTo(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := len(results), len(provider.ListSources()); got != want {
		t.Errorf("%d migrations went down, want %d", got, want)
	}
	for _, r := range results {
		if r.Empty {
			t.Errorf("%s has no Down section", r.Source.Path)
		}
	}
	if err := m.Up(t.Context()); err != nil {
		t.Fatalf("up after down: %v", err)
	}
}

// TestUpWithNewerDatabase makes sure that an old image starts on a newer database,
// and that a migration that is older than the database does not stay unnoticed.
func TestUpWithNewerDatabase(t *testing.T) {
	pool := testPool(t)
	ctx := t.Context()
	m := New(pool)
	if err := m.Up(ctx); err != nil {
		t.Fatal(err)
	}

	if _, err := pool.Exec(ctx, "INSERT INTO goose_db_version (version_id, is_applied) VALUES ($1, true)", 99999); err != nil {
		t.Fatal(err)
	}
	if err := m.Up(ctx); err != nil {
		t.Fatalf("up on a newer database: %v", err)
	}

	// Without this row, file 1 is new for goose but older than the database.
	if _, err := pool.Exec(ctx, "DELETE FROM goose_db_version WHERE version_id = $1", 1); err != nil {
		t.Fatal(err)
	}
	// The text must match: if goose applied the late file, the SQL also fails.
	if err := m.Up(ctx); err == nil || !strings.Contains(err.Error(), "out-of-order") {
		t.Fatalf("up with a late migration: %v, want an out-of-order error", err)
	}
}
