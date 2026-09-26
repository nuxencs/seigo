package sync_test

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
	syncdomain "github.com/nuxencs/seigo/internal/sync"
	"github.com/rs/zerolog"
)

type accountAccessFixture struct {
	store       *storage.Store
	adapter     *syncFixtureAdapter
	connections *connections.Service
	service     *syncdomain.Service
	person      people.Person
	baseline    connections.Connection
	destination connections.Connection
}

func newAccountAccessFixture(t *testing.T) accountAccessFixture {
	t.Helper()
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
	adapter := &syncFixtureAdapter{states: map[string]providers.Playback{
		"http://baseline.test":    {Status: providers.PlaybackWatched, DurationMS: 6_960_000},
		"http://destination.test": {Status: providers.PlaybackUnwatched, DurationMS: 6_960_000},
	}, active: map[string]bool{}}
	registry := providers.NewTestRegistry(map[providers.Kind]providers.Adapter{providers.Jellyfin: adapter})
	connectionService := connections.NewService(store, registry, secretManager)
	peopleService := people.NewService(store)
	inventoryService := inventory.NewService(store, connectionService, peopleService, registry, zerolog.Nop())
	fixture := accountAccessFixture{store: store, adapter: adapter, connections: connectionService, service: syncdomain.NewService(store, inventoryService, connectionService, peopleService, registry, zerolog.Nop())}
	fixture.person, err = peopleService.Create(ctx, "Alex")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"baseline", "destination"} {
		connection, err := connectionService.Create(ctx, connections.CreateInput{Kind: providers.Jellyfin, Name: name, BaseURL: "http://" + name + ".test", Token: "token"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := peopleService.MapAccount(ctx, fixture.person.ID, connection.Accounts[0].ID); err != nil {
			t.Fatal(err)
		}
		if name == "baseline" {
			fixture.baseline = connection
		} else {
			fixture.destination = connection
		}
	}
	if _, err := inventoryService.Scan(ctx); err != nil {
		t.Fatal(err)
	}
	return fixture
}

func TestReadOnlyAccountCanSupplyInitialAndAutomaticPlayback(t *testing.T) {
	t.Parallel()
	fixture := newAccountAccessFixture(t)
	ctx := t.Context()
	if _, err := fixture.connections.SetAccountAccess(ctx, fixture.baseline.Accounts[0].ID, connections.AccessReadOnly); err != nil {
		t.Fatal(err)
	}
	refreshed, err := fixture.connections.Refresh(ctx, fixture.baseline.ID)
	if err != nil || refreshed.Accounts[0].AccessMode != connections.AccessReadOnly {
		t.Fatalf("Refresh() access = %+v, error %v", refreshed.Accounts, err)
	}
	plan, err := fixture.service.Preview(ctx, fixture.person.ID, fixture.baseline.Accounts[0].ID)
	if err != nil || plan.MutationCount != 1 || plan.Mutations[0].Destination.RemoteAccountID != fixture.destination.Accounts[0].ID {
		t.Fatalf("Preview() count %d, error %v", plan.MutationCount, err)
	}
	if applied, err := fixture.service.Apply(ctx, plan.ID); err != nil || applied.Status != syncdomain.PlanApplied || fixture.adapter.writes.Load() != 1 {
		t.Fatalf("Apply() status %s, writes %d, error %v", applied.Status, fixture.adapter.writes.Load(), err)
	}
	if _, err := fixture.service.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	fixture.adapter.setState(fixture.destination.BaseURL, providers.Playback{Status: providers.PlaybackUnwatched, DurationMS: 6_960_000, LastPlayedAt: time.Now().UTC().Add(-10 * time.Minute)})
	report, err := fixture.service.ReconcileWebhook(ctx, syncdomain.PlaybackRefreshHint{ConnectionID: fixture.destination.ID, AccountRemoteID: "alex", RemoteItemID: "arrival"})
	if err != nil || report.Writes != 0 || report.Failed != 0 || fixture.adapter.writes.Load() != 1 {
		t.Fatalf("webhook into read-only account = %+v, writes %d, error %v", report, fixture.adapter.writes.Load(), err)
	}
	fixture.adapter.setState(fixture.baseline.BaseURL, providers.Playback{Status: providers.PlaybackInProgress, PositionMS: 900_000, DurationMS: 6_960_000, LastPlayedAt: time.Now().UTC().Add(time.Minute)})
	report, err = fixture.service.Reconcile(ctx)
	if err != nil || report.Writes != 1 || report.Failed != 0 || fixture.adapter.writes.Load() != 2 {
		t.Fatalf("poll from read-only account = %+v, writes %d, error %v", report, fixture.adapter.writes.Load(), err)
	}
}

func TestReadOnlyDestinationBlocksSavedPlansAndNewPreviews(t *testing.T) {
	t.Parallel()
	fixture := newAccountAccessFixture(t)
	ctx := t.Context()
	plan, err := fixture.service.Preview(ctx, fixture.person.ID, fixture.baseline.Accounts[0].ID)
	if err != nil || plan.MutationCount != 1 {
		t.Fatalf("Preview() count %d, error %v", plan.MutationCount, err)
	}
	if _, err := fixture.connections.SetAccountAccess(ctx, fixture.destination.Accounts[0].ID, connections.AccessReadOnly); err != nil {
		t.Fatal(err)
	}
	applied, err := fixture.service.Apply(ctx, plan.ID)
	if err != nil || applied.Status != syncdomain.PlanFailed || len(applied.Mutations) != 1 || applied.Mutations[0].State != syncdomain.MutationFailed || !strings.Contains(applied.Mutations[0].ErrorMessage, "read-only") || fixture.adapter.writes.Load() != 0 {
		t.Fatalf("stale Apply() = %+v, writes %d, error %v", applied, fixture.adapter.writes.Load(), err)
	}
	peopleList, err := fixture.store.ListPeople(ctx)
	if err != nil || peopleList[0].InitializedAt != nil {
		t.Fatalf("read-only failure initialized Person: %+v, error %v", peopleList, err)
	}
	fresh, err := fixture.service.Preview(ctx, fixture.person.ID, fixture.baseline.Accounts[0].ID)
	if err != nil || fresh.MutationCount != 0 || len(fresh.Mutations) != 0 {
		t.Fatalf("fresh read-only preview = %+v, error %v", fresh, err)
	}
	if _, err := fixture.connections.SetAccountAccess(ctx, fixture.destination.Accounts[0].ID, connections.AccessReadWrite); err != nil {
		t.Fatal(err)
	}
	applied, err = fixture.service.Apply(ctx, plan.ID)
	if err != nil || applied.Status != syncdomain.PlanApplied || fixture.adapter.writes.Load() != 1 {
		t.Fatalf("retry after access restored = %+v, writes %d, error %v", applied, fixture.adapter.writes.Load(), err)
	}
}

func TestPlaybackWriteRechecksAccessAfterCredentialsWereCached(t *testing.T) {
	t.Parallel()
	fixture := newAccountAccessFixture(t)
	ctx := t.Context()
	_, account, endpoint, err := fixture.connections.InventoryAccess(ctx, fixture.destination.Accounts[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.connections.SetAccountAccess(ctx, account.ID, connections.AccessReadOnly); err != nil {
		t.Fatal(err)
	}
	err = fixture.connections.WritePlaybackState(ctx, account.ID, providers.StateWriteRequest{Endpoint: endpoint, AccountRemoteID: account.RemoteID, RemoteItemID: "arrival", Playback: providers.Playback{Status: providers.PlaybackWatched}})
	if !errors.Is(err, connections.ErrAccountReadOnly) || fixture.adapter.writes.Load() != 0 {
		t.Fatalf("write with cached credentials = %v, provider writes %d", err, fixture.adapter.writes.Load())
	}
}

func TestConflictResolutionRespectsAccountAccess(t *testing.T) {
	for _, selectedAccount := range []string{"baseline", "destination"} {
		t.Run(selectedAccount, func(t *testing.T) {
			t.Parallel()
			fixture := newAccountAccessFixture(t)
			ctx := t.Context()
			plan, err := fixture.service.Preview(ctx, fixture.person.ID, fixture.baseline.Accounts[0].ID)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := fixture.service.Apply(ctx, plan.ID); err != nil {
				t.Fatal(err)
			}
			if _, err := fixture.service.Reconcile(ctx); err != nil {
				t.Fatal(err)
			}
			conflictAt := time.Now().UTC().Add(2 * time.Minute)
			fixture.adapter.setState(fixture.baseline.BaseURL, providers.Playback{Status: providers.PlaybackInProgress, PositionMS: 300_000, DurationMS: 6_960_000, LastPlayedAt: conflictAt})
			fixture.adapter.setState(fixture.destination.BaseURL, providers.Playback{Status: providers.PlaybackUnwatched, DurationMS: 6_960_000, LastPlayedAt: conflictAt})
			report, err := fixture.service.Reconcile(ctx)
			if err != nil || report.Conflicts != 1 || report.Writes != 0 {
				t.Fatalf("create conflict = %+v, error %v", report, err)
			}
			if _, err := fixture.connections.SetAccountAccess(ctx, fixture.destination.Accounts[0].ID, connections.AccessReadOnly); err != nil {
				t.Fatal(err)
			}
			view, err := fixture.service.View(ctx)
			if err != nil || len(view.Conflicts) != 1 {
				t.Fatalf("conflict view = %+v, error %v", view.Conflicts, err)
			}
			conflict := view.Conflicts[0]
			accountID := fixture.baseline.Accounts[0].ID
			wantWrites := 0
			if selectedAccount == "destination" {
				accountID = fixture.destination.Accounts[0].ID
				wantWrites = 1
			}
			selected := conflict.Left
			if selected.RemoteAccountID != accountID {
				selected = conflict.Right
			}
			report, err = fixture.service.ResolveConflict(ctx, conflict.ID, selected.ID)
			if err != nil || report.Writes != wantWrites || report.Failed != 0 || fixture.adapter.writes.Load() != int32(1+wantWrites) {
				t.Fatalf("ResolveConflict() = %+v, provider writes %d, error %v", report, fixture.adapter.writes.Load(), err)
			}
		})
	}
}

type gatedAccessAdapter struct {
	*syncFixtureAdapter
	started chan struct{}
	release chan struct{}
}

func (adapter *gatedAccessAdapter) WritePlaybackState(ctx context.Context, request providers.StateWriteRequest) error {
	close(adapter.started)
	select {
	case <-adapter.release:
		return adapter.syncFixtureAdapter.WritePlaybackState(ctx, request)
	case <-ctx.Done():
		return ctx.Err()
	}
}

func TestReadOnlyChangeWaitsForExistingProviderWrites(t *testing.T) {
	t.Parallel()
	fixture := newAccountAccessFixture(t)
	ctx := t.Context()
	_, account, endpoint, err := fixture.connections.InventoryAccess(ctx, fixture.destination.Accounts[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	adapter := &gatedAccessAdapter{syncFixtureAdapter: fixture.adapter, started: make(chan struct{}), release: make(chan struct{}, 1)}
	t.Cleanup(func() {
		select {
		case adapter.release <- struct{}{}:
		default:
		}
	})
	registry := providers.NewTestRegistry(map[providers.Kind]providers.Adapter{providers.Jellyfin: adapter})
	service := connections.NewService(fixture.store, registry, nil)
	request := providers.StateWriteRequest{Endpoint: endpoint, AccountRemoteID: account.RemoteID, RemoteItemID: "arrival", Playback: providers.Playback{Status: providers.PlaybackWatched}}
	written := make(chan error, 1)
	go func() { written <- service.WritePlaybackState(ctx, account.ID, request) }()
	select {
	case <-adapter.started:
	case <-time.After(5 * time.Second):
		t.Fatal("provider write did not start")
	}
	changed := make(chan error, 1)
	go func() {
		_, err := service.SetAccountAccess(ctx, account.ID, connections.AccessReadOnly)
		changed <- err
	}()
	select {
	case err := <-changed:
		t.Fatalf("access change completed before existing write: %v", err)
	case <-time.After(20 * time.Millisecond):
	}
	adapter.release <- struct{}{}
	if err := <-written; err != nil {
		t.Fatalf("existing write: %v", err)
	}
	if err := <-changed; err != nil {
		t.Fatalf("access change: %v", err)
	}
	if err := service.WritePlaybackState(ctx, account.ID, request); !errors.Is(err, connections.ErrAccountReadOnly) || fixture.adapter.writes.Load() != 1 {
		t.Fatalf("write after change = %v, provider writes %d", err, fixture.adapter.writes.Load())
	}
}
