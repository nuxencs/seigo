package sync_test

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"strings"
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

type syncFixtureAdapter struct {
	writes       atomic.Int32
	reads        atomic.Int32
	sessionReads atomic.Int32
	mu           sync.Mutex
	states       map[string]providers.Playback
	active       map[string]bool
}

type parallelSyncAdapter struct {
	syncFixtureAdapter
	activeWrites       atomic.Int32
	maximumWrites      atomic.Int32
	writesAtBarrier    atomic.Int32
	writeBarrier       chan struct{}
	writeBarrierOnce   sync.Once
	writeBarrierTarget int32
	writeErrors        map[string]error
}

type countingSyncRepository struct {
	*storage.Store
	recordCalls   atomic.Int32
	conflictCalls atomic.Int32
}

func (repository *countingSyncRepository) RecordObservation(ctx context.Context, observation syncdomain.Observation) (bool, error) {
	repository.recordCalls.Add(1)
	return repository.Store.RecordObservation(ctx, observation)
}

func (repository *countingSyncRepository) OpenConflictForCanonical(ctx context.Context, personID, canonicalID string) (bool, error) {
	repository.conflictCalls.Add(1)
	return repository.Store.OpenConflictForCanonical(ctx, personID, canonicalID)
}

func (repository *countingSyncRepository) resetCounts() {
	repository.recordCalls.Store(0)
	repository.conflictCalls.Store(0)
}

func (adapter *syncFixtureAdapter) Inspect(_ context.Context, endpoint providers.Endpoint) (providers.ServerInfo, error) {
	return providers.ServerInfo{ID: strings.TrimPrefix(endpoint.BaseURL, "http://"), Name: strings.TrimPrefix(endpoint.BaseURL, "http://"), Version: "1"}, nil
}

func (adapter *syncFixtureAdapter) DiscoverAccounts(context.Context, providers.Endpoint, providers.ServerInfo) ([]providers.RemoteAccount, error) {
	return []providers.RemoteAccount{{RemoteID: "alex", Name: "Alex", CredentialState: providers.CredentialConnection}}, nil
}

func (adapter *syncFixtureAdapter) DiscoverLibraries(context.Context, providers.Endpoint) ([]providers.Library, error) {
	return []providers.Library{{RemoteID: "movies", Name: "Movies", CollectionType: "movies", Supported: true}}, nil
}

func (adapter *syncFixtureAdapter) ReadInventory(_ context.Context, request providers.InventoryRequest) ([]providers.InventoryItem, error) {
	adapter.reads.Add(1)
	adapter.mu.Lock()
	playback := adapter.states[request.Endpoint.BaseURL]
	adapter.mu.Unlock()
	return []providers.InventoryItem{{
		RemoteID: "arrival", Type: providers.MediaMovie, Title: "Arrival", Year: 2016,
		DirectIDs: []providers.ProviderID{{Namespace: "tmdb", Value: "329865"}},
		Playback:  playback,
	}}, nil
}

func (adapter *syncFixtureAdapter) ReadPlayback(_ context.Context, request providers.PlaybackReadRequest) (providers.Playback, bool, error) {
	if request.RemoteItemID != "arrival" {
		return providers.Playback{}, false, nil
	}
	adapter.mu.Lock()
	defer adapter.mu.Unlock()
	return adapter.states[request.Endpoint.BaseURL], true, nil
}

func (adapter *syncFixtureAdapter) WritePlaybackState(_ context.Context, request providers.StateWriteRequest) error {
	adapter.writes.Add(1)
	adapter.mu.Lock()
	adapter.states[request.Endpoint.BaseURL] = request.Playback
	adapter.mu.Unlock()
	return nil
}

func (adapter *syncFixtureAdapter) ActiveSessions(_ context.Context, request providers.ActiveSessionRequest) ([]providers.ActiveSession, error) {
	adapter.sessionReads.Add(1)
	adapter.mu.Lock()
	defer adapter.mu.Unlock()
	if adapter.active[request.Endpoint.BaseURL] {
		return []providers.ActiveSession{{RemoteItemID: "arrival", AccountRemoteID: "alex", AccountName: "Alex"}}, nil
	}
	return []providers.ActiveSession{}, nil
}

