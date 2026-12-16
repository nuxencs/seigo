package httpapi

import (
	"context"
	"encoding/json/v2"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/nuxencs/seigo/internal/automation"
	"github.com/nuxencs/seigo/internal/connections"
	"github.com/nuxencs/seigo/internal/inventory"
	"github.com/nuxencs/seigo/internal/people"
	"github.com/nuxencs/seigo/internal/providers"
	"github.com/nuxencs/seigo/internal/secrets"
	"github.com/nuxencs/seigo/internal/storage"
	syncdomain "github.com/nuxencs/seigo/internal/sync"
	"github.com/rs/zerolog"
)

// These benchmarks copy a consistent SQLite snapshot and never contact providers.
func benchmarkDatabase(b *testing.B) *storage.Store {
	b.Helper()
	path := os.Getenv("SEIGO_BENCHMARK_DATABASE")
	if path == "" {
		b.Skip("set SEIGO_BENCHMARK_DATABASE to an isolated SQLite database snapshot")
	}
	source, err := os.Open(path)
	if err != nil {
		b.Fatal(err)
	}
	defer source.Close()
	copyPath := filepath.Join(b.TempDir(), "seigo.db")
	destination, err := os.Create(copyPath)
	if err != nil {
		b.Fatal(err)
	}
	_, copyErr := io.Copy(destination, source)
	closeErr := destination.Close()
	if copyErr != nil || closeErr != nil {
		b.Fatalf("copy database: %v, close: %v", copyErr, closeErr)
	}
	store, err := storage.Open(b.Context(), "sqlite://"+copyPath)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = store.Close() })
	return store
}

func BenchmarkDatabaseRequests(b *testing.B) {
	store := benchmarkDatabase(b)
	personService := people.NewService(store)
	connectionService := connections.NewService(store, nil, nil)
	inventoryService := inventory.NewService(store, connectionService, personService, nil, zerolog.Nop())
	syncService := syncdomain.NewService(store, inventoryService, connectionService, personService, nil, zerolog.Nop())
	server := &Server{
		store: store, people: personService, connections: connectionService, inventory: inventoryService, sync: syncService,
		automation: automation.NewService(store, syncService, connectionService, nil, zerolog.Nop()), logger: zerolog.Nop(), startedAt: time.Now(),
	}
	router := chi.NewRouter()
	router.Get("/overview", server.overview)
	router.Get("/inventory", server.inventoryView)
	router.Get("/summary", server.inventorySummary)
	router.Get("/activity", server.activity)
	router.Get("/sync", server.syncView)
	router.Get("/plans/{id}/mutations", server.getSyncPlanMutations)
	router.Post("/people/{id}/preview", server.previewInitialSync)
	cases := []struct{ name, path, body string }{
		{name: "overview", path: "/overview"},
		{name: "match_summary", path: "/summary"},
		{name: "matched_page", path: "/inventory?view=matched&include_summary=false"},
		{name: "review_page", path: "/inventory?view=review&include_summary=false"},
		{name: "activity", path: "/activity"},
		{name: "sync", path: "/sync"},
	}
	view, err := store.SyncView(b.Context())
	if err != nil {
		b.Fatal(err)
	}
	var largest syncdomain.Plan
	for _, plan := range view.Plans {
		if plan.MutationCount > largest.MutationCount {
			largest = plan
		}
	}
	if largest.MutationCount > 0 {
		cases = append(cases, struct{ name, path, body string }{name: "preview_page", path: "/plans/" + largest.ID + "/mutations"})
		cases = append(cases, struct{ name, path, body string }{name: "preview_last_page", path: "/plans/" + largest.ID + "/mutations?offset=" + strconv.Itoa(max(0, largest.MutationCount-50))})
		cases = append(cases, struct{ name, path, body string }{name: "create_preview", path: "/people/" + largest.PersonID + "/preview", body: `{"baseline_account_id":"` + largest.BaselineAccountID + `"}`})
		cases = append(cases, struct{ name, path, body string }{name: "create_preview_changes", path: "/people/" + largest.PersonID + "/preview", body: `{"baseline_account_id":"` + largest.BaselineAccountID + `"}`})
	}
	for _, benchmark := range cases {
		b.Run(benchmark.name, func(b *testing.B) {
			if benchmark.name == "create_preview_changes" {
				seedPreviewChanges(b, store, largest.PersonID, largest.BaselineAccountID)
			}
			method, status := http.MethodGet, http.StatusOK
			if benchmark.body != "" {
				method, status = http.MethodPost, http.StatusCreated
			}
			var responseBody []byte
			for b.Loop() {
				request := httptest.NewRequest(method, benchmark.path, strings.NewReader(benchmark.body)).WithContext(b.Context())
				request.Header.Set("Content-Type", "application/json")
				writer := httptest.NewRecorder()
				router.ServeHTTP(writer, request)
				if writer.Code != status {
					b.Fatalf("request returned %d, want %d", writer.Code, status)
				}
				responseBody = writer.Body.Bytes()
			}
			b.ReportMetric(float64(len(responseBody)), "response-B")
			if benchmark.body != "" {
				var plan syncdomain.Plan
				if err := json.Unmarshal(responseBody, &plan); err != nil {
					b.Fatal(err)
				}
				if benchmark.name == "create_preview_changes" && plan.MutationCount == 0 {
					b.Fatal("seeded preview must propose changes")
				}
				b.ReportMetric(float64(plan.MutationCount), "mutations")
			}
		})
	}
}

