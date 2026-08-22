package storage

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"
)

func TestCompactSQLiteReclaimsUnusedPages(t *testing.T) {
	ctx := context.Background()
	store, err := Open(ctx, "sqlite://"+filepath.Join(t.TempDir(), "seigo.db"))
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if _, err := store.db.ExecContext(ctx, "CREATE TABLE compact_fixture (id INTEGER PRIMARY KEY, payload BLOB NOT NULL)"); err != nil {
		t.Fatalf("create fixture table: %v", err)
	}
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin fixture transaction: %v", err)
	}
	statement, err := tx.PrepareContext(ctx, "INSERT INTO compact_fixture (payload) VALUES (?)")
	if err != nil {
		t.Fatalf("prepare fixture insert: %v", err)
	}
	payload := bytes.Repeat([]byte("x"), 4096)
	for range 512 {
		if _, err := statement.ExecContext(ctx, payload); err != nil {
			t.Fatalf("insert fixture: %v", err)
		}
	}
	if err := statement.Close(); err != nil {
		t.Fatalf("close fixture statement: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit fixture transaction: %v", err)
	}
	if _, err := store.db.ExecContext(ctx, "DELETE FROM compact_fixture"); err != nil {
		t.Fatalf("delete fixture rows: %v", err)
	}

	result, err := store.Compact(ctx)
	if err != nil {
		t.Fatalf("Compact() error = %v", err)
	}
	if result.BeforeBytes <= result.AfterBytes || result.FreedBytes != result.BeforeBytes-result.AfterBytes {
		t.Fatalf("Compact() result = %#v, want reclaimed space", result)
	}
}