func (adapter *syncFixtureAdapter) setState(endpoint string, playback providers.Playback) {
	adapter.mu.Lock()
	adapter.states[endpoint] = playback
	adapter.mu.Unlock()
}

func (adapter *parallelSyncAdapter) WritePlaybackState(ctx context.Context, request providers.StateWriteRequest) error {
	active := adapter.activeWrites.Add(1)
	defer adapter.activeWrites.Add(-1)
	for {
		maximum := adapter.maximumWrites.Load()
		if active <= maximum || adapter.maximumWrites.CompareAndSwap(maximum, active) {
			break
		}
	}
	if adapter.writesAtBarrier.Add(1) >= adapter.writeBarrierTarget {
		adapter.writeBarrierOnce.Do(func() { close(adapter.writeBarrier) })
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-adapter.writeBarrier:
	case <-time.After(250 * time.Millisecond):
		return errors.New("destination writes did not overlap")
	}
	adapter.mu.Lock()
	writeErr := adapter.writeErrors[request.Endpoint.BaseURL]
	adapter.mu.Unlock()
	if writeErr != nil {
		return writeErr
	}
	return adapter.syncFixtureAdapter.WritePlaybackState(ctx, request)
}

func TestProviderKindsShareSyncScenario(t *testing.T) {
	for _, kind := range []providers.Kind{providers.Plex, providers.Jellyfin, providers.Emby} {
		t.Run(string(kind), func(t *testing.T) {
			t.Parallel()
			testProviderSyncScenario(t, kind)
		})
	}
}

