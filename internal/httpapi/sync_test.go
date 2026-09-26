package httpapi

import (
	"bytes"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/nuxencs/seigo/internal/connections"
	"github.com/nuxencs/seigo/internal/inventory"
	"github.com/nuxencs/seigo/internal/people"
	"github.com/nuxencs/seigo/internal/providers"
	"github.com/nuxencs/seigo/internal/storage"
	syncdomain "github.com/nuxencs/seigo/internal/sync"
	"github.com/rs/zerolog"
)

func TestSyncPlanResponseOmitsMutations(t *testing.T) {
	t.Parallel()

	server, store, plan := syncPlanFixture(t, 2001)
	router := chi.NewRouter()
	router.Get("/api/v1/sync-plans/{id}", server.getSyncPlan)
	writer := httptest.NewRecorder()
	router.ServeHTTP(writer, httptest.NewRequest(http.MethodGet, "/api/v1/sync-plans/"+plan.ID, nil))
	if writer.Code != http.StatusOK {
		t.Fatalf("GET plan status = %d: %s", writer.Code, writer.Body.String())
	}
	var response syncdomain.Plan
	if err := json.Unmarshal(writer.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode plan: %v", err)
	}
	if len(response.Mutations) != 0 || response.MutationCount != 2001 {
		t.Fatalf("GET plan returned %d mutations, count %d, response bytes %d; want summary only", len(response.Mutations), response.MutationCount, writer.Body.Len())
	}
	if bytes.Contains(writer.Body.Bytes(), []byte(`"mutations"`)) {
		t.Fatal("plan summary includes the mutations field")
	}
	complete, err := store.SyncPlan(t.Context(), plan.ID)
	if err != nil || len(complete.Mutations) != 2001 {
		t.Fatalf("internal plan contains %d mutations, error %v; want all 2001 for apply", len(complete.Mutations), err)
	}
}

func TestSyncMutationPagesAreBoundedAndStable(t *testing.T) {
	t.Parallel()
	server, store, plan := syncPlanFixture(t, 2001)
	other := plan
	other.ID = "other-plan"
	other.Mutations = nil
	if err := store.SaveSyncPreview(t.Context(), other.PersonID, other.BaselineAccountID, other, nil); err != nil {
		t.Fatalf("SaveSyncPreview(other): %v", err)
	}
	router := chi.NewRouter()
	router.Get("/api/v1/sync-plans/{id}/mutations", server.getSyncPlanMutations)
	for _, test := range []struct {
		name, query          string
		offset, limit, count int
	}{
		{name: "first", limit: 50, count: 50},
		{name: "second", query: "?offset=50&limit=50", offset: 50, limit: 50, count: 50},
		{name: "repeat first", limit: 50, count: 50},
		{name: "last", query: "?offset=2000", offset: 2000, limit: 50, count: 1},
		{name: "past end", query: "?offset=3000", offset: 3000, limit: 50, count: 0},
		{name: "maximum", query: "?limit=1000", limit: 100, count: 100},
		{name: "zero uses default", query: "?limit=0", limit: 50, count: 50},
	} {
		t.Run(test.name, func(t *testing.T) {
			writer := httptest.NewRecorder()
			router.ServeHTTP(writer, httptest.NewRequest(http.MethodGet, "/api/v1/sync-plans/"+plan.ID+"/mutations"+test.query, nil))
			if writer.Code != http.StatusOK {
				t.Fatalf("GET page status = %d: %s", writer.Code, writer.Body.String())
			}
			var page syncdomain.MutationPage
			if err := json.Unmarshal(writer.Body.Bytes(), &page); err != nil {
				t.Fatalf("decode page: %v", err)
			}
			if len(page.Mutations) != test.count || page.Mutations == nil || page.Pagination.Total != 2001 || page.Pagination.Offset != test.offset || page.Pagination.Limit != test.limit {
				t.Fatalf("page has %d mutations, pagination %+v", len(page.Mutations), page.Pagination)
			}
			for index, mutation := range page.Mutations {
				if want := fmt.Sprintf("mutation-%05d", test.offset+index); mutation.ID != want {
					t.Fatalf("mutation %d ID = %q, want %q", index, mutation.ID, want)
				}
				if mutation.Destination.Title != "Arrival" || mutation.PlanID != plan.ID {
					t.Fatalf("mutation destination/plan = %q/%q", mutation.Destination.Title, mutation.PlanID)
				}
			}
		})
	}
	for _, path := range []string{
		"/api/v1/sync-plans/missing/mutations",
		"/api/v1/sync-plans/plan/mutations?offset=-1",
		"/api/v1/sync-plans/plan/mutations?limit=-1",
		"/api/v1/sync-plans/plan/mutations?limit=invalid",
	} {
		writer := httptest.NewRecorder()
		router.ServeHTTP(writer, httptest.NewRequest(http.MethodGet, path, nil))
		want := http.StatusBadRequest
		if strings.Contains(path, "/missing/") {
			want = http.StatusNotFound
		}
		if writer.Code != want {
			t.Errorf("GET %s status = %d, want %d", path, writer.Code, want)
		}
	}
	writer := httptest.NewRecorder()
	router.ServeHTTP(writer, httptest.NewRequest(http.MethodGet, "/api/v1/sync-plans/other-plan/mutations", nil))
	var empty syncdomain.MutationPage
	if err := json.Unmarshal(writer.Body.Bytes(), &empty); err != nil || writer.Code != http.StatusOK || empty.Pagination.Total != 0 || len(empty.Mutations) != 0 {
		t.Fatalf("empty plan page = %+v, status %d, error %v", empty, writer.Code, err)
	}
}