// Set opposite states only in the benchmark's private database copy.
func seedPreviewChanges(b *testing.B, store *storage.Store, personID, baselineAccountID string) {
	b.Helper()
	items, err := store.ListAccountItems(b.Context())
	if err != nil {
		b.Fatal(err)
	}
	type scope struct{ account, library string }
	snapshots := make(map[scope]*inventory.AccountSnapshot)
	for _, item := range items {
		if item.PersonID != personID {
			continue
		}
		item.Playback = providers.Playback{Status: providers.PlaybackUnwatched, DurationMS: item.DurationMS}
		if item.RemoteAccountID == baselineAccountID {
			item.Playback.Status = providers.PlaybackWatched
		}
		key := scope{item.RemoteAccountID, item.LibraryID}
		if snapshots[key] == nil {
			snapshots[key] = &inventory.AccountSnapshot{AccountID: item.RemoteAccountID, LibraryID: item.LibraryID}
		}
		snapshots[key].Items = append(snapshots[key].Items, item)
	}
	for _, snapshot := range snapshots {
		if snapshot.AccountID != baselineAccountID {
			if err := store.UpdateRemoteAccountSyncDirection(b.Context(), snapshot.AccountID, new(connections.SendAndReceive)); err != nil {
				b.Fatal(err)
			}
		}
		if err := store.ReplaceInventorySnapshots(b.Context(), []inventory.AccountSnapshot{*snapshot}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkDatabaseMatching(b *testing.B) {
	store := benchmarkDatabase(b)
	items, err := store.ListServerItems(b.Context())
	if err != nil {
		b.Fatal(err)
	}
	manual, err := store.ListManualMatches(b.Context())
	if err != nil {
		b.Fatal(err)
	}
	b.Run("load", func(b *testing.B) {
		for b.Loop() {
			if _, err := store.ListServerItems(b.Context()); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("match", func(b *testing.B) {
		for b.Loop() {
			result := inventory.Match(items, manual, true)
			if len(result.Decisions) != len(items) {
				b.Fatal("matching lost server items")
			}
		}
	})
	b.Run("save", func(b *testing.B) {
		result := inventory.Match(items, manual, true)
		for b.Loop() {
			if err := store.ReplaceMatchResults(b.Context(), result); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("latest_observations", func(b *testing.B) {
		for b.Loop() {
			if _, err := store.LatestObservedBySource(b.Context()); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkDatabaseSyncQueries(b *testing.B) {
	store := benchmarkDatabase(b)
	observations, err := store.LatestObservedBySource(b.Context())
	if err != nil {
		b.Fatal(err)
	}
	var sample syncdomain.Observation
	for _, observation := range observations {
		if sample.AccountItemID == "" || observation.ObservedAt.After(sample.ObservedAt) ||
			(observation.ObservedAt.Equal(sample.ObservedAt) && observation.AccountItemID < sample.AccountItemID) {
			sample = observation
		}
	}
	if sample.AccountItemID == "" {
		b.Skip("snapshot has no playback observations")
	}
	for _, benchmark := range []struct {
		name  string
		since time.Time
	}{
		{name: "outbound_echo_active", since: sample.ObservedAt.Add(-10 * time.Minute)},
		{name: "outbound_echo_idle", since: sample.ObservedAt.Add(time.Second)},
	} {
		b.Run(benchmark.name, func(b *testing.B) {
			for b.Loop() {
				if _, err := store.RecentOutboundMatch(b.Context(), sample.AccountItemID, sample.Playback, benchmark.since); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
	b.Run("explicit_history", func(b *testing.B) {
		for b.Loop() {
			if _, err := store.LatestExplicitObservations(b.Context(), sample.PersonID, sample.CanonicalID, 12); err != nil {
				b.Fatal(err)
			}
		}
	})
}

type benchmarkPlaybackAdapter struct {
	playback providers.Playback
}

func (benchmarkPlaybackAdapter) Inspect(context.Context, providers.Endpoint) (providers.ServerInfo, error) {
	return providers.ServerInfo{}, nil
}

func (benchmarkPlaybackAdapter) DiscoverAccounts(context.Context, providers.Endpoint, providers.ServerInfo) ([]providers.RemoteAccount, error) {
	return nil, nil
}

func (benchmarkPlaybackAdapter) DiscoverLibraries(context.Context, providers.Endpoint) ([]providers.Library, error) {
	return nil, nil
}

func (adapter benchmarkPlaybackAdapter) ReadPlayback(context.Context, providers.PlaybackReadRequest) (providers.Playback, bool, error) {
	return adapter.playback, true, nil
}

func (benchmarkPlaybackAdapter) ActiveSessions(context.Context, providers.ActiveSessionRequest) ([]providers.ActiveSession, error) {
	return nil, nil
}

func (benchmarkPlaybackAdapter) WritePlaybackState(context.Context, providers.StateWriteRequest) error {
	return nil
}

func BenchmarkDatabaseWorkflows(b *testing.B) {
	b.Run("approve_candidate", func(b *testing.B) {
		for b.Loop() {
			b.StopTimer()
			store := benchmarkDatabase(b)
			page, err := store.InventoryPage(b.Context(), inventory.PageRequest{View: inventory.PageViewReview, Limit: 1, SkipSummary: true})
			if err != nil {
				b.Fatal(err)
			}
			if len(page.Candidates) == 0 {
				b.Skip("snapshot has no review candidates")
			}
			inventoryService := inventory.NewService(store, nil, nil, nil, zerolog.Nop())
			// Clear startup matchDirty without timing it so this measures steady-state approval.
			if err := inventoryService.RebuildMatches(b.Context()); err != nil {
				b.Fatal(err)
			}
			server := &Server{inventory: inventoryService, logger: zerolog.Nop()}
			router := chi.NewRouter()
			router.Post("/match-candidates/{id}/approve", server.approveMatchCandidate)
			request := httptest.NewRequest(http.MethodPost, "/match-candidates/"+page.Candidates[0].ID+"/approve", nil).WithContext(b.Context())
			writer := httptest.NewRecorder()
			b.StartTimer()
			router.ServeHTTP(writer, request)
			if writer.Code != http.StatusNoContent {
				b.Fatalf("approve returned %d: %s", writer.Code, writer.Body.String())
			}
		}
	})

	b.Run("targeted_webhook", func(b *testing.B) {
		store := benchmarkDatabase(b)
		ctx := b.Context()
		peopleList, err := store.ListPeople(ctx)
		if err != nil || len(peopleList) == 0 {
			b.Skip("snapshot has no people")
		}
		person := peopleList[0]
		if err := store.MarkPersonInitialized(ctx, person.ID, time.Now().UTC()); err != nil {
			b.Fatal(err)
		}
		items, err := store.PlaybackInventory(ctx, person.ID)
		if err != nil || len(items.Items) == 0 {
			b.Skip("snapshot has no playback items")
		}
		var target inventory.PlaybackItem
		for _, item := range items.Items {
			if item.CanonicalID != "" && (item.MatchStatus == inventory.MatchAutomatic || item.MatchStatus == inventory.MatchManual) {
				target = item
				break
			}
		}
		if target.ID == "" {
			b.Skip("snapshot has no matched playback items")
		}
		// Replace encrypted credentials in the private copy with a temporary key so no live key/network is touched.
		secretManager, err := secrets.LoadOrCreate(filepath.Join(b.TempDir(), "secret.key"))
		if err != nil {
			b.Fatal(err)
		}
		conns, err := store.ListConnections(ctx)
		if err != nil {
			b.Fatal(err)
		}
		for _, conn := range conns {
			sealed, err := secretManager.Seal("benchmark-token", "connection:"+conn.ID)
			if err != nil {
				b.Fatal(err)
			}
			conn.EncryptedToken = sealed
			for idx := range conn.Accounts {
				conn.Accounts[idx].CredentialState = providers.CredentialConnection
				conn.Accounts[idx].EncryptedToken = nil
			}
			if err := store.SaveConnectionSnapshot(ctx, conn); err != nil {
				b.Fatal(err)
			}
		}
		account, err := store.RemoteAccount(ctx, target.RemoteAccountID)
		if err != nil {
			b.Fatal(err)
		}
		adapter := benchmarkPlaybackAdapter{playback: target.Playback}
		registry := providers.NewTestRegistry(map[providers.Kind]providers.Adapter{
			providers.Plex:     adapter,
			providers.Jellyfin: adapter,
			providers.Emby:     adapter,
		})
		connectionService := connections.NewService(store, registry, secretManager)
		peopleService := people.NewService(store)
		inventoryService := inventory.NewService(store, connectionService, peopleService, registry, zerolog.Nop())
		syncService := syncdomain.NewService(store, inventoryService, connectionService, peopleService, registry, zerolog.Nop())
		hint := syncdomain.PlaybackRefreshHint{
			ConnectionID:    target.ConnectionID,
			AccountRemoteID: account.RemoteID,
			RemoteItemID:    target.RemoteID,
		}
		// Warm up once so steady-state observations are recorded before timing.
		if report, err := syncService.ReconcileWebhook(ctx, hint); err != nil || report.ScanMode != "targeted" {
			b.Fatalf("warmup ReconcileWebhook() = %+v, %v", report, err)
		}
		b.ResetTimer()
		for b.Loop() {
			report, err := syncService.ReconcileWebhook(ctx, hint)
			if err != nil || report.ScanMode != "targeted" {
				b.Fatalf("ReconcileWebhook() = %+v, %v", report, err)
			}
		}
	})

	b.Run("persist_unchanged_snapshot", func(b *testing.B) {
		store := benchmarkDatabase(b)
		ctx := b.Context()
		items, err := store.ListAccountItems(ctx)
		if err != nil || len(items) == 0 {
			b.Skip("snapshot has no account items")
		}
		type scope struct{ account, library string }
		byScope := make(map[scope][]inventory.AccountItem)
		var targetLibrary string
		for _, item := range items {
			if targetLibrary == "" {
				targetLibrary = item.LibraryID
			}
			if item.LibraryID == targetLibrary {
				key := scope{item.RemoteAccountID, item.LibraryID}
				byScope[key] = append(byScope[key], item)
			}
		}
		snapshots := make([]inventory.AccountSnapshot, 0, len(byScope))
		for key, scopedItems := range byScope {
			snapshots = append(snapshots, inventory.AccountSnapshot{AccountID: key.account, LibraryID: key.library, Items: scopedItems})
		}
		for b.Loop() {
			now := time.Now().UTC()
			for idx := range snapshots {
				for itemIdx := range snapshots[idx].Items {
					snapshots[idx].Items[itemIdx].ScannedAt = now
				}
			}
			if err := store.ReplaceInventorySnapshots(ctx, snapshots); err != nil {
				b.Fatal(err)
			}
		}
	})
}
