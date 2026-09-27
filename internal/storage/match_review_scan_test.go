package storage

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/nuxencs/seigo/internal/connections"
	"github.com/nuxencs/seigo/internal/id"
	"github.com/nuxencs/seigo/internal/inventory"
	"github.com/nuxencs/seigo/internal/people"
	"github.com/nuxencs/seigo/internal/providers"
	"github.com/nuxencs/seigo/internal/secrets"
	"github.com/rs/zerolog"
)

type reviewScanAdapter struct {
	providers.Adapter
	waiting chan struct{}
}

func (adapter reviewScanAdapter) ReadInventory(ctx context.Context, request providers.InventoryRequest) ([]providers.InventoryItem, error) {
	if request.LibraryRemoteID == "later" {
		close(adapter.waiting)
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return []providers.InventoryItem{{RemoteID: "arrival", Type: providers.MediaMovie, Title: "arrival", Year: 2016, DirectIDs: []providers.ProviderID{{Namespace: "tmdb", Value: "arrival"}}}}, nil
}

func TestMatchReviewIncludesNewInventoryDuringScan(t *testing.T) {
	testDatabases(t, testMatchReviewIncludesNewInventoryDuringScan)
}

func testMatchReviewIncludesNewInventoryDuringScan(t *testing.T, databaseURL string) {
	store, service := matchReviewFixture(t, databaseURL)
	ctx := t.Context()
	if err := store.ReplaceInventory(ctx, "account-c", "library-c", nil); err != nil {
		t.Fatal(err)
	}
	if err := service.RebuildMatches(ctx); err != nil {
		t.Fatal(err)
	}
	manager, err := secrets.LoadOrCreate(filepath.Join(t.TempDir(), "secret.key"))
	if err != nil {
		t.Fatal(err)
	}
	connection, err := store.Connection(ctx, "c")
	if err != nil {
		t.Fatal(err)
	}
	connection.EncryptedToken, err = manager.Seal("fixture", "connection:c")
	if err != nil {
		t.Fatal(err)
	}
	connection.Libraries = append(connection.Libraries, connections.Library{ID: "later-c", ConnectionID: "c", RemoteID: "later", Name: "Z later", Supported: true, Enabled: true})
	if err := store.SaveConnectionSnapshot(ctx, connection); err != nil {
		t.Fatal(err)
	}
	peopleService := people.NewService(store)
	person, err := peopleService.Create(ctx, "Alex")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := peopleService.MapAccount(ctx, person.ID, "account-c"); err != nil {
		t.Fatal(err)
	}
	adapter := reviewScanAdapter{waiting: make(chan struct{})}
	registry := providers.NewTestRegistry(map[providers.Kind]providers.Adapter{providers.Jellyfin: adapter})
	service = inventory.NewService(store, connections.NewService(store, registry, manager), peopleService, registry, zerolog.Nop())
	if err := service.RebuildMatches(ctx); err != nil {
		t.Fatal(err)
	}
	scanContext, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() { _, err := service.Scan(scanContext); done <- err }()
	t.Cleanup(func() { cancel(); <-done })
	select {
	case <-adapter.waiting:
	case err := <-done:
		done <- err
		t.Fatalf("scan ended before the second library: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("scan did not reach the second library")
	}
	// The first library is saved, but the scan has not reached its final rebuild.
	if err := service.SetDismissed(ctx, id.Derive("match-candidate", "arrival-a", "arrival-b"), true); err != nil {
		t.Fatal(err)
	}
	items, err := store.ListServerItems(ctx)
	if err != nil {
		t.Fatal(err)
	}
	groups := make(map[string]string)
	for _, item := range items {
		if item.RemoteID == "arrival" {
			groups[item.ConnectionID] = item.CanonicalID
		}
	}
	if groups["c"] == "" || groups["c"] != groups["a"] || groups["a"] == groups["b"] {
		t.Fatalf("review missed newly scanned evidence or joined the dismissed pair: %+v", groups)
	}
}
