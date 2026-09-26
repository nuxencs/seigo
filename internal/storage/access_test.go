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

func TestAccessModeMigrationDefaultsExistingAccountsToReadWrite(t *testing.T) {
	t.Parallel()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "legacy.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.ExecContext(t.Context(), "CREATE TABLE remote_accounts (id TEXT PRIMARY KEY); INSERT INTO remote_accounts (id) VALUES ('existing')"); err != nil {
		t.Fatal(err)
	}
	migration, err := migrationFiles.ReadFile("migrations/sqlite/0018_remote_account_access.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(t.Context(), string(migration)); err != nil {
		t.Fatalf("access migration: %v", err)
	}
	var mode string
	if err := db.QueryRowContext(t.Context(), "SELECT access_mode FROM remote_accounts WHERE id = 'existing'").Scan(&mode); err != nil || mode != "read_write" {
		t.Fatalf("existing account access = %q, error %v", mode, err)
	}
	if _, err := db.ExecContext(t.Context(), "UPDATE remote_accounts SET access_mode = 'invalid'"); err == nil {
		t.Fatal("invalid access mode accepted by database")
	}
}

func TestAccountAccessPersistsAcrossDiscoveryAndAppearsInAllViews(t *testing.T) {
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
	if err != nil || account.AccessMode != connections.AccessReadWrite {
		t.Fatalf("new account access = %q, error %v", account.AccessMode, err)
	}
	if err := store.UpdateRemoteAccountAccess(ctx, account.ID, connections.AccessReadOnly); err != nil {
		t.Fatal(err)
	}
	other, err := store.RemoteAccount(ctx, "other-account")
	if err != nil || other.AccessMode != connections.AccessReadWrite {
		t.Fatalf("other account on the same server changed access: %q, error %v", other.AccessMode, err)
	}
	connection.Accounts[0].Name = "Alex refreshed"
	connection.Accounts[0].AccessMode = connections.AccessReadWrite
	if err := store.SaveConnectionSnapshot(ctx, connection); err != nil {
		t.Fatal(err)
	}
	refreshed, err := store.Connection(ctx, connection.ID)
	if err != nil || len(refreshed.Accounts) != 2 || refreshed.Accounts[0].AccessMode != connections.AccessReadOnly || refreshed.Accounts[0].Name != "Alex refreshed" {
		t.Fatalf("refreshed account = %+v, error %v", refreshed.Accounts, err)
	}
	available, err := store.ListRemoteAccounts(ctx)
	if err != nil || len(available) != 2 || available[0].AccessMode != connections.AccessReadOnly {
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
	if err != nil || len(mapped) != 1 || len(mapped[0].Mappings) != 1 || mapped[0].Mappings[0].Account.AccessMode != connections.AccessReadOnly {
		t.Fatalf("mapped people = %+v, error %v", mapped, err)
	}
	states, err := store.ListAccountLinkStates(ctx)
	if err != nil || len(states) != 2 || states[0].Account.AccessMode != connections.AccessReadOnly {
		t.Fatalf("account link states = %+v, error %v", states, err)
	}
	if err := store.UpdateRemoteAccountAccess(ctx, account.ID, connections.AccessReadWrite); err != nil {
		t.Fatal(err)
	}
	account, err = store.RemoteAccount(ctx, account.ID)
	if err != nil || account.AccessMode != connections.AccessReadWrite {
		t.Fatalf("restored account access = %q, error %v", account.AccessMode, err)
	}
}