func TestReconcilePropagatesIndependentDestinationsConcurrently(t *testing.T) {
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
	adapter := &parallelSyncAdapter{
		syncFixtureAdapter: syncFixtureAdapter{states: map[string]providers.Playback{}, active: map[string]bool{}},
		writeBarrier:       make(chan struct{}),
		writeBarrierTarget: 2,
		writeErrors:        make(map[string]error),
	}
	registry := providers.NewTestRegistry(map[providers.Kind]providers.Adapter{providers.Jellyfin: adapter})
	connectionService := connections.NewService(store, registry, secretManager)
	peopleService := people.NewService(store)
	inventoryService := inventory.NewService(store, connectionService, peopleService, registry, zerolog.Nop())
	var logs bytes.Buffer
	syncService := syncdomain.NewService(
		store, inventoryService, connectionService, peopleService, registry,
		zerolog.New(&logs),
	)

	connectionURLs := []string{
		"http://source.test",
		"http://destination-one.test",
		"http://destination-two.test",
		"http://destination-three.test",
		"http://destination-active.test",
	}
	connectionsList := make([]connections.Connection, 0, len(connectionURLs))
	for _, baseURL := range connectionURLs {
		adapter.states[baseURL] = providers.Playback{Status: providers.PlaybackUnwatched, DurationMS: 6_960_000}
		connection, createErr := connectionService.Create(ctx, connections.CreateInput{
			Kind: providers.Jellyfin, Name: baseURL, BaseURL: baseURL, Token: "token",
		})
		if createErr != nil {
			t.Fatalf("Create(%s) error = %v", baseURL, createErr)
		}
		connectionsList = append(connectionsList, connection)
	}
	person, err := peopleService.Create(ctx, "Alex")
	if err != nil {
		t.Fatalf("Create(Person) error = %v", err)
	}
	for _, connection := range connectionsList {
		if _, err := peopleService.MapAccount(ctx, person.ID, connection.Accounts[0].ID); err != nil {
			t.Fatalf("MapAccount(%s) error = %v", connection.Name, err)
		}
	}
	if _, err := inventoryService.Scan(ctx); err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	plan, err := syncService.Preview(ctx, person.ID, connectionsList[0].Accounts[0].ID)
	if err != nil {
		t.Fatalf("Preview() error = %v", err)
	}
	if applied, applyErr := syncService.Apply(ctx, plan.ID); applyErr != nil || applied.Status != syncdomain.PlanApplied {
		t.Fatalf("Apply() = %#v, %v", applied, applyErr)
	}

	adapter.setState(connectionURLs[0], providers.Playback{
		Status: providers.PlaybackWatched, DurationMS: 6_960_000, LastPlayedAt: time.Now().UTC().Add(-time.Minute),
	})
	adapter.mu.Lock()
	adapter.active[connectionURLs[4]] = true
	adapter.mu.Unlock()
	report, err := syncService.ReconcileWebhook(ctx, syncdomain.PlaybackRefreshHint{
		ConnectionID: connectionsList[0].ID, AccountRemoteID: "alex", RemoteItemID: "arrival",
	})
	if err != nil {
		t.Fatalf("ReconcileWebhook() error = %v", err)
	}
	if report.Writes != 3 || report.Active != 1 || report.Failed != 0 {
		t.Fatalf("ReconcileWebhook() = %#v, want 3 writes, 1 active, and no failures", report)
	}
	if maximum := adapter.maximumWrites.Load(); maximum < 2 {
		t.Fatalf("maximum concurrent destination writes = %d, want at least 2", maximum)
	}
	if reads := adapter.sessionReads.Load(); reads != 4 {
		t.Fatalf("active-session reads = %d, want one for each of 4 destination servers", reads)
	}
	if output := logs.String(); !strings.Contains(output, `"active_session_fetches":4`) ||
		!strings.Contains(output, `"provider_write_operations":3`) || !strings.Contains(output, `"provider_operation_max_concurrent":`) ||
		!strings.Contains(output, `"message":"initial synchronization preview created"`) ||
		!strings.Contains(output, `"message":"initial synchronization started"`) ||
		!strings.Contains(output, `"message":"initial synchronization completed"`) {
		t.Fatalf("propagation metrics log = %q", output)
	}
	adapter.mu.Lock()
	for _, baseURL := range connectionURLs[1:4] {
		if state := adapter.states[baseURL].Status; state != providers.PlaybackWatched {
			t.Errorf("destination %s status = %q, want %q", baseURL, state, providers.PlaybackWatched)
		}
	}
	if state := adapter.states[connectionURLs[4]].Status; state != providers.PlaybackUnwatched {
		t.Errorf("active destination status = %q, want %q", state, providers.PlaybackUnwatched)
	}
	adapter.mu.Unlock()

	adapter.setState(connectionURLs[0], providers.Playback{
		Status: providers.PlaybackInProgress, PositionMS: 600_000, DurationMS: 6_960_000,
		LastPlayedAt: time.Now().UTC(),
	})
	adapter.mu.Lock()
	adapter.active[connectionURLs[4]] = false
	adapter.writeErrors[connectionURLs[2]] = errors.New("provider unavailable")
	adapter.mu.Unlock()
	report, err = syncService.ReconcileWebhook(ctx, syncdomain.PlaybackRefreshHint{
		ConnectionID: connectionsList[0].ID, AccountRemoteID: "alex", RemoteItemID: "arrival",
	})
	if err != nil {
		t.Fatalf("ReconcileWebhook(partial failure) error = %v", err)
	}
	if report.Writes != 3 || report.Failed != 1 || report.Active != 0 {
		t.Fatalf("ReconcileWebhook(partial failure) = %#v, want 3 writes and 1 isolated failure", report)
	}
	adapter.mu.Lock()
	delete(adapter.writeErrors, connectionURLs[2])
	adapter.mu.Unlock()
	report, err = syncService.Reconcile(ctx)
	if err != nil || report.Writes != 1 || report.Failed != 0 {
		t.Fatalf("Reconcile(retry failed destination) = %#v, %v", report, err)
	}
}

