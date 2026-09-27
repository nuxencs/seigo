package storage

import (
	"context"
	"crypto/rand"
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testDatabases(t *testing.T, run func(*testing.T, string)) {
	t.Helper()
	for _, dialect := range []Dialect{DialectSQLite, DialectPostgres} {
		t.Run(string(dialect), func(t *testing.T) { run(t, testDatabaseURL(t, dialect)) })
	}
}

func testDatabaseURL(t *testing.T, dialect Dialect) string {
	t.Helper()
	if dialect == DialectSQLite {
		return "sqlite://" + filepath.Join(t.TempDir(), "seigo.db")
	}
	databaseURL := os.Getenv("SEIGO_TEST_POSTGRES_URL")
	if databaseURL == "" {
		t.Fatal("SEIGO_TEST_POSTGRES_URL must point to a dedicated PostgreSQL test database")
	}
	parsed, err := url.Parse(databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	admin, err := sql.Open("pgx", databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	// A random base32 name is a safe SQL identifier and isolates each test run.
	schema := "test_" + strings.ToLower(rand.Text())
	if _, err := admin.ExecContext(t.Context(), "CREATE SCHEMA "+schema); err != nil {
		_ = admin.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := admin.ExecContext(ctx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Errorf("drop test schema: %v", err)
		}
		_ = admin.Close()
	})
	query := parsed.Query()
	query.Set("search_path", schema)
	parsed.RawQuery = query.Encode()
	return parsed.String()
}
