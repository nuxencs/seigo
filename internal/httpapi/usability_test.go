package httpapi

import (
	"encoding/json/v2"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nuxencs/seigo/internal/auth"
	"github.com/nuxencs/seigo/internal/automation"
	"github.com/nuxencs/seigo/internal/connections"
	"github.com/nuxencs/seigo/internal/inventory"
	"github.com/nuxencs/seigo/internal/people"
	"github.com/nuxencs/seigo/internal/providers"
	"github.com/nuxencs/seigo/internal/storage"
	syncdomain "github.com/nuxencs/seigo/internal/sync"
	"github.com/rs/zerolog"
)

func usabilityFixture(t *testing.T) (*Server, *storage.Store) {
	t.Helper()
	ctx := t.Context()
	store, err := storage.Open(ctx, "sqlite://"+filepath.Join(t.TempDir(), "seigo.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	now := time.Now().UTC()
	person := people.Person{ID: "alex", Name: "Alex", CreatedAt: now, UpdatedAt: now}
	if err := store.CreatePerson(ctx, person); err != nil {
		t.Fatal(err)
	}
	for index, name := range []string{"Plex", "Jellyfin"} {
		id := fmt.Sprint(index)
		connection := connections.Connection{
			ID: id, Kind: providers.Jellyfin, Name: name, BaseURL: "http://example.invalid", ServerID: id, ServerName: name, Status: "available", EncryptedToken: []byte("fixture"), CreatedAt: now, UpdatedAt: now, LastCheckedAt: now,
			Accounts:  []connections.RemoteAccount{{ID: "account-" + id, ConnectionID: id, RemoteID: "alex", Name: "Alex", CredentialState: providers.CredentialConnection, LastSeenAt: now}},
			Libraries: []connections.Library{{ID: "library-" + id, ConnectionID: id, RemoteID: "movies", Name: "Movies", Supported: true, Enabled: true}},
		}
		if err := store.SaveConnectionSnapshot(ctx, connection); err != nil {
			t.Fatal(err)
		}
		if err := store.CreateMapping(ctx, people.Mapping{ID: id, PersonID: person.ID, Account: connection.Accounts[0], CreatedAt: now}); err != nil {
			t.Fatal(err)
		}
		if err := store.ReplaceInventory(ctx, "account-"+id, "library-"+id, []inventory.AccountItem{{ID: "item-" + id, ServerItemID: "server-item-" + id, PersonID: person.ID, RemoteAccountID: "account-" + id, LibraryID: "library-" + id, ConnectionID: id, ProviderKind: providers.Jellyfin, RemoteID: "arrival", MediaType: providers.MediaMovie, Title: "Arrival", NormalizedTitle: "arrival", Year: 2016, ScannedAt: now}}); err != nil {
			t.Fatal(err)
		}
	}
	peopleService := people.NewService(store)
	connectionService := connections.NewService(store, providers.NewRegistry(nil), nil)
	inventoryService := inventory.NewService(store, connectionService, peopleService, nil, zerolog.Nop())
	if err := inventoryService.RebuildMatches(ctx); err != nil {
		t.Fatal(err)
	}
	return &Server{auth: auth.NewService(store, time.Hour), store: store, inventory: inventoryService, people: peopleService, connections: connectionService, logger: zerolog.Nop()}, store
}

func TestMatchDismissalClearsAttentionPersistsAndRestores(t *testing.T) {
	server, store := usabilityFixture(t)
	ctx := t.Context()
	handler := NewServer(Dependencies{Auth: server.auth, Store: store, Inventory: server.inventory, People: server.people, Connections: server.connections}, zerolog.Nop(), false)
	token, _, err := server.auth.Setup(ctx, "operator", "test-password-123")
	if err != nil {
		t.Fatal(err)
	}
	page, err := server.inventory.Page(ctx, inventory.PageRequest{View: inventory.PageViewReview})
	if err != nil || len(page.Candidates) != 1 {
		t.Fatalf("initial review: %+v %v", page, err)
	}
	candidateID := page.Candidates[0].ID
	mutate := func(action, id string) int {
		request := httptest.NewRequest(http.MethodPost, "/api/v1/match-candidates/"+id+"/"+action, nil)
		request.AddCookie(&http.Cookie{Name: sessionCookieName, Value: token})
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response.Code
	}
	if got := mutate("dismiss", candidateID); got != http.StatusNoContent {
		t.Fatalf("dismiss status %d", got)
	}
	for range 2 {
		if err := server.inventory.RebuildMatches(ctx); err != nil {
			t.Fatal(err)
		}
		page, err = server.inventory.Page(ctx, inventory.PageRequest{View: inventory.PageViewReview})
		if err != nil || len(page.Candidates) != 0 || page.Summary.Suggested != 0 || page.Summary.Conflicts != 0 || page.Summary.Dismissed != 1 {
			t.Fatalf("dismissed pair still needs attention: %+v %v", page, err)
		}
		response := httptest.NewRecorder()
		server.overview(response, httptest.NewRequest(http.MethodGet, "/api/v1/overview", nil))
		var overview struct {
			Counts struct {
				Blocked int `json:"blocked"`
			} `json:"counts"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &overview); err != nil || overview.Counts.Blocked != 0 {
			t.Fatalf("overview attention: %s %v", response.Body, err)
		}
	}
	page, err = server.inventory.Page(ctx, inventory.PageRequest{View: inventory.PageViewDismissed, Query: "arrival", Limit: 1})
	if err != nil || page.Pagination.Total != 1 || len(page.Candidates) != 1 || !page.Candidates[0].Dismissed {
		t.Fatalf("dismissed page: %+v %v", page, err)
	}
	for _, mediaType := range []providers.MediaType{providers.MediaMovie, providers.MediaEpisode} {
		summary, err := store.InventorySummary(ctx, mediaType)
		wantDismissed := 0
		if mediaType == providers.MediaMovie {
			wantDismissed = 1
		}
		if err != nil || summary.Dismissed != wantDismissed {
			t.Fatalf("%s dismissed count: got %d, want %d: %v", mediaType, summary.Dismissed, wantDismissed, err)
		}
	}
	if got := mutate("restore", candidateID); got != http.StatusNoContent {
		t.Fatalf("restore status %d", got)
	}
	page, err = server.inventory.Page(ctx, inventory.PageRequest{View: inventory.PageViewReview})
	if err != nil || len(page.Candidates) != 1 || page.Summary.Suggested != 1 || page.Summary.Dismissed != 0 {
		t.Fatalf("restored page: %+v %v", page, err)
	}
	if got := mutate("dismiss", "missing"); got != http.StatusNotFound {
		t.Fatalf("missing candidate status %d", got)
	}
}

func TestActivityRetainsRunContextAndExplainsOutcome(t *testing.T) {
	server, store := usabilityFixture(t)
	now := time.Now().UTC()
	run := automation.Run{ID: "run", Trigger: automation.TriggerWebhook, State: "running", StartedAt: now, Context: automation.RunContext{Event: "media.stop", ConnectionName: "Plex", WebhookEvents: 2, TargetedItems: 1, Targets: []automation.RunTarget{{Server: "Plex", Account: "Alex", ItemID: "arrival"}}}}
	if err := store.CreateAutomationRun(t.Context(), run); err != nil {
		t.Fatal(err)
	}
	run.State = "completed"
	run.CompletedAt = new(now.Add(time.Second))
	run.Context.ScanMode = "full"
	run.Context.FallbackReason = "item_not_in_inventory"
	run.Context.CheckedItems = 4
	run.Active = 1
	if err := store.CompleteAutomationRun(t.Context(), run); err != nil {
		t.Fatal(err)
	}
	for _, stored := range []bool{true, false} {
		if !stored {
			server.store = nil
			server.automation = automation.NewService(store, nil, nil, nil, zerolog.Nop())
		}
		page, err := server.activityFeed(httptest.NewRequest(http.MethodGet, "/api/v1/events", nil), activityQuery{Kind: "run", Limit: 50})
		if err != nil || len(page.Items) != 1 {
			t.Fatalf("feed: %+v %v", page, err)
		}
		event := page.Items[0]
		data, _ := json.Marshal(event)
		for _, want := range []string{"Webhook check completed", "Playback stopped", "Plex", "Alex", "4 account items", "not in the account's scanned library", "active destination", "deferred"} {
			if !strings.Contains(string(data), want) {
				t.Fatalf("missing %q: %s", want, data)
			}
		}
	}
}

func TestPlaybackActivityIncludesProgressAndReadableReason(t *testing.T) {
	observation := syncdomain.Observation{Playback: providers.Playback{Status: providers.PlaybackInProgress, PositionMS: 900000, DurationMS: 7200000}, Provenance: "propagated from observation opaque-id"}
	facts := playbackFacts(observation)
	data, _ := json.Marshal(facts)
	if !strings.Contains(string(data), "0:15:00 of 2:00:00") || strings.Contains(string(data), "opaque-id") {
		t.Fatalf("playback facts: %s", data)
	}
}
