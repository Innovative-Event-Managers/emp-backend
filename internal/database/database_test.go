package database

import (
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
)

// tunnelPort is the port of "make db-test-tunnel". It is on localhost, but it goes to the shared test database.
const tunnelPort = 55433

// isLocal tells if each address that pgx can use for the URL is on localhost and is not the tunnel.
func isLocal(url string) bool {
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		return false
	}
	for _, fallback := range cfg.Fallbacks {
		if fallback.Host != "localhost" || fallback.Port == tunnelPort {
			return false
		}
	}
	return cfg.Host == "localhost" && cfg.Port != tunnelPort
}

func TestIsLocal(t *testing.T) {
	tests := map[string]bool{
		"postgres://a:b@localhost:5432/app":                            true,
		"postgres://a:b@db.example.com/app":                            false,
		"postgres://a:localhost@db.example.com/app":                    false,
		"postgres://a:b@db.example.com/app?application_name=localhost": false,
		"postgres://a:b@localhost/app?host=db.example.com":             false,
		"postgres://a:b@localhost,db.example.com/app":                  false,
		"not a URL localhost":                                          false,
		"postgres://a:b@localhost:55433/app":                           false,
		"postgres://a:b@localhost:5432,localhost:55433/app":            false,
	}
	for url, want := range tests {
		if got := isLocal(url); got != want {
			t.Errorf("isLocal(%q) = %v, want %v", url, got, want)
		}
	}
}

// TestMigrateTogether starts several copies at the same time, as the HPA can do.
// It deletes the schema "public", so it must never use a real database.
func TestMigrateTogether(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("TEST_DATABASE_URL is empty in CI")
		}
		t.Skip("TEST_DATABASE_URL is empty")
	}
	if !isLocal(url) {
		t.Fatal("TEST_DATABASE_URL must point to localhost")
	}
	ctx := t.Context()

	admin, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	if _, err := admin.Exec(ctx, "DROP SCHEMA public CASCADE; CREATE SCHEMA public"); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			pool, err := Open(ctx, url)
			if err != nil {
				t.Error(err)
				return
			}
			defer pool.Close()
			if err := Migrate(ctx, pool); err != nil {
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

func TestOpenHidesTheURL(t *testing.T) {
	_, err := Open(t.Context(), "postgres://user:secret-password@db:notaport/app")
	if err == nil {
		t.Fatal("expected an error")
	}
	if strings.Contains(err.Error(), "secret-password") {
		t.Fatal("the error contains the password")
	}
}
