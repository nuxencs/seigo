package inventory_test

import (
	"bytes"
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
	"github.com/rs/zerolog"
)

type partialAdapter struct{}

type blockingAdapter struct {
	started chan struct{}
	release chan struct{}
}

type concurrentAdapter struct {
	started chan string
	release chan struct{}
}

type parallelServersAdapter struct {
	partialAdapter
	started chan string
	release chan struct{}
}

func (adapter parallelServersAdapter) ReadInventory(ctx context.Context, request providers.InventoryRequest) ([]providers.InventoryItem, error) {
	adapter.started <- request.Endpoint.BaseURL
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-adapter.release:
		return adapter.partialAdapter.ReadInventory(ctx, request)
	}
}

func TestScanReadsIndependentServersConcurrently(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	store, err := storage.Open(ctx, "sqlite://"+filepath.Join(t.TempDir(), "seigo.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	manager, err := secrets.LoadOrCreate(filepath.Join(t.TempDir(), "secret.key"))
	if err != nil {
		t.Fatal(err)
	}
	adapter := parallelServersAdapter{started: make(chan string, 3), release: make(chan struct{}, 1)}
	defer close(adapter.release)
	registry := providers.NewTestRegistry(map[providers.Kind]providers.Adapter{providers.Jellyfin: adapter})
	connectionService := connections.NewService(store, registry, manager)
	peopleService := people.NewService(store)
	service := inventory.NewService(store, connectionService, peopleService, registry, zerolog.Nop())
	person, err := peopleService.Create(ctx, "Alex")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"first", "second", "third"} {
		connection, err := connectionService.Create(ctx, connections.CreateInput{
			Kind: providers.Jellyfin, Name: name, BaseURL: "http://" + name + ".test", Token: "token",
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := peopleService.MapAccount(ctx, person.ID, connection.Accounts[0].ID); err != nil {
			t.Fatal(err)
		}
	}
	done := make(chan error, 1)
	go func() { _, err := service.Scan(ctx); done <- err }()
	started := make(map[string]bool)
	for range 2 {
		select {
		case server := <-adapter.started:
			started[server] = true
		case <-time.After(time.Second):
			t.Fatal("independent server was blocked by another server's read")
		}
	}
	if len(started) != 2 {
		t.Fatal("both servers must start independently")
	}
	select {
	case <-adapter.started:
		t.Fatal("third server started before a server slot was released")
	case <-time.After(25 * time.Millisecond):
	}
	adapter.release <- struct{}{}
	select {
	case server := <-adapter.started:
		if started[server] {
			t.Fatal("server was scanned twice")
		}
	case <-time.After(time.Second):
		t.Fatal("third server did not start after a slot was released")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancelled scan error = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("cancelled scan did not release its workers")
	}
}

type playbackAdapter struct {
	partialAdapter
	playback providers.Playback
}

func (adapter playbackAdapter) ReadPlayback(_ context.Context, request providers.PlaybackReadRequest) (providers.Playback, bool, error) {
	if request.AccountRemoteID != "alex" || request.RemoteItemID != "arrival" {
		return providers.Playback{}, false, nil
	}
	return adapter.playback, true, nil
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

func (concurrentAdapter) Inspect(context.Context, providers.Endpoint) (providers.ServerInfo, error) {
	return providers.ServerInfo{ID: "server", Name: "Server", Version: "1"}, nil
}

func (concurrentAdapter) DiscoverAccounts(context.Context, providers.Endpoint, providers.ServerInfo) ([]providers.RemoteAccount, error) {
	return []providers.RemoteAccount{
		{RemoteID: "account-1", Name: "One", CredentialState: providers.CredentialConnection},
		{RemoteID: "account-2", Name: "Two", CredentialState: providers.CredentialConnection},
		{RemoteID: "account-3", Name: "Three", CredentialState: providers.CredentialConnection},
	}, nil
}

func (concurrentAdapter) DiscoverLibraries(context.Context, providers.Endpoint) ([]providers.Library, error) {
	return []providers.Library{{RemoteID: "movies", Name: "Movies", CollectionType: "movies", Supported: true}}, nil
}

func (adapter concurrentAdapter) ReadInventory(ctx context.Context, request providers.InventoryRequest) ([]providers.InventoryItem, error) {
	adapter.started <- request.AccountRemoteID
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-adapter.release:
		return []providers.InventoryItem{{RemoteID: request.AccountRemoteID, Type: providers.MediaMovie, Title: request.AccountRemoteID}}, nil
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
	var logs bytes.Buffer
	service := inventory.NewService(store, connectionService, peopleService, registry, zerolog.New(&logs))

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
	if output := logs.String(); !strings.Contains(output, `"message":"inventory scan started"`) ||
		!strings.Contains(output, `"message":"inventory scan completed"`) || !strings.Contains(output, `"mode":"full"`) ||
		!strings.Contains(output, `"level":"warn"`) || !strings.Contains(output, `"state":"degraded"`) || !strings.Contains(output, `"issue_summary":"Offline:`) || !strings.Contains(output, `server is offline`) {
		t.Fatalf("inventory lifecycle logs = %q", output)
	}
}

func TestRefreshPlaybackUpdatesOneKnownAccountItem(t *testing.T) {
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
	registry := providers.NewTestRegistry(map[providers.Kind]providers.Adapter{
		providers.Jellyfin: playbackAdapter{playback: providers.Playback{Status: providers.PlaybackWatched, DurationMS: 300_000}},
	})
	connectionService := connections.NewService(store, registry, secretManager)
	peopleService := people.NewService(store)
	service := inventory.NewService(store, connectionService, peopleService, registry, zerolog.Nop())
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
	if _, err := service.Scan(ctx); err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	updated, err := service.RefreshPlayback(ctx, inventory.PlaybackRefreshRequest{
		ConnectionID: connection.ID, AccountRemoteID: "alex", RemoteItemID: "arrival",
	})
	if err != nil || !updated.Updated {
		t.Fatalf("RefreshPlayback() = %+v, %v", updated, err)
	}
	items, err := store.ListAccountItems(ctx)
	if err != nil || len(items) != 1 || items[0].Playback.Status != providers.PlaybackWatched {
		t.Fatalf("account items = %#v, %v", items, err)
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
	service := inventory.NewService(store, connectionService, peopleService, registry, zerolog.Nop())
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

func TestScanLimitsConcurrentReadsPerServer(t *testing.T) {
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
	adapter := concurrentAdapter{started: make(chan string, 3), release: make(chan struct{}, 3)}
	registry := providers.NewTestRegistry(map[providers.Kind]providers.Adapter{providers.Jellyfin: adapter})
	connectionService := connections.NewService(store, registry, secretManager)
	peopleService := people.NewService(store)
	service := inventory.NewService(store, connectionService, peopleService, registry, zerolog.Nop())
	connection, err := connectionService.Create(ctx, connections.CreateInput{
		Kind: providers.Jellyfin, Name: "Server", BaseURL: "http://server.test", Token: "token",
	})
	if err != nil {
		t.Fatalf("Create(connection) error = %v", err)
	}
	for index, account := range connection.Accounts {
		person, err := peopleService.Create(ctx, account.Name)
		if err != nil {
			t.Fatalf("Create(person %d) error = %v", index, err)
		}
		if _, err := peopleService.MapAccount(ctx, person.ID, account.ID); err != nil {
			t.Fatalf("MapAccount(%d) error = %v", index, err)
		}
	}

	done := make(chan error, 1)
	go func() {
		_, err := service.Scan(ctx)
		done <- err
	}()
	for range 2 {
		select {
		case <-adapter.started:
		case <-time.After(time.Second):
			t.Fatal("concurrent inventory read did not start")
		}
	}
	select {
	case account := <-adapter.started:
		t.Fatalf("third inventory read %q started before a slot was available", account)
	case <-time.After(25 * time.Millisecond):
	}
	adapter.release <- struct{}{}
	select {
	case <-adapter.started:
	case <-time.After(time.Second):
		t.Fatal("third inventory read did not start after a slot was released")
	}
	adapter.release <- struct{}{}
	adapter.release <- struct{}{}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Scan() error = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("scan did not complete")
	}
}
