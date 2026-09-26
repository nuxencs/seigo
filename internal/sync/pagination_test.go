package sync_test

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/nuxencs/seigo/internal/connections"
	"github.com/nuxencs/seigo/internal/inventory"
	"github.com/nuxencs/seigo/internal/people"
	"github.com/nuxencs/seigo/internal/providers"
	"github.com/nuxencs/seigo/internal/secrets"
	"github.com/nuxencs/seigo/internal/storage"
	syncdomain "github.com/nuxencs/seigo/internal/sync"
	"github.com/rs/zerolog"
)

type largeSyncAdapter struct{ syncFixtureAdapter }

type previewInventoryRepository struct {
	*storage.Store
	blockFullView bool
}

func (repository *previewInventoryRepository) InventoryView(ctx context.Context) (inventory.View, error) {
	if repository.blockFullView {
		return inventory.View{}, errors.New("preview must not load the full inventory")
	}
	return repository.Store.InventoryView(ctx)
}

func (adapter *largeSyncAdapter) ReadInventory(_ context.Context, request providers.InventoryRequest) ([]providers.InventoryItem, error) {
	adapter.mu.Lock()
	playback := adapter.states[request.Endpoint.BaseURL]
	adapter.mu.Unlock()
	items := make([]providers.InventoryItem, 1001)
	for index := range items {
		items[index] = providers.InventoryItem{
			RemoteID: fmt.Sprintf("movie-%d", index), Type: providers.MediaMovie, Title: fmt.Sprintf("Movie %d", index), Year: 2020,
			DirectIDs: []providers.ProviderID{{Namespace: "tmdb", Value: fmt.Sprintf("%d", index+1)}}, Playback: playback,
		}
	}
	return items, nil
}

func TestApplyIncludesMutationsOutsidePreviewPage(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, err := storage.Open(ctx, "sqlite://"+filepath.Join(t.TempDir(), "seigo.db"))
	if err != nil {
		t.Fatalf("storage.Open(): %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	secretManager, err := secrets.LoadOrCreate(filepath.Join(t.TempDir(), "secret.key"))
	if err != nil {
		t.Fatalf("secrets.LoadOrCreate(): %v", err)
	}
	adapter := &largeSyncAdapter{states: map[string]providers.Playback{
		"http://baseline.test":    {Status: providers.PlaybackWatched},
		"http://destination.test": {Status: providers.PlaybackUnwatched},
	}, active: map[string]bool{}}
	registry := providers.NewTestRegistry(map[providers.Kind]providers.Adapter{providers.Jellyfin: adapter})
	connectionService := connections.NewService(store, registry, secretManager)
	peopleService := people.NewService(store)
	inventoryRepository := &previewInventoryRepository{Store: store}
	inventoryService := inventory.NewService(inventoryRepository, connectionService, peopleService, registry, zerolog.Nop())
	service := syncdomain.NewService(store, inventoryService, connectionService, peopleService, registry, zerolog.Nop())
	person, err := peopleService.Create(ctx, "Alex")
	if err != nil {
		t.Fatalf("Create(Person): %v", err)
	}
	baselineAccountID := ""
	for _, name := range []string{"baseline", "destination"} {
		connection, err := connectionService.Create(ctx, connections.CreateInput{Kind: providers.Jellyfin, Name: name, BaseURL: "http://" + name + ".test", Token: "token"})
		if err != nil {
			t.Fatalf("Create(%s): %v", name, err)
		}
		if _, err := peopleService.MapAccount(ctx, person.ID, connection.Accounts[0].ID); err != nil {
			t.Fatalf("MapAccount(%s): %v", name, err)
		}
		if name == "baseline" {
			baselineAccountID = connection.Accounts[0].ID
		}
	}
	if _, err := inventoryService.Scan(ctx); err != nil {
		t.Fatalf("Scan(): %v", err)
	}
	inventoryRepository.blockFullView = true
	plan, err := service.Preview(ctx, person.ID, baselineAccountID)
	if err != nil || plan.MutationCount != 1001 {
		t.Fatalf("Preview() mutation count = %d, error %v", plan.MutationCount, err)
	}
	for _, mutation := range plan.Mutations {
		if mutation.Destination.Title == "" || len(mutation.Destination.DirectIDs) != 1 || mutation.Destination.PersonID != person.ID {
			t.Fatal("preview must retain destination details")
		}
	}
	if _, err := service.Preview(ctx, person.ID, baselineAccountID); err != nil {
		t.Fatalf("repeated Preview(): %v", err)
	}
	page, err := service.PlanMutations(ctx, plan.ID, syncdomain.MutationPageRequest{Limit: 50})
	if err != nil || len(page.Mutations) != 50 {
		t.Fatalf("PlanMutations() length = %d, error %v", len(page.Mutations), err)
	}
	applied, err := service.Apply(ctx, plan.ID)
	if err != nil || applied.Status != syncdomain.PlanApplied || len(applied.Mutations) != 1001 || adapter.writes.Load() != 1001 {
		t.Fatalf("Apply() status %s, mutations %d, provider writes %d, error %v", applied.Status, len(applied.Mutations), adapter.writes.Load(), err)
	}
	if _, err := service.Apply(ctx, plan.ID); err != nil || adapter.writes.Load() != 1001 {
		t.Fatalf("repeated Apply() writes %d, error %v", adapter.writes.Load(), err)
	}
}
