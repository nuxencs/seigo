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
	if _, err := db.ExecContext(t.Context(), "CREATE TABLE remote_accounts (id TEXT PRIMARY KEY); INSERT INTO remote_accounts (id) VALUES ('existing')"); err != nil {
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
	if err := db.QueryRowContext(t.Context(), "SELECT sync_direction FROM remote_accounts WHERE id = 'existing'").Scan(&direction); err != nil || direction != "send_receive" {
		t.Fatalf("existing account sync direction = %q, error %v", direction, err)
	}
	if _, err := db.ExecContext(t.Context(), "UPDATE remote_accounts SET sync_direction = 'invalid'"); err == nil {
		t.Fatal("invalid sync direction accepted by database")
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
	if err != nil || account.SyncDirection != connections.SendAndReceive {
		t.Fatalf("new account sync direction = %q, error %v", account.SyncDirection, err)
	}
	if err := store.UpdateRemoteAccountSyncDirection(ctx, account.ID, connections.SendOnly); err != nil {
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
	if err != nil || len(refreshed.Accounts) != 2 || refreshed.Accounts[0].SyncDirection != connections.SendOnly || refreshed.Accounts[0].Name != "Alex refreshed" {
		t.Fatalf("refreshed account = %+v, error %v", refreshed.Accounts, err)
	}
	available, err := store.ListRemoteAccounts(ctx)
	if err != nil || len(available) != 2 || available[0].SyncDirection != connections.SendOnly {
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
	if err != nil || len(mapped) != 1 || len(mapped[0].Mappings) != 1 || mapped[0].Mappings[0].Account.SyncDirection != connections.SendOnly {
		t.Fatalf("mapped people = %+v, error %v", mapped, err)
	}
	states, err := store.ListAccountLinkStates(ctx)
	if err != nil || len(states) != 2 || states[0].Account.SyncDirection != connections.SendOnly {
		t.Fatalf("account link states = %+v, error %v", states, err)
	}
	if err := store.UpdateRemoteAccountSyncDirection(ctx, account.ID, connections.SendAndReceive); err != nil {
		t.Fatal(err)
	}
	account, err = store.RemoteAccount(ctx, account.ID)
	if err != nil || account.SyncDirection != connections.SendAndReceive {
		t.Fatalf("restored account sync direction = %q, error %v", account.SyncDirection, err)
	}
}
