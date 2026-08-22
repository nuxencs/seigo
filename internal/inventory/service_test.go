package inventory_test

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nuxencs/seigo/internal/connections"
	"github.com/nuxencs/seigo/internal/inventory"
	"github.com/nuxencs/seigo/internal/people"
	"github.com/nuxencs/seigo/internal/providers"
	"github.com/nuxencs/seigo/internal/secrets"
	"github.com/nuxencs/seigo/internal/storage"
)

type partialAdapter struct{}

type blockingAdapter struct {
	started chan struct{}
	release chan struct{}
}

func (partialAdapter) Inspect(_ context.Context, endpoint providers.Endpoint) (providers.ServerInfo, error) {
	name := strings.TrimPrefix(endpoint.BaseURL, "http://")
	return providers.ServerInfo{ID: name, Name: name, Version: "1"}, nil
}

func (partialAdapter) DiscoverAccounts(context.Context, providers.Endpoint, providers.ServerInfo) ([]providers.RemoteAccount, error) {
	return []providers.RemoteAccount{{RemoteID: "alex", Name: "Alex", CredentialState: providers.CredentialConnection}}, nil
}

func (partialAdapter) DiscoverLibraries(context.Context, providers.Endpoint) ([]providers.Library, error) {
	return []providers.Library{{RemoteID: "movies", Name: "Movies", CollectionType: "movies", Supported: true}}, nil
}

func (partialAdapter) ReadInventory(_ context.Context, request providers.InventoryRequest) ([]providers.InventoryItem, error) {
	if request.Endpoint.BaseURL == "http://offline.test" {
		return nil, errors.New("server is offline")
	}
	return []providers.InventoryItem{{
		RemoteID: "arrival", Type: providers.MediaMovie, Title: "Arrival", Year: 2016,
		DirectIDs: []providers.ProviderID{{Namespace: "tmdb", Value: "329865"}},
	}}, nil
}

func (blockingAdapter) Inspect(_ context.Context, _ providers.Endpoint) (providers.ServerInfo, error) {
	return providers.ServerInfo{ID: "server", Name: "Server", Version: "1"}, nil
}

func (blockingAdapter) DiscoverAccounts(context.Context, providers.Endpoint, providers.ServerInfo) ([]providers.RemoteAccount, error) {
	return []providers.RemoteAccount{{RemoteID: "alex", Name: "Alex", CredentialState: providers.CredentialConnection}}, nil
}

func (blockingAdapter) DiscoverLibraries(context.Context, providers.Endpoint) ([]providers.Library, error) {
	return []providers.Library{{RemoteID: "movies", Name: "Movies", CollectionType: "movies", Supported: true}}, nil
}

func (adapter blockingAdapter) ReadInventory(ctx context.Context, _ providers.InventoryRequest) ([]providers.InventoryItem, error) {
	adapter.started <- struct{}{}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-adapter.release:
		return []providers.InventoryItem{{RemoteID: "arrival", Type: providers.MediaMovie, Title: "Arrival"}}, nil
	}
}