func TestAppliedSyncPlanResponseOmitsMutations(t *testing.T) {
	t.Parallel()
	server, store, plan := syncPlanFixture(t, 1001)
	if err := store.SetPlanStatus(t.Context(), plan.ID, syncdomain.PlanApplied, time.Now()); err != nil {
		t.Fatalf("SetPlanStatus(): %v", err)
	}
	router := chi.NewRouter()
	router.Post("/api/v1/sync-plans/{id}/apply", server.applySyncPlan)
	writer := httptest.NewRecorder()
	router.ServeHTTP(writer, httptest.NewRequest(http.MethodPost, "/api/v1/sync-plans/"+plan.ID+"/apply", nil))
	var response syncdomain.Plan
	if err := json.Unmarshal(writer.Body.Bytes(), &response); err != nil || writer.Code != http.StatusOK {
		t.Fatalf("apply response status %d, error %v", writer.Code, err)
	}
	if response.MutationCount != 1001 || response.Status != syncdomain.PlanApplied || bytes.Contains(writer.Body.Bytes(), []byte(`"mutations"`)) {
		t.Fatalf("apply summary = %s", writer.Body.String())
	}
}

func TestSyncPreviewResponseOmitsMutations(t *testing.T) {
	t.Parallel()
	server, store, plan := syncPlanFixture(t, 0)
	ctx := t.Context()
	now := plan.CreatedAt
	account := connections.RemoteAccount{ID: "destination-account", ConnectionID: "destination", RemoteID: "user", Name: "Alex", CredentialState: providers.CredentialConnection, LastSeenAt: now}
	destination := connections.Connection{
		ID: "destination", Kind: providers.Jellyfin, Name: "Destination", BaseURL: "http://destination.test", ServerID: "destination", ServerName: "Destination", Status: "available",
		EncryptedToken: []byte("sealed"), LastCheckedAt: now, CreatedAt: now, UpdatedAt: now, Accounts: []connections.RemoteAccount{account},
		Libraries: []connections.Library{{ID: "destination-library", ConnectionID: "destination", RemoteID: "movies", Name: "Movies", CollectionType: "movies", Supported: true, Enabled: true}},
	}
	if err := store.SaveConnectionSnapshot(ctx, destination); err != nil {
		t.Fatalf("SaveConnectionSnapshot(destination): %v", err)
	}
	if err := store.CreateMapping(ctx, people.Mapping{ID: "destination-mapping", PersonID: plan.PersonID, Account: account, CreatedAt: now}); err != nil {
		t.Fatalf("CreateMapping(destination): %v", err)
	}
	item := inventory.AccountItem{
		ID: "destination-item", PersonID: plan.PersonID, RemoteAccountID: account.ID, LibraryID: "destination-library", ConnectionID: destination.ID, ProviderKind: destination.Kind,
		RemoteID: "movie", MediaType: providers.MediaMovie, Title: "Arrival", NormalizedTitle: "arrival", ScannedAt: now, Playback: providers.Playback{Status: providers.PlaybackWatched},
	}
	if err := store.ReplaceInventory(ctx, account.ID, item.LibraryID, []inventory.AccountItem{item}); err != nil {
		t.Fatalf("ReplaceInventory(destination): %v", err)
	}
	if err := store.ReplaceMatchResults(ctx, inventory.MatchResult{Decisions: []inventory.Decision{
		{ServerItemID: "item", CanonicalID: "canonical", Status: inventory.MatchAutomatic, Reason: "test"},
		{ServerItemID: item.ID, CanonicalID: "canonical", Status: inventory.MatchAutomatic, Reason: "test"},
	}}); err != nil {
		t.Fatalf("ReplaceMatchResults(): %v", err)
	}
	server.sync = syncdomain.NewService(store, inventory.NewService(store, nil, nil, nil, zerolog.Nop()), nil, people.NewService(store), nil, zerolog.Nop())
	router := chi.NewRouter()
	router.Post("/api/v1/people/{id}/sync-preview", server.previewInitialSync)
	request := httptest.NewRequest(http.MethodPost, "/api/v1/people/"+plan.PersonID+"/sync-preview", strings.NewReader(`{"baseline_account_id":"account"}`))
	request.Header.Set("Content-Type", "application/json")
	writer := httptest.NewRecorder()
	router.ServeHTTP(writer, request)
	var response syncdomain.Plan
	if err := json.Unmarshal(writer.Body.Bytes(), &response); err != nil || writer.Code != http.StatusCreated {
		t.Fatalf("preview response status %d, error %v: %s", writer.Code, err, writer.Body.String())
	}
	if response.MutationCount != 1 || bytes.Contains(writer.Body.Bytes(), []byte(`"mutations"`)) {
		t.Fatalf("preview summary = %s", writer.Body.String())
	}
}

