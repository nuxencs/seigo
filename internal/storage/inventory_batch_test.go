package storage

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/nuxencs/seigo/internal/connections"
	"github.com/nuxencs/seigo/internal/inventory"
	"github.com/nuxencs/seigo/internal/providers"
)

func TestReplaceInventorySnapshotsPreservesExistingServerIdentity(t *testing.T) {
	ctx := context.Background()
	store, err := Open(ctx, "sqlite://"+filepath.Join(t.TempDir(), "seigo.db"))
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	now := time.Unix(1_700_000_000, 0).UTC()
	connection := connections.Connection{
		ID: "connection", Kind: providers.Jellyfin, Name: "Server", BaseURL: "http://server", ServerID: "server",
		ServerName: "Server", ServerVersion: "1", Status: "available", EncryptedToken: []byte("token"),
		LastCheckedAt: now, CreatedAt: now, UpdatedAt: now,
		Accounts:  []connections.RemoteAccount{{ID: "account", ConnectionID: "connection", RemoteID: "user", Name: "User", CredentialState: providers.CredentialConnection, LastSeenAt: now}},
		Libraries: []connections.Library{{ID: "library", ConnectionID: "connection", RemoteID: "movies", Name: "Movies", CollectionType: "movies", Supported: true, Enabled: true}},
	}
	if err := store.SaveConnectionSnapshot(ctx, connection); err != nil {
		t.Fatalf("SaveConnectionSnapshot() error = %v", err)
	}
	legacy := inventory.AccountItem{
		ID: "legacy-account-item", ServerItemID: "legacy-server-item", RemoteAccountID: "account", LibraryID: "library",
		ConnectionID: "connection", ProviderKind: providers.Jellyfin, RemoteID: "movie", MediaType: providers.MediaMovie,
		Title: "Movie", NormalizedTitle: "movie", DirectIDs: []providers.ProviderID{{Namespace: "tmdb", Value: "1"}}, ScannedAt: now,
	}
	if err := store.ReplaceInventorySnapshots(ctx, []inventory.AccountSnapshot{{AccountID: "account", LibraryID: "library", Items: []inventory.AccountItem{legacy}}}); err != nil {
		t.Fatalf("ReplaceInventorySnapshots(legacy) error = %v", err)
	}
	current := legacy
	current.ID = "derived-account-item"
	current.ServerItemID = "derived-server-item"
	current.DirectIDs = append(current.DirectIDs, providers.ProviderID{Namespace: "imdb", Value: "tt1"})
	if err := store.ReplaceInventorySnapshots(ctx, []inventory.AccountSnapshot{{AccountID: "account", LibraryID: "library", Items: []inventory.AccountItem{current}}}); err != nil {
		t.Fatalf("ReplaceInventorySnapshots(current) error = %v", err)
	}
	items, err := store.ListServerItems(ctx)
	if err != nil || len(items) != 1 || items[0].ID != legacy.ServerItemID || len(items[0].DirectIDs) != 2 {
		t.Fatalf("ListServerItems() = %#v, %v", items, err)
	}
}
