package storage

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/nuxencs/seigo/internal/connections"
	"github.com/nuxencs/seigo/internal/inventory"
	"github.com/nuxencs/seigo/internal/people"
	"github.com/nuxencs/seigo/internal/providers"
)

func TestDeleteMappingRetainsAccountAndServerInventory(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store, err := Open(ctx, "sqlite://"+filepath.Join(t.TempDir(), "seigo.db"))
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	now := time.Unix(1_700_000_000, 0).UTC()
	connection := connections.Connection{
		ID: "connection-1", Kind: providers.Jellyfin, Name: "Jellyfin", BaseURL: "http://media.invalid",
		ServerID: "server-1", ServerName: "Jellyfin", Status: "available", EncryptedToken: []byte("sealed"),
		LastCheckedAt: now, CreatedAt: now, UpdatedAt: now,
		Accounts: []connections.RemoteAccount{{
			ID: "account-1", ConnectionID: "connection-1", RemoteID: "alex", Name: "Alex",
			CredentialState: providers.CredentialConnection, LastSeenAt: now,
		}},
		Libraries: []connections.Library{{
			ID: "library-1", ConnectionID: "connection-1", RemoteID: "movies", Name: "Movies",
			CollectionType: "movies", Supported: true, Enabled: true,
		}},
	}
	if err := store.SaveConnectionSnapshot(ctx, connection); err != nil {
		t.Fatalf("SaveConnectionSnapshot() error = %v", err)
	}
	person := people.Person{ID: "person-1", Name: "Alex", CreatedAt: now, UpdatedAt: now}
	if err := store.CreatePerson(ctx, person); err != nil {
		t.Fatalf("CreatePerson() error = %v", err)
	}
	if err := store.CreateMapping(ctx, people.Mapping{
		ID: "mapping-1", PersonID: person.ID, Account: connection.Accounts[0], CreatedAt: now,
	}); err != nil {
		t.Fatalf("CreateMapping() error = %v", err)
	}
	if err := store.ReplaceInventory(ctx, "account-1", "library-1", []inventory.AccountItem{{
		ID: "source-1", PersonID: person.ID, RemoteAccountID: "account-1", LibraryID: "library-1",
		ConnectionID: "connection-1", ProviderKind: providers.Jellyfin, RemoteID: "arrival",
		MediaType: providers.MediaMovie, Title: "Arrival", NormalizedTitle: "arrival", ScannedAt: now,
	}}); err != nil {
		t.Fatalf("ReplaceInventory() error = %v", err)
	}

	if err := store.DeleteMapping(ctx, person.ID, "mapping-1", now.Add(time.Hour)); err != nil {
		t.Fatalf("DeleteMapping() error = %v", err)
	}
	items, err := store.ListAccountItems(ctx)
	if err != nil {
		t.Fatalf("ListAccountItems() error = %v", err)
	}
	if len(items) != 0 {
		t.Fatalf("linked inventory after unlink = %#v, want no items", items)
	}
	serverItems, err := store.ListServerItems(ctx)
	if err != nil || len(serverItems) != 1 || serverItems[0].RemoteID != "arrival" {
		t.Fatalf("server inventory after unlink = %#v, %v", serverItems, err)
	}
	accounts, err := store.ListRemoteAccounts(ctx)
	if err != nil || len(accounts) != 1 || accounts[0].ID != "account-1" {
		t.Fatalf("available accounts after unlink = %#v, %v", accounts, err)
	}
	secondPerson := people.Person{ID: "person-2", Name: "Taylor", CreatedAt: now, UpdatedAt: now}
	if err := store.CreatePerson(ctx, secondPerson); err != nil {
		t.Fatalf("CreatePerson(second) error = %v", err)
	}
	if err := store.CreateMapping(ctx, people.Mapping{
		ID: "mapping-2", PersonID: secondPerson.ID, Account: accounts[0], CreatedAt: now,
	}); err != nil {
		t.Fatalf("CreateMapping(second) error = %v", err)
	}
	items, err = store.ListAccountItems(ctx)
	if err != nil || len(items) != 1 || items[0].PersonID != secondPerson.ID {
		t.Fatalf("linked inventory after relink = %#v, %v", items, err)
	}
}
