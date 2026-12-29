package database

import (
	"os"
	"strings"
	"sync"
	"testing"
)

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
	if !strings.Contains(url, "localhost") {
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
