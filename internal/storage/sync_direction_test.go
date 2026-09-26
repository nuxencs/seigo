package storage

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/nuxencs/seigo/internal/connections"
	"github.com/nuxencs/seigo/internal/people"
	"github.com/nuxencs/seigo/internal/providers"
)

func TestSyncDirectionMigrationDefaultsExistingAccountsToSendAndReceive(t *testing.T) {
	t.Parallel()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "legacy.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.ExecContext(t.Context(), `
		CREATE TABLE connections (id TEXT PRIMARY KEY);
		INSERT INTO connections (id) VALUES ('server');
		CREATE TABLE remote_accounts (id TEXT PRIMARY KEY, connection_id TEXT NOT NULL REFERENCES connections(id));
		INSERT INTO remote_accounts (id, connection_id) VALUES ('existing', 'server');
	`); err != nil {
		t.Fatal(err)
	}
	migration, err := migrationFiles.ReadFile("migrations/sqlite/0018_remote_account_sync_direction.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(t.Context(), string(migration)); err != nil {
		t.Fatalf("sync direction migration: %v", err)
	}
	var direction string
	var override sql.NullString
	if err := db.QueryRowContext(t.Context(), `
		SELECT COALESCE(remote_accounts.sync_direction_override, connections.sync_direction), remote_accounts.sync_direction_override
		FROM remote_accounts JOIN connections ON connections.id = remote_accounts.connection_id
		WHERE remote_accounts.id = 'existing'
	`).Scan(&direction, &override); err != nil || direction != "send_receive" || override.Valid {
		t.Fatalf("existing account sync direction = %q, override %+v, error %v", direction, override, err)
	}
	for _, query := range []string{
		"UPDATE connections SET sync_direction = 'invalid'",
		"UPDATE connections SET sync_direction = NULL",
		"UPDATE remote_accounts SET sync_direction_override = 'invalid'",
	} {
		if _, err := db.ExecContext(t.Context(), query); err == nil {
			t.Fatalf("invalid sync direction accepted by database: %s", query)
		}
	}
}

func TestAccountSyncDirectionPersistsAcrossDiscoveryAndAppearsInAllViews(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, err := Open(ctx, "sqlite://"+filepath.Join(t.TempDir(), "seigo.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	now := time.Now().UTC()
	connection := connections.Connection{
		ID: "server", Kind: providers.Jellyfin, Name: "Server", BaseURL: "http://server.test", ServerID: "server", ServerName: "Server", Status: "available",
		EncryptedToken: []byte("sealed"), LastCheckedAt: now, CreatedAt: now, UpdatedAt: now,
		Accounts: []connections.RemoteAccount{
			{ID: "account", ConnectionID: "server", RemoteID: "alex", Name: "Alex", CredentialState: providers.CredentialConnection, LastSeenAt: now},
			{ID: "other-account", ConnectionID: "server", RemoteID: "sam", Name: "Sam", CredentialState: providers.CredentialConnection, LastSeenAt: now},
		},
	}
	if err := store.SaveConnectionSnapshot(ctx, connection); err != nil {
		t.Fatal(err)
	}
	account, err := store.RemoteAccount(ctx, "account")
	if err != nil || account.SyncDirection != connections.SendAndReceive || account.SyncDirectionOverride != nil {
		t.Fatalf("new account sync direction = %q, error %v", account.SyncDirection, err)
	}
	if err := store.UpdateRemoteAccountSyncDirection(ctx, account.ID, new(connections.SendOnly)); err != nil {
		t.Fatal(err)
	}
	other, err := store.RemoteAccount(ctx, "other-account")
	if err != nil || other.SyncDirection != connections.SendAndReceive {
		t.Fatalf("other account on the same server changed direction: %q, error %v", other.SyncDirection, err)
	}
	connection.Accounts[0].Name = "Alex refreshed"
	connection.Accounts[0].SyncDirection = connections.SendAndReceive
	if err := store.SaveConnectionSnapshot(ctx, connection); err != nil {
		t.Fatal(err)
	}
	refreshed, err := store.Connection(ctx, connection.ID)
	if err != nil || len(refreshed.Accounts) != 2 || refreshed.Accounts[0].SyncDirection != connections.SendOnly || refreshed.Accounts[0].SyncDirectionOverride == nil || *refreshed.Accounts[0].SyncDirectionOverride != connections.SendOnly || refreshed.Accounts[0].Name != "Alex refreshed" {
		t.Fatalf("refreshed account = %+v, error %v", refreshed.Accounts, err)
	}
	available, err := store.ListRemoteAccounts(ctx)
	if err != nil || len(available) != 2 || available[0].SyncDirection != connections.SendOnly || available[0].SyncDirectionOverride == nil || *available[0].SyncDirectionOverride != connections.SendOnly {
		t.Fatalf("available accounts = %+v, error %v", available, err)
	}
	person := people.Person{ID: "person", Name: "Alex", CreatedAt: now, UpdatedAt: now}
	if err := store.CreatePerson(ctx, person); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateMapping(ctx, people.Mapping{ID: "mapping", PersonID: person.ID, Account: account, CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	mapped, err := store.ListPeople(ctx)
	if err != nil || len(mapped) != 1 || len(mapped[0].Mappings) != 1 || mapped[0].Mappings[0].Account.SyncDirection != connections.SendOnly || mapped[0].Mappings[0].Account.SyncDirectionOverride == nil || *mapped[0].Mappings[0].Account.SyncDirectionOverride != connections.SendOnly {
		t.Fatalf("mapped people = %+v, error %v", mapped, err)
	}
	states, err := store.ListAccountLinkStates(ctx)
	if err != nil || len(states) != 2 || states[0].Account.SyncDirection != connections.SendOnly || states[0].Account.SyncDirectionOverride == nil || *states[0].Account.SyncDirectionOverride != connections.SendOnly {
		t.Fatalf("account link states = %+v, error %v", states, err)
	}
	if err := store.UpdateRemoteAccountSyncDirection(ctx, account.ID, new(connections.SendAndReceive)); err != nil {
		t.Fatal(err)
	}
	account, err = store.RemoteAccount(ctx, account.ID)
	if err != nil || account.SyncDirection != connections.SendAndReceive {
		t.Fatalf("restored account sync direction = %q, error %v", account.SyncDirection, err)
	}
	if err := store.UpdateConnectionSyncDirection(ctx, connection.ID, connections.SendOnly); err != nil {
		t.Fatal(err)
	}
	connection.SyncDirection = connections.SendAndReceive
	connection.Accounts = append(connection.Accounts, connections.RemoteAccount{
		ID: "new-account", ConnectionID: connection.ID, RemoteID: "taylor", Name: "Taylor", CredentialState: providers.CredentialConnection, LastSeenAt: now,
		SyncDirection: connections.SendAndReceive,
	})
	if err := store.SaveConnectionSnapshot(ctx, connection); err != nil {
		t.Fatal(err)
	}
	refreshed, err = store.Connection(ctx, connection.ID)
	if err != nil || refreshed.SyncDirection != connections.SendOnly || len(refreshed.Accounts) != 3 {
		t.Fatalf("refreshed server = %+v, error %v", refreshed, err)
	}
	for _, current := range refreshed.Accounts {
		if current.ID == account.ID {
			if current.SyncDirection != connections.SendAndReceive || current.SyncDirectionOverride == nil || *current.SyncDirectionOverride != connections.SendAndReceive {
				t.Fatalf("explicit override changed after server default and refresh: %+v", current)
			}
		} else if current.SyncDirection != connections.SendOnly || current.SyncDirectionOverride != nil {
			t.Fatalf("existing/new account does not inherit server default: %+v", current)
		}
	}
	if err := store.UpdateRemoteAccountSyncDirection(ctx, account.ID, nil); err != nil {
		t.Fatal(err)
	}
	account, err = store.RemoteAccount(ctx, account.ID)
	if err != nil || account.SyncDirection != connections.SendOnly || account.SyncDirectionOverride != nil {
		t.Fatalf("cleared override = %+v, error %v", account, err)
	}
	mapped, err = store.ListPeople(ctx)
	if err != nil || mapped[0].Mappings[0].Account.SyncDirection != connections.SendOnly || mapped[0].Mappings[0].Account.SyncDirectionOverride != nil {
		t.Fatalf("mapped inherited account = %+v, error %v", mapped, err)
	}
	states, err = store.ListAccountLinkStates(ctx)
	if err != nil || states[0].Account.SyncDirection != connections.SendOnly || states[0].Account.SyncDirectionOverride != nil {
		t.Fatalf("inherited account link states = %+v, error %v", states, err)
	}
	if err := store.UpdateConnectionSyncDirection(ctx, connection.ID, connections.SendAndReceive); err != nil {
		t.Fatal(err)
	}
	available, err = store.ListRemoteAccounts(ctx)
	if err != nil || len(available) != 2 {
		t.Fatalf("available accounts = %+v, error %v", available, err)
	}
	for _, current := range available {
		if current.SyncDirection != connections.SendAndReceive || current.SyncDirectionOverride != nil {
			t.Fatalf("account did not follow changed server default: %+v", current)
		}
	}
	account, err = store.RemoteAccount(ctx, account.ID)
	if err != nil || account.SyncDirection != connections.SendAndReceive || account.SyncDirectionOverride != nil {
		t.Fatalf("reset account did not follow changed server default: %+v, error %v", account, err)
	}
}
