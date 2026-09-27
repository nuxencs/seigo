package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/nuxencs/seigo/internal/inventory"
	"github.com/nuxencs/seigo/internal/providers"
	"github.com/nuxencs/seigo/internal/storage"
	"github.com/rs/zerolog"
)

type reviewReadStore struct {
	*storage.Store
	unrelatedReads int
}

func (store *reviewReadStore) ListServerItems(ctx context.Context) ([]inventory.ServerItem, error) {
	items, err := store.Store.ListServerItems(ctx)
	store.countUnrelated(items)
	return items, err
}

func (store *reviewReadStore) MatchComponent(ctx context.Context, left, right string) (inventory.MatchComponent, error) {
	component, err := store.Store.MatchComponent(ctx, left, right)
	store.countUnrelated(component.Items)
	return component, err
}

func (store *reviewReadStore) countUnrelated(items []inventory.ServerItem) {
	for _, item := range items {
		if item.Title == "Unrelated movie" {
			store.unrelatedReads++
		}
	}
}

func TestMatchReviewDoesNotReadUnrelatedMedia(t *testing.T) {
	server, store := usabilityFixture(t)
	ctx := t.Context()
	items, err := store.ListAccountItems(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items {
		unrelated := item
		unrelated.ID += "-unrelated"
		unrelated.ServerItemID += "-unrelated"
		unrelated.RemoteID = "unrelated"
		unrelated.Title, unrelated.NormalizedTitle = "Unrelated movie", "unrelated movie"
		unrelated.DirectIDs = []providers.ProviderID{{Namespace: "imdb", Value: "unrelated"}}
		if err := store.ReplaceInventory(ctx, item.RemoteAccountID, item.LibraryID, []inventory.AccountItem{item, unrelated}); err != nil {
			t.Fatal(err)
		}
	}
	if err := server.inventory.RebuildMatches(ctx); err != nil {
		t.Fatal(err)
	}
	page, err := server.inventory.Page(ctx, inventory.PageRequest{View: inventory.PageViewReview})
	if err != nil || len(page.Candidates) != 1 {
		t.Fatalf("review candidates: %+v %v", page, err)
	}
	repository := &reviewReadStore{Store: store}
	server.inventory = inventory.NewService(repository, nil, nil, nil, zerolog.Nop())
	if err := server.inventory.RebuildMatches(ctx); err != nil {
		t.Fatal(err)
	}
	repository.unrelatedReads = 0
	router := chi.NewRouter()
	router.Post("/match-candidates/{id}/dismiss", server.dismissMatchCandidate)
	router.Post("/match-candidates/{id}/restore", server.restoreMatchCandidate)
	for _, action := range []string{"dismiss", "restore"} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/match-candidates/"+page.Candidates[0].ID+"/"+action, nil))
		if response.Code != http.StatusNoContent {
			t.Fatalf("%s: %d %s", action, response.Code, response.Body)
		}
		summary, err := store.InventorySummary(ctx, "")
		wantDismissed, wantUnmatched := 0, 0
		if action == "dismiss" {
			wantDismissed, wantUnmatched = 1, 2
		}
		if err != nil || summary.Copies != 4 || summary.Matched != 1 || summary.Dismissed != wantDismissed || summary.Unmatched != wantUnmatched {
			t.Fatalf("%s affected unrelated media or left stale counts: %+v %v", action, summary, err)
		}
	}
	if repository.unrelatedReads != 0 {
		t.Fatalf("review loaded %d unrelated server items for rematching", repository.unrelatedReads)
	}
}