func TestApplyPropagatesInitialSyncConcurrently(t *testing.T) {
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
	adapter := &parallelSyncAdapter{
		syncFixtureAdapter: syncFixtureAdapter{states: map[string]providers.Playback{}, active: map[string]bool{}},
		writeBarrier:       make(chan struct{}),
		writeBarrierTarget: 2,
		writeErrors:        make(map[string]error),
	}
	registry := providers.NewTestRegistry(map[providers.Kind]providers.Adapter{providers.Jellyfin: adapter})
	connectionService := connections.NewService(store, registry, secretManager)
	peopleService := people.NewService(store)
	inventoryService := inventory.NewService(store, connectionService, peopleService, registry, zerolog.Nop())
	syncService := syncdomain.NewService(store, inventoryService, connectionService, peopleService, registry, zerolog.Nop())

	connectionURLs := []string{
		"http://source.test",
		"http://destination-one.test",
		"http://destination-two.test",
		"http://destination-three.test",
		"http://destination-four.test",
	}
	connectionsList := make([]connections.Connection, 0, len(connectionURLs))
	for index, baseURL := range connectionURLs {
		state := providers.Playback{Status: providers.PlaybackUnwatched, DurationMS: 6_960_000}
		if index == 0 {
			state.Status = providers.PlaybackWatched
			state.LastPlayedAt = time.Now().UTC().Add(-time.Minute)
		}
		adapter.states[baseURL] = state
		connection, createErr := connectionService.Create(ctx, connections.CreateInput{
			Kind: providers.Jellyfin, Name: baseURL, BaseURL: baseURL, Token: "token",
		})
		if createErr != nil {
			t.Fatalf("Create(%s) error = %v", baseURL, createErr)
		}
		connectionsList = append(connectionsList, connection)
	}
	person, err := peopleService.Create(ctx, "Alex")
	if err != nil {
		t.Fatalf("Create(Person) error = %v", err)
	}
	for _, connection := range connectionsList {
		if _, err := peopleService.MapAccount(ctx, person.ID, connection.Accounts[0].ID); err != nil {
			t.Fatalf("MapAccount(%s) error = %v", connection.Name, err)
		}
	}
	if _, err := inventoryService.Scan(ctx); err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	plan, err := syncService.Preview(ctx, person.ID, connectionsList[0].Accounts[0].ID)
	if err != nil {
		t.Fatalf("Preview() error = %v", err)
	}
	if plan.MutationCount != 4 {
		t.Fatalf("Preview() mutation count = %d, want 4", plan.MutationCount)
	}
	adapter.mu.Lock()
	adapter.active[connectionURLs[1]] = true
	adapter.writeErrors[connectionURLs[2]] = errors.New("provider unavailable")
	adapter.mu.Unlock()
	first, err := syncService.Apply(ctx, plan.ID)
	if err != nil || first.Status != syncdomain.PlanFailed {
		t.Fatalf("Apply(partial failure) = %#v, %v", first, err)
	}
	if writes := adapter.writes.Load(); writes != 2 {
		t.Fatalf("provider writes after partial failure = %d, want 2", writes)
	}
	if maximum := adapter.maximumWrites.Load(); maximum < 2 {
		t.Fatalf("maximum concurrent initial-sync writes = %d, want at least 2", maximum)
	}
	if reads := adapter.sessionReads.Load(); reads != 4 {
		t.Fatalf("active-session reads after first apply = %d, want 4", reads)
	}
	peopleList, err := peopleService.List(ctx)
	if err != nil || len(peopleList) != 1 || peopleList[0].InitializedAt != nil {
		t.Fatalf("Person after partial failure = %#v, %v", peopleList, err)
	}
	adapter.mu.Lock()
	adapter.active[connectionURLs[1]] = false
	delete(adapter.writeErrors, connectionURLs[2])
	adapter.mu.Unlock()
	applied, err := syncService.Apply(ctx, plan.ID)
	if err != nil || applied.Status != syncdomain.PlanApplied {
		t.Fatalf("Apply(retry) = %#v, %v", applied, err)
	}
	if writes := adapter.writes.Load(); writes != 4 {
		t.Fatalf("provider writes after retry = %d, want 4", writes)
	}
	if reads := adapter.sessionReads.Load(); reads != 6 {
		t.Fatalf("active-session reads after retry = %d, want 6", reads)
	}
	peopleList, err = peopleService.List(ctx)
	if err != nil || len(peopleList) != 1 || peopleList[0].InitializedAt == nil {
		t.Fatalf("Person after successful retry = %#v, %v", peopleList, err)
	}
}