func TestScanContinuesWhenOneServerIsUnavailable(t *testing.T) {
	ctx := context.Background()
	store, err := storage.Open(ctx, "sqlite://"+filepath.Join(t.TempDir(), "seigo.db"))
	if err != nil {
		t.Fatalf("storage.Open() error = %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	secretManager, err := secrets.LoadOrCreate(filepath.Join(t.TempDir(), "secret.key"))
	if err != nil {
		t.Fatalf("secrets.LoadOrCreate() error = %v", err)
	}
	registry := providers.NewTestRegistry(map[providers.Kind]providers.Adapter{providers.Jellyfin: partialAdapter{}})
	connectionService := connections.NewService(store, registry, secretManager)
	peopleService := people.NewService(store)
	service := inventory.NewService(store, connectionService, peopleService, registry)

	healthy, err := connectionService.Create(ctx, connections.CreateInput{Kind: providers.Jellyfin, Name: "Healthy", BaseURL: "http://healthy.test", Token: "token"})
	if err != nil {
		t.Fatalf("Create(healthy) error = %v", err)
	}
	offline, err := connectionService.Create(ctx, connections.CreateInput{Kind: providers.Jellyfin, Name: "Offline", BaseURL: "http://offline.test", Token: "token"})
	if err != nil {
		t.Fatalf("Create(offline) error = %v", err)
	}
	person, err := peopleService.Create(ctx, "Alex")
	if err != nil {
		t.Fatalf("Create(person) error = %v", err)
	}
	if _, err := peopleService.MapAccount(ctx, person.ID, healthy.Accounts[0].ID); err != nil {
		t.Fatalf("MapAccount(healthy) error = %v", err)
	}
	if _, err := peopleService.MapAccount(ctx, person.ID, offline.Accounts[0].ID); err != nil {
		t.Fatalf("MapAccount(offline) error = %v", err)
	}

	view, err := service.Scan(ctx)
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	if len(view.Items) != 1 || view.Items[0].ConnectionID != healthy.ID {
		t.Fatalf("Scan() items = %#v", view.Items)
	}
	if len(view.Issues) != 1 || view.Issues[0].ConnectionID != offline.ID {
		t.Fatalf("Scan() issues = %#v", view.Issues)
	}
	if view.Available(inventory.AccountItem{RemoteAccountID: offline.Accounts[0].ID, LibraryID: offline.Libraries[0].ID}) {
		t.Fatal("offline item was marked available")
	}
}

func TestStartedScanRemainsVisibleAcrossPageRequests(t *testing.T) {
	ctx := context.Background()
	store, err := storage.Open(ctx, "sqlite://"+filepath.Join(t.TempDir(), "seigo.db"))
	if err != nil {
		t.Fatalf("storage.Open() error = %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	secretManager, err := secrets.LoadOrCreate(filepath.Join(t.TempDir(), "secret.key"))
	if err != nil {
		t.Fatalf("secrets.LoadOrCreate() error = %v", err)
	}
	adapter := blockingAdapter{started: make(chan struct{}, 1), release: make(chan struct{}, 1)}
	registry := providers.NewTestRegistry(map[providers.Kind]providers.Adapter{providers.Jellyfin: adapter})
	connectionService := connections.NewService(store, registry, secretManager)
	peopleService := people.NewService(store)
	service := inventory.NewService(store, connectionService, peopleService, registry)
	connection, err := connectionService.Create(ctx, connections.CreateInput{
		Kind: providers.Jellyfin, Name: "Server", BaseURL: "http://server.test", Token: "token",
	})
	if err != nil {
		t.Fatalf("Create(connection) error = %v", err)
	}
	person, err := peopleService.Create(ctx, "Alex")
	if err != nil {
		t.Fatalf("Create(person) error = %v", err)
	}
	if _, err := peopleService.MapAccount(ctx, person.ID, connection.Accounts[0].ID); err != nil {
		t.Fatalf("MapAccount() error = %v", err)
	}

	status, err := service.StartScan(ctx)
	if err != nil || status.State != "running" {
		t.Fatalf("StartScan() = %#v, %v", status, err)
	}
	select {
	case <-adapter.started:
	case <-time.After(time.Second):
		t.Fatal("scan did not start")
	}
	page, err := service.Page(ctx, inventory.PageRequest{})
	if err != nil || page.Scan.State != "running" {
		t.Fatalf("Page() while scanning = %#v, %v", page.Scan, err)
	}
	second, err := service.StartScan(ctx)
	if err != nil || second.State != "running" || second.StartedAt == nil || status.StartedAt == nil || !second.StartedAt.Equal(*status.StartedAt) {
		t.Fatalf("second StartScan() = %#v, %v", second, err)
	}
	adapter.release <- struct{}{}
	deadline := time.Now().Add(time.Second)
	for {
		page, err = service.Page(ctx, inventory.PageRequest{})
		if err == nil && page.Scan.State == "completed" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("scan did not complete: %#v, %v", page.Scan, err)
		}
		time.Sleep(5 * time.Millisecond)
	}
}
