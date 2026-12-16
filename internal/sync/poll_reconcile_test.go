package sync_test

import (
	"context"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nuxencs/seigo/internal/connections"
	"github.com/nuxencs/seigo/internal/inventory"
	"github.com/nuxencs/seigo/internal/people"
	"github.com/nuxencs/seigo/internal/providers"
	"github.com/nuxencs/seigo/internal/secrets"
	"github.com/nuxencs/seigo/internal/storage"
	syncdomain "github.com/nuxencs/seigo/internal/sync"
	"github.com/rs/zerolog"
)

type pollSyncAdapter struct {
	mu          sync.Mutex
	items       map[string][]providers.InventoryItem
	sessions    map[string][]providers.ActiveSession
	writes      []providers.StateWriteRequest
	fullReads   atomic.Int64
	activeReads atomic.Int64
	singleReads atomic.Int64
}

func (adapter *pollSyncAdapter) Inspect(_ context.Context, endpoint providers.Endpoint) (providers.ServerInfo, error) {
	return providers.ServerInfo{ID: endpoint.BaseURL, Name: endpoint.BaseURL, Version: "1"}, nil
}

func (adapter *pollSyncAdapter) DiscoverAccounts(context.Context, providers.Endpoint, providers.ServerInfo) ([]providers.RemoteAccount, error) {
	return []providers.RemoteAccount{{RemoteID: "alex", Name: "Alex", IsAdministrator: true, CredentialState: providers.CredentialConnection}}, nil
}

func (adapter *pollSyncAdapter) DiscoverLibraries(context.Context, providers.Endpoint) ([]providers.Library, error) {
	return []providers.Library{{RemoteID: "movies", Name: "Movies", CollectionType: "movies", Supported: true}}, nil
}

func (adapter *pollSyncAdapter) ReadInventory(_ context.Context, request providers.InventoryRequest) ([]providers.InventoryItem, error) {
	adapter.fullReads.Add(1)
	adapter.mu.Lock()
	defer adapter.mu.Unlock()
	return append([]providers.InventoryItem(nil), adapter.items[request.Endpoint.BaseURL]...), nil
}

func (adapter *pollSyncAdapter) ReadAccountPlayback(_ context.Context, request providers.InventoryRequest) ([]providers.PlaybackRecord, error) {
	adapter.mu.Lock()
	defer adapter.mu.Unlock()
	items := adapter.items[request.Endpoint.BaseURL]
	records := make([]providers.PlaybackRecord, len(items))
	for i, item := range items {
		records[i] = providers.PlaybackRecord{RemoteID: item.RemoteID, Playback: item.Playback}
	}
	return records, nil
}

func (adapter *pollSyncAdapter) ReadActivePlayback(_ context.Context, request providers.InventoryRequest) ([]providers.PlaybackRecord, error) {
	adapter.activeReads.Add(1)
	adapter.mu.Lock()
	defer adapter.mu.Unlock()
	records := make([]providers.PlaybackRecord, 0)
	for _, item := range adapter.items[request.Endpoint.BaseURL] {
		if item.Playback.Status != providers.PlaybackUnwatched {
			records = append(records, providers.PlaybackRecord{RemoteID: item.RemoteID, Playback: item.Playback})
		}
	}
	return records, nil
}

func (adapter *pollSyncAdapter) ReadPlayback(_ context.Context, request providers.PlaybackReadRequest) (providers.Playback, bool, error) {
	adapter.singleReads.Add(1)
	adapter.mu.Lock()
	defer adapter.mu.Unlock()
	for _, item := range adapter.items[request.Endpoint.BaseURL] {
		if item.RemoteID == request.RemoteItemID {
			return item.Playback, true, nil
		}
	}
	return providers.Playback{}, false, nil
}

func (adapter *pollSyncAdapter) ActiveSessions(_ context.Context, request providers.ActiveSessionRequest) ([]providers.ActiveSession, error) {
	adapter.mu.Lock()
	defer adapter.mu.Unlock()
	return append([]providers.ActiveSession(nil), adapter.sessions[request.Endpoint.BaseURL]...), nil
}

func (adapter *pollSyncAdapter) WritePlaybackState(_ context.Context, request providers.StateWriteRequest) error {
	adapter.mu.Lock()
	defer adapter.mu.Unlock()
	adapter.writes = append(adapter.writes, request)
	items := adapter.items[request.Endpoint.BaseURL]
	for index := range items {
		if items[index].RemoteID == request.RemoteItemID {
			items[index].Playback = request.Playback
		}
	}
	return nil
}

