package storage

import (
	"context"
	"database/sql"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	sq "github.com/Masterminds/squirrel"
)

func TestInventoryOwnershipMigrationDeduplicatesServerItemsAndPreservesHistory(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	databaseURL := "sqlite://" + filepath.Join(t.TempDir(), "legacy.db")
	_, driverName, dataSource, err := parseDatabaseURL(databaseURL)
	if err != nil {
		t.Fatalf("parseDatabaseURL() error = %v", err)
	}
	db, err := sql.Open(driverName, dataSource)
	if err != nil {
		t.Fatalf("sql.Open() error = %v", err)
	}
	legacy := &Store{db: db, dialect: DialectSQLite, builder: sq.StatementBuilder.PlaceholderFormat(sq.Question)}
	if _, err := db.ExecContext(ctx, `CREATE TABLE schema_migrations (
		version TEXT PRIMARY KEY,
		applied_at_unix INTEGER NOT NULL
	)`); err != nil {
		t.Fatalf("create schema_migrations error = %v", err)
	}
	entries, err := fs.ReadDir(migrationFiles, "migrations/sqlite")
	if err != nil {
		t.Fatalf("read migrations error = %v", err)
	}
	sort.Slice(entries, func(left, right int) bool { return entries[left].Name() < entries[right].Name() })
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".sql") || strings.HasPrefix(entry.Name(), "0014_") {
			continue
		}
		body, err := migrationFiles.ReadFile("migrations/sqlite/" + entry.Name())
		if err != nil {
			t.Fatalf("read migration %s error = %v", entry.Name(), err)
		}
		if err := legacy.applyMigration(ctx, entry.Name(), string(body)); err != nil {
			t.Fatalf("apply migration %s error = %v", entry.Name(), err)
		}
	}

	mustExec := func(statement string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, statement, args...); err != nil {
			t.Fatalf("fixture statement error = %v", err)
		}
	}
	mustExec(`INSERT INTO connections (
		id, kind, name, base_url, server_id, server_name, server_version, status,
		encrypted_token, last_checked_at_unix, created_at_unix, updated_at_unix
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		"connection-1", "jellyfin", "Jellyfin", "http://media.invalid", "server-1", "Jellyfin", "10", "available",
		[]byte("sealed"), 1, 1, 1)
	for _, account := range []struct{ id, remoteID, name string }{
		{id: "account-a", remoteID: "alex", name: "Alex"},
		{id: "account-b", remoteID: "taylor", name: "Taylor"},
	} {
		mustExec(`INSERT INTO remote_accounts (
			id, connection_id, remote_id, name, is_administrator, is_disabled,
			credential_state, encrypted_token, last_seen_at_unix
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			account.id, "connection-1", account.remoteID, account.name, 0, 0, "connection", nil, 1)
	}
	mustExec(`INSERT INTO libraries (
		id, connection_id, remote_id, name, collection_type, supported, enabled
	) VALUES (?, ?, ?, ?, ?, ?, ?)`, "library-1", "connection-1", "movies", "Movies", "movie", 1, 1)
	for _, person := range []struct{ id, name, account string }{
		{id: "person-a", name: "Alex", account: "account-a"},
		{id: "person-b", name: "Taylor", account: "account-b"},
	} {
		mustExec("INSERT INTO people (id, name, created_at_unix, updated_at_unix) VALUES (?, ?, ?, ?)", person.id, person.name, 1, 1)
		mustExec(`INSERT INTO account_mappings (
			id, person_id, remote_account_id, connection_id, created_at_unix
		) VALUES (?, ?, ?, ?, ?)`, "mapping-"+person.id, person.id, person.account, "connection-1", 1)
	}
	for _, source := range []struct{ id, person, account, canonical string }{
		{id: "source-a", person: "person-a", account: "account-a", canonical: "legacy-a"},
		{id: "source-b", person: "person-b", account: "account-b", canonical: "legacy-b"},
	} {
		mustExec(`INSERT INTO source_items (
			id, person_id, remote_account_id, library_id, connection_id, provider_kind, remote_id,
			media_type, title, normalized_title, release_year, series_title, season_number, episode_number,
			duration_ms, media_path, normalized_path, scanned_at_unix,
			playback_status, playback_position_ms, last_played_at_unix
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			source.id, source.person, source.account, "library-1", "connection-1", "jellyfin", "arrival",
			"movie", "Arrival", "arrival", 2016, "", 0, 0, 6_960_000, "/media/arrival.mkv", "/media/arrival.mkv", 10,
			"watched", 0, 10)
		mustExec("INSERT INTO source_provider_ids VALUES (?, ?, ?, ?)", source.id, "direct", "tmdb", "329865")
		mustExec("INSERT INTO source_matches VALUES (?, ?, ?, ?)", source.id, source.canonical, "unmatched", "legacy")
		mustExec(`INSERT INTO playback_observations (
			id, person_id, canonical_id, source_item_id, remote_account_id, provider_kind, event_kind,
			playback_status, position_ms, duration_ms, last_played_at_unix, observed_at_unix,
			provenance, fingerprint, action_at_unix, time_quality, explicit_action, recorded_at_unix_nano
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			"observation-"+source.id, source.person, source.canonical, source.id, source.account, "jellyfin", "observed",
			"watched", 0, 6_960_000, 10, 10, "scan", "fingerprint-"+source.id, 10, "provider", 1, 10_000_000_000)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close legacy database error = %v", err)
	}

	store, err := Open(ctx, databaseURL)
	if err != nil {
		t.Fatalf("Open(migrated) error = %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	serverItems, err := store.ListServerItems(ctx)
	if err != nil || len(serverItems) != 1 {
		t.Fatalf("ListServerItems() = %#v, %v", serverItems, err)
	}
	if serverItems[0].CanonicalID == "" || serverItems[0].CanonicalID == "legacy-a" || serverItems[0].CanonicalID == "legacy-b" {
		t.Fatalf("global canonical ID = %q", serverItems[0].CanonicalID)
	}
	var accountItemCount int
	if err := store.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM account_items").Scan(&accountItemCount); err != nil || accountItemCount != 2 {
		t.Fatalf("account item count = %d, %v", accountItemCount, err)
	}
	rows, err := store.db.QueryContext(ctx, "SELECT canonical_id FROM playback_observations ORDER BY person_id")
	if err != nil {
		t.Fatalf("query migrated observations error = %v", err)
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		var canonicalID string
		if err := rows.Scan(&canonicalID); err != nil {
			t.Fatalf("scan migrated observation error = %v", err)
		}
		if canonicalID != serverItems[0].CanonicalID {
			t.Fatalf("observation canonical ID = %q, want %q", canonicalID, serverItems[0].CanonicalID)
		}
		count++
	}
	if err := rows.Err(); err != nil || count != 2 {
		t.Fatalf("migrated observation count = %d, %v", count, err)
	}
}

func TestInventoryOwnershipMigrationIndexesLegacyIdentityBeforeDeduplication(t *testing.T) {
	t.Parallel()
	for _, dialect := range []string{"sqlite", "postgres"} {
		body, err := migrationFiles.ReadFile("migrations/" + dialect + "/0014_normalize_inventory_ownership.sql")
		if err != nil {
			t.Fatalf("read %s inventory ownership migration error = %v", dialect, err)
		}
		migration := string(body)
		indexPosition := strings.Index(migration, "CREATE INDEX source_items_migration_identity_idx")
		deduplicationPosition := strings.Index(migration, "INSERT INTO server_items")
		if indexPosition < 0 {
			t.Fatalf("%s inventory ownership migration does not index the legacy server identity lookup", dialect)
		}
		if deduplicationPosition < 0 || indexPosition > deduplicationPosition {
			t.Fatalf("%s legacy server identity index must be created before server item deduplication", dialect)
		}
	}
}