func syncPlanFixture(t *testing.T, mutationCount int) (*Server, *storage.Store, syncdomain.Plan) {
	t.Helper()
	ctx := t.Context()
	store, err := storage.Open(ctx, "sqlite://"+filepath.Join(t.TempDir(), "seigo.db"))
	if err != nil {
		t.Fatalf("storage.Open(): %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	now := time.Unix(1_700_000_000, 0).UTC()
	account := connections.RemoteAccount{ID: "account", ConnectionID: "connection", RemoteID: "user", Name: "Alex", CredentialState: providers.CredentialConnection, LastSeenAt: now}
	connection := connections.Connection{
		ID: "connection", Kind: providers.Jellyfin, Name: "Jellyfin", BaseURL: "http://server.test", ServerID: "server", ServerName: "Server", Status: "available",
		EncryptedToken: []byte("sealed"), LastCheckedAt: now, CreatedAt: now, UpdatedAt: now, Accounts: []connections.RemoteAccount{account},
		Libraries: []connections.Library{{ID: "library", ConnectionID: "connection", RemoteID: "movies", Name: "Movies", CollectionType: "movies", Supported: true, Enabled: true}},
	}
	if err := store.SaveConnectionSnapshot(ctx, connection); err != nil {
		t.Fatalf("SaveConnectionSnapshot(): %v", err)
	}
	person := people.Person{ID: "person", Name: "Alex", CreatedAt: now, UpdatedAt: now}
	if err := store.CreatePerson(ctx, person); err != nil {
		t.Fatalf("CreatePerson(): %v", err)
	}
	if err := store.CreateMapping(ctx, people.Mapping{ID: "mapping", PersonID: person.ID, Account: account, CreatedAt: now}); err != nil {
		t.Fatalf("CreateMapping(): %v", err)
	}
	item := inventory.AccountItem{
		ID: "item", PersonID: person.ID, RemoteAccountID: account.ID, LibraryID: "library", ConnectionID: connection.ID, ProviderKind: connection.Kind,
		RemoteID: "movie", MediaType: providers.MediaMovie, Title: "Arrival", NormalizedTitle: "arrival", ScannedAt: now,
	}
	if err := store.ReplaceInventory(ctx, account.ID, "library", []inventory.AccountItem{item}); err != nil {
		t.Fatalf("ReplaceInventory(): %v", err)
	}
	plan := syncdomain.Plan{ID: "plan", PersonID: person.ID, BaselineAccountID: account.ID, Status: syncdomain.PlanPreview, CreatedAt: now}
	for index := range mutationCount {
		mutationID := fmt.Sprintf("mutation-%05d", mutationCount-index-1)
		plan.Mutations = append(plan.Mutations, syncdomain.Mutation{
			ID: mutationID, PlanID: plan.ID, IdempotencyKey: mutationID, CanonicalID: "canonical", Destination: item,
			From: providers.Playback{Status: providers.PlaybackUnwatched}, To: providers.Playback{Status: providers.PlaybackWatched}, State: syncdomain.MutationPending,
		})
	}
	if err := store.SaveSyncPreview(ctx, person.ID, account.ID, plan, nil); err != nil {
		t.Fatalf("SaveSyncPreview(): %v", err)
	}
	service := syncdomain.NewService(store, nil, nil, nil, nil, zerolog.Nop())
	return &Server{sync: service, store: store, logger: zerolog.Nop()}, store, plan
}