func TestReconcilePollPropagatesChangesRetriesActiveAndTracksConflicts(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, err := storage.Open(ctx, "sqlite://"+filepath.Join(t.TempDir(), "seigo.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	secretManager, err := secrets.LoadOrCreate(filepath.Join(t.TempDir(), "secret.key"))
	if err != nil {
		t.Fatal(err)
	}

	baseTime := time.Unix(1_700_000_000, 0).UTC()
	movieOne := providers.InventoryItem{
		RemoteID: "m-1", Type: providers.MediaMovie, Title: "Arrival", Year: 2016, DurationMS: 6_900_000,
		DirectIDs: []providers.ProviderID{{Namespace: "tmdb", Value: "329865"}},
		Playback:  providers.Playback{Status: providers.PlaybackUnwatched, DurationMS: 6_900_000},
	}
	movieTwo := providers.InventoryItem{
		RemoteID: "m-2", Type: providers.MediaMovie, Title: "Dune", Year: 2021, DurationMS: 9_300_000,
		DirectIDs: []providers.ProviderID{{Namespace: "tmdb", Value: "438631"}},
		Playback:  providers.Playback{Status: providers.PlaybackUnwatched, DurationMS: 9_300_000},
	}
	adapter := &pollSyncAdapter{
		items: map[string][]providers.InventoryItem{
			"http://source.test": {movieOne, movieTwo},
			"http://dest.test":   {movieOne, movieTwo},
		},
		sessions: map[string][]providers.ActiveSession{},
	}
	registry := providers.NewTestRegistry(map[providers.Kind]providers.Adapter{providers.Jellyfin: adapter})
	connectionService := connections.NewService(store, registry, secretManager)
	peopleService := people.NewService(store)
	inventoryService := inventory.NewService(store, connectionService, peopleService, registry, zerolog.Nop())
	syncService := syncdomain.NewService(store, inventoryService, connectionService, peopleService, registry, zerolog.Nop())

	person, err := peopleService.Create(ctx, "Alex")
	if err != nil {
		t.Fatal(err)
	}
	sourceConn, err := connectionService.Create(ctx, connections.CreateInput{Kind: providers.Jellyfin, Name: "Source", BaseURL: "http://source.test", Token: "token"})
	if err != nil {
		t.Fatal(err)
	}
	destConn, err := connectionService.Create(ctx, connections.CreateInput{Kind: providers.Jellyfin, Name: "Dest", BaseURL: "http://dest.test", Token: "token"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := peopleService.MapAccount(ctx, person.ID, sourceConn.Accounts[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := peopleService.MapAccount(ctx, person.ID, destConn.Accounts[0].ID); err != nil {
		t.Fatal(err)
	}

	if _, err := inventoryService.Scan(ctx); err != nil {
		t.Fatal(err)
	}
	plan, err := syncService.Preview(ctx, person.ID, sourceConn.Accounts[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := syncService.Apply(ctx, plan.ID); err != nil {
		t.Fatal(err)
	}

	// 1. Quiet ReconcilePoll: no full reads, no writes.
	adapter.fullReads.Store(0)
	adapter.activeReads.Store(0)
	report, err := syncService.ReconcilePoll(ctx)
	if err != nil {
		t.Fatalf("ReconcilePoll(quiet) error = %v", err)
	}
	if report.ScanMode != "poll" || report.Writes != 0 || report.Observed != 0 || adapter.fullReads.Load() != 0 {
		t.Fatalf("quiet ReconcilePoll = %+v, fullReads=%d", report, adapter.fullReads.Load())
	}

	// 2. Watch m-1 on source -> ReconcilePoll propagates to dest with 0 full reads.
	adapter.mu.Lock()
	adapter.items["http://source.test"][0].Playback = providers.Playback{Status: providers.PlaybackWatched, DurationMS: 6_900_000, LastPlayedAt: baseTime.Add(time.Hour)}
	adapter.mu.Unlock()
	adapter.fullReads.Store(0)

	report, err = syncService.ReconcilePoll(ctx)
	if err != nil {
		t.Fatalf("ReconcilePoll(watch) error = %v", err)
	}
	if report.ScanMode != "poll" || report.Observed != 1 || report.Writes != 1 || adapter.fullReads.Load() != 0 {
		t.Fatalf("watch ReconcilePoll = %+v, fullReads=%d", report, adapter.fullReads.Load())
	}
	adapter.mu.Lock()
	destStatus := adapter.items["http://dest.test"][0].Playback.Status
	adapter.mu.Unlock()
	if destStatus != providers.PlaybackWatched {
		t.Fatalf("dest status = %s, want watched", destStatus)
	}

	// 3. Unwatch m-1 on source -> ReconcilePoll detects unwatch via ReadPlayback and propagates.
	adapter.mu.Lock()
	adapter.items["http://source.test"][0].Playback = providers.Playback{Status: providers.PlaybackUnwatched, DurationMS: 6_900_000}
	adapter.mu.Unlock()
	adapter.fullReads.Store(0)
	adapter.singleReads.Store(0)

	report, err = syncService.ReconcilePoll(ctx)
	if err != nil {
		t.Fatalf("ReconcilePoll(unwatch) error = %v", err)
	}
	if report.ScanMode != "poll" || report.Writes != 1 || adapter.fullReads.Load() != 0 || adapter.singleReads.Load() != 1 {
		t.Fatalf("unwatch ReconcilePoll = %+v, fullReads=%d singleReads=%d", report, adapter.fullReads.Load(), adapter.singleReads.Load())
	}
	adapter.mu.Lock()
	destStatus = adapter.items["http://dest.test"][0].Playback.Status
	adapter.mu.Unlock()
	if destStatus != providers.PlaybackUnwatched {
		t.Fatalf("dest status after unwatch = %s, want unwatched", destStatus)
	}

	// 4. Active session defers write on m-2; subsequent quiet ReconcilePoll retries via PendingPropagationGroups.
	adapter.mu.Lock()
	adapter.items["http://source.test"][1].Playback = providers.Playback{Status: providers.PlaybackWatched, DurationMS: 9_300_000, LastPlayedAt: baseTime.Add(2 * time.Hour)}
	adapter.sessions["http://dest.test"] = []providers.ActiveSession{{RemoteItemID: "m-2", AccountRemoteID: "alex"}}
	adapter.mu.Unlock()

	report, err = syncService.ReconcilePoll(ctx)
	if err != nil {
		t.Fatalf("ReconcilePoll(active session) error = %v", err)
	}
	if report.ScanMode != "poll" || report.Active != 1 || report.Writes != 0 {
		t.Fatalf("deferred ReconcilePoll = %+v, want Active=1 Writes=0", report)
	}

	adapter.mu.Lock()
	adapter.sessions["http://dest.test"] = nil
	adapter.mu.Unlock()
	adapter.fullReads.Store(0)

	report, err = syncService.ReconcilePoll(ctx)
	if err != nil {
		t.Fatalf("ReconcilePoll(retry active) error = %v", err)
	}
	if report.ScanMode != "poll" || report.Writes != 1 || report.Active != 0 || adapter.fullReads.Load() != 0 {
		t.Fatalf("retry ReconcilePoll = %+v, fullReads=%d", report, adapter.fullReads.Load())
	}

	// 5. Simultaneous contradictory actions create a conflict; a subsequent quiet poll still reports ExistingConflicts=1.
	adapter.mu.Lock()
	adapter.items["http://source.test"][0].Playback = providers.Playback{Status: providers.PlaybackWatched, DurationMS: 6_900_000, LastPlayedAt: baseTime.Add(3 * time.Hour)}
	adapter.items["http://dest.test"][0].Playback = providers.Playback{Status: providers.PlaybackInProgress, PositionMS: 600_000, DurationMS: 6_900_000, LastPlayedAt: baseTime.Add(3*time.Hour + 30*time.Second)}
	adapter.mu.Unlock()

	report, err = syncService.ReconcilePoll(ctx)
	if err != nil {
		t.Fatalf("ReconcilePoll(conflict) error = %v", err)
	}
	if report.NewConflicts != 1 || report.Conflicts != 1 {
		t.Fatalf("conflict ReconcilePoll = %+v, want NewConflicts=1", report)
	}

	adapter.fullReads.Store(0)
	report, err = syncService.ReconcilePoll(ctx)
	if err != nil {
		t.Fatalf("ReconcilePoll(existing conflict quiet) error = %v", err)
	}
	if report.ScanMode != "poll" || report.Conflicts != 1 || report.ExistingConflicts != 1 || adapter.fullReads.Load() != 0 {
		t.Fatalf("quiet existing conflict ReconcilePoll = %+v, fullReads=%d", report, adapter.fullReads.Load())
	}
}