func testProviderSyncScenario(t *testing.T, kind providers.Kind) {
	t.Helper()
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
	adapter := &syncFixtureAdapter{
		states: map[string]providers.Playback{
			"http://baseline.test":    {Status: providers.PlaybackWatched, DurationMS: 6_960_000},
			"http://destination.test": {Status: providers.PlaybackUnwatched, DurationMS: 6_960_000},
		},
		active: map[string]bool{},
	}
	registry := providers.NewTestRegistry(map[providers.Kind]providers.Adapter{kind: adapter})
	connectionService := connections.NewService(store, registry, secretManager)
	peopleService := people.NewService(store)
	inventoryService := inventory.NewService(store, connectionService, peopleService, registry, zerolog.Nop())
	syncRepository := &countingSyncRepository{Store: store}
	syncService := syncdomain.NewService(syncRepository, inventoryService, connectionService, peopleService, registry, zerolog.Nop())

	baseline, err := connectionService.Create(ctx, connections.CreateInput{Kind: kind, Name: "Baseline", BaseURL: "http://baseline.test", Token: "token"})
	if err != nil {
		t.Fatalf("Create(baseline) error = %v", err)
	}
	destination, err := connectionService.Create(ctx, connections.CreateInput{Kind: kind, Name: "Destination", BaseURL: "http://destination.test", Token: "token"})
	if err != nil {
		t.Fatalf("Create(destination) error = %v", err)
	}
	person, err := peopleService.Create(ctx, "Alex")
	if err != nil {
		t.Fatalf("Create(Person) error = %v", err)
	}
	if _, err := peopleService.MapAccount(ctx, person.ID, baseline.Accounts[0].ID); err != nil {
		t.Fatalf("MapAccount(baseline) error = %v", err)
	}
	if _, err := peopleService.MapAccount(ctx, person.ID, destination.Accounts[0].ID); err != nil {
		t.Fatalf("MapAccount(destination) error = %v", err)
	}
	if _, err := inventoryService.Scan(ctx); err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	plan, err := syncService.Preview(ctx, person.ID, baseline.Accounts[0].ID)
	if err != nil {
		t.Fatalf("Preview() error = %v", err)
	}
	if len(plan.Mutations) != 1 || plan.Mutations[0].To.Status != providers.PlaybackWatched {
		t.Fatalf("Preview() = %#v", plan)
	}
	first, err := syncService.Apply(ctx, plan.ID)
	if err != nil || first.Status != syncdomain.PlanApplied {
		t.Fatalf("Apply() = %#v, %v", first, err)
	}
	second, err := syncService.Apply(ctx, plan.ID)
	if err != nil || second.Status != syncdomain.PlanApplied {
		t.Fatalf("Apply(repeat) = %#v, %v", second, err)
	}
	if adapter.writes.Load() != 1 {
		t.Fatalf("provider writes = %d, want 1", adapter.writes.Load())
	}
	view, err := syncService.View(ctx)
	if err != nil || len(view.Observations) != 3 {
		t.Fatalf("View() observations = %#v, %v", view.Observations, err)
	}

	report, err := syncService.Reconcile(ctx)
	if err != nil || report.Writes != 0 || adapter.writes.Load() != 1 {
		t.Fatalf("Reconcile(echo) = %#v, writes %d, %v", report, adapter.writes.Load(), err)
	}
	syncRepository.resetCounts()
	report, err = syncService.Reconcile(ctx)
	if err != nil || report.Observed != 0 || report.Writes != 0 {
		t.Fatalf("Reconcile(unchanged) = %#v, %v", report, err)
	}
	if calls := syncRepository.recordCalls.Load(); calls != 0 {
		t.Fatalf("RecordObservation() calls for unchanged inventory = %d, want 0", calls)
	}
	if calls := syncRepository.conflictCalls.Load(); calls != 0 {
		t.Fatalf("OpenConflictForCanonical() calls for unchanged inventory = %d, want 0", calls)
	}

	actionAt := time.Now().UTC().Add(-10 * time.Minute)
	adapter.setState("http://destination.test", providers.Playback{
		Status: providers.PlaybackInProgress, PositionMS: 900_000, DurationMS: 6_960_000, LastPlayedAt: actionAt,
	})
	readsBeforeWebhook := adapter.reads.Load()
	report, err = syncService.ReconcileWebhook(ctx, syncdomain.PlaybackRefreshHint{
		ConnectionID: destination.ID, AccountRemoteID: "alex", RemoteItemID: "arrival",
	})
	if err != nil || report.Writes != 1 || adapter.writes.Load() != 2 {
		t.Fatalf("ReconcileWebhook(resume) = %#v, writes %d, %v", report, adapter.writes.Load(), err)
	}
	if adapter.reads.Load() != readsBeforeWebhook {
		t.Fatalf("targeted webhook inventory reads = %d, want %d", adapter.reads.Load(), readsBeforeWebhook)
	}

	adapter.setState("http://destination.test", providers.Playback{
		Status: providers.PlaybackWatched, DurationMS: 6_960_000, LastPlayedAt: actionAt.Add(time.Minute),
	})
	report, err = syncService.Reconcile(ctx)
	if err != nil || report.Writes != 1 || adapter.writes.Load() != 3 {
		debugView, _ := syncService.View(ctx)
		t.Fatalf("Reconcile(rewatch) = %#v, writes %d, %v, observations %#v", report, adapter.writes.Load(), err, debugView.Observations)
	}

	adapter.setState("http://destination.test", providers.Playback{Status: providers.PlaybackUnwatched, DurationMS: 6_960_000})
	report, err = syncService.Reconcile(ctx)
	if err != nil || report.Writes != 1 || adapter.writes.Load() != 4 {
		debugView, _ := syncService.View(ctx)
		t.Fatalf("Reconcile(unwatch) = %#v, writes %d, %v, observations %#v", report, adapter.writes.Load(), err, debugView.Observations)
	}

	adapter.setState("http://destination.test", providers.Playback{
		Status: providers.PlaybackWatched, DurationMS: 6_960_000, LastPlayedAt: time.Now().UTC().Add(time.Minute),
	})
	adapter.mu.Lock()
	adapter.active["http://baseline.test"] = true
	adapter.mu.Unlock()
	report, err = syncService.Reconcile(ctx)
	if err != nil || report.Active != 1 || report.Writes != 0 || adapter.writes.Load() != 4 {
		t.Fatalf("Reconcile(active) = %#v, writes %d, %v", report, adapter.writes.Load(), err)
	}
	adapter.mu.Lock()
	adapter.active["http://baseline.test"] = false
	adapter.mu.Unlock()
	report, err = syncService.Reconcile(ctx)
	if err != nil || report.Writes != 1 || adapter.writes.Load() != 5 {
		t.Fatalf("Reconcile(after active) = %#v, writes %d, %v", report, adapter.writes.Load(), err)
	}

	conflictAt := time.Now().UTC().Add(2 * time.Minute)
	adapter.setState("http://baseline.test", providers.Playback{
		Status: providers.PlaybackInProgress, PositionMS: 300_000, DurationMS: 6_960_000, LastPlayedAt: conflictAt,
	})
	adapter.setState("http://destination.test", providers.Playback{
		Status: providers.PlaybackUnwatched, DurationMS: 6_960_000, LastPlayedAt: conflictAt,
	})
	report, err = syncService.Reconcile(ctx)
	if err != nil || report.Conflicts != 1 || report.Writes != 0 || adapter.writes.Load() != 5 {
		t.Fatalf("Reconcile(conflict) = %#v, writes %d, %v", report, adapter.writes.Load(), err)
	}
	conflictView, err := syncService.View(ctx)
	if err != nil || len(conflictView.Conflicts) != 1 {
		t.Fatalf("View(conflict) = %#v, %v", conflictView.Conflicts, err)
	}
	report, err = syncService.ResolveConflict(ctx, conflictView.Conflicts[0].ID, conflictView.Conflicts[0].Left.ID)
	if err != nil || report.Writes != 1 || adapter.writes.Load() != 6 {
		t.Fatalf("ResolveConflict() = %#v, writes %d, %v", report, adapter.writes.Load(), err)
	}
}
