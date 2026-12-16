package inventory_test

import (
	"context"
	"errors"
	"path/filepath"
	"sort"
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
	"github.com/rs/zerolog"
)

type lightPollAdapter struct {
	mu                  sync.Mutex
	accounts            []providers.RemoteAccount
	libraries           []providers.Library
	itemsByServerAcct   map[string][]providers.InventoryItem
	failFull            map[string]error
	failActive          map[string]error
	fullReads           atomic.Int64
	accountPlaybackRead atomic.Int64
	activePlaybackReads atomic.Int64
	singlePlaybackReads atomic.Int64
}

func (adapter *lightPollAdapter) Inspect(_ context.Context, endpoint providers.Endpoint) (providers.ServerInfo, error) {
	return providers.ServerInfo{ID: endpoint.BaseURL, Name: endpoint.BaseURL, Version: "1"}, nil
}

func (adapter *lightPollAdapter) DiscoverAccounts(context.Context, providers.Endpoint, providers.ServerInfo) ([]providers.RemoteAccount, error) {
	adapter.mu.Lock()
	defer adapter.mu.Unlock()
	return append([]providers.RemoteAccount(nil), adapter.accounts...), nil
}

func (adapter *lightPollAdapter) DiscoverLibraries(context.Context, providers.Endpoint) ([]providers.Library, error) {
	adapter.mu.Lock()
	defer adapter.mu.Unlock()
	return append([]providers.Library(nil), adapter.libraries...), nil
}

func (adapter *lightPollAdapter) key(baseURL, accountID string) string {
	return baseURL + "|" + accountID
}

func (adapter *lightPollAdapter) ReadInventory(_ context.Context, request providers.InventoryRequest) ([]providers.InventoryItem, error) {
	adapter.fullReads.Add(1)
	adapter.mu.Lock()
	defer adapter.mu.Unlock()
	if err := adapter.failFull[adapter.key(request.Endpoint.BaseURL, request.AccountRemoteID)]; err != nil {
		return nil, err
	}
	return append([]providers.InventoryItem(nil), adapter.itemsByServerAcct[adapter.key(request.Endpoint.BaseURL, request.AccountRemoteID)]...), nil
}

func (adapter *lightPollAdapter) ReadAccountPlayback(_ context.Context, request providers.InventoryRequest) ([]providers.PlaybackRecord, error) {
	adapter.accountPlaybackRead.Add(1)
	adapter.mu.Lock()
	defer adapter.mu.Unlock()
	items := adapter.itemsByServerAcct[adapter.key(request.Endpoint.BaseURL, request.AccountRemoteID)]
	records := make([]providers.PlaybackRecord, len(items))
	for index, item := range items {
		records[index] = providers.PlaybackRecord{RemoteID: item.RemoteID, Playback: item.Playback}
	}
	return records, nil
}

func (adapter *lightPollAdapter) ReadActivePlayback(_ context.Context, request providers.InventoryRequest) ([]providers.PlaybackRecord, error) {
	adapter.activePlaybackReads.Add(1)
	adapter.mu.Lock()
	defer adapter.mu.Unlock()
	if err := adapter.failActive[request.Endpoint.BaseURL]; err != nil {
		return nil, err
	}
	items := adapter.itemsByServerAcct[adapter.key(request.Endpoint.BaseURL, request.AccountRemoteID)]
	records := make([]providers.PlaybackRecord, 0)
	for _, item := range items {
		if item.Playback.Status != providers.PlaybackUnwatched {
			records = append(records, providers.PlaybackRecord{RemoteID: item.RemoteID, Playback: item.Playback})
		}
	}
	return records, nil
}

func (adapter *lightPollAdapter) ReadPlayback(_ context.Context, request providers.PlaybackReadRequest) (providers.Playback, bool, error) {
	adapter.singlePlaybackReads.Add(1)
	adapter.mu.Lock()
	defer adapter.mu.Unlock()
	for _, item := range adapter.itemsByServerAcct[adapter.key(request.Endpoint.BaseURL, request.AccountRemoteID)] {
		if item.RemoteID == request.RemoteItemID {
			return item.Playback, true, nil
		}
	}
	return providers.Playback{}, false, nil
}

func TestScanReusesPrimaryMetadataAcrossAccounts(t *testing.T) {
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
	watchedAt := time.Unix(1_700_000_000, 0).UTC()
	movieOne := providers.InventoryItem{
		RemoteID: "m-1", Type: providers.MediaMovie, Title: "Arrival", Year: 2016, DurationMS: 6_900_000,
		DirectIDs: []providers.ProviderID{{Namespace: "tmdb", Value: "329865"}},
		Playback:  providers.Playback{Status: providers.PlaybackWatched, DurationMS: 6_900_000, LastPlayedAt: watchedAt},
	}
	movieTwo := providers.InventoryItem{
		RemoteID: "m-2", Type: providers.MediaMovie, Title: "Dune", Year: 2021, DurationMS: 9_300_000,
		DirectIDs: []providers.ProviderID{{Namespace: "tmdb", Value: "438631"}},
		Playback:  providers.Playback{Status: providers.PlaybackUnwatched, DurationMS: 9_300_000},
	}
	restrictedOnly := providers.InventoryItem{
		RemoteID: "m-3", Type: providers.MediaMovie, Title: "Extra", Year: 2024, DurationMS: 5_000_000,
		DirectIDs: []providers.ProviderID{{Namespace: "tmdb", Value: "999999"}},
		Playback:  providers.Playback{Status: providers.PlaybackInProgress, PositionMS: 60_000, DurationMS: 5_000_000},
	}
	userTwoMovieOne := movieOne
	userTwoMovieOne.Playback = providers.Playback{Status: providers.PlaybackInProgress, PositionMS: 120_000}

	adapter := &lightPollAdapter{
		accounts: []providers.RemoteAccount{
			{RemoteID: "user-1", Name: "NonAdmin", IsAdministrator: false, CredentialState: providers.CredentialConnection},
			{RemoteID: "admin", Name: "Admin", IsAdministrator: true, CredentialState: providers.CredentialConnection},
			{RemoteID: "user-2", Name: "Restricted", IsAdministrator: false, CredentialState: providers.CredentialConnection},
		},
		libraries: []providers.Library{{RemoteID: "movies", Name: "Movies", CollectionType: "movies", Supported: true}},
		itemsByServerAcct: map[string][]providers.InventoryItem{
			"http://server.test|admin":  {movieOne, movieTwo},
			"http://server.test|user-1": {movieOne, movieTwo},
			"http://server.test|user-2": {userTwoMovieOne}, // Restricted visibility: only m-1.
		},
		failFull:   map[string]error{},
		failActive: map[string]error{},
	}
	registry := providers.NewTestRegistry(map[providers.Kind]providers.Adapter{providers.Jellyfin: adapter})
	connectionService := connections.NewService(store, registry, secretManager)
	peopleService := people.NewService(store)
	service := inventory.NewService(store, connectionService, peopleService, registry, zerolog.Nop())

	connection, err := connectionService.Create(ctx, connections.CreateInput{
		Kind: providers.Jellyfin, Name: "Server", BaseURL: "http://server.test", Token: "token",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, account := range connection.Accounts {
		person, err := peopleService.Create(ctx, account.Name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := peopleService.MapAccount(ctx, person.ID, account.ID); err != nil {
			t.Fatal(err)
		}
	}

	view, err := service.Scan(ctx)
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	if adapter.fullReads.Load() != 1 || adapter.accountPlaybackRead.Load() != 2 {
		t.Fatalf("reads = full:%d playback:%d, want full:1 playback:2", adapter.fullReads.Load(), adapter.accountPlaybackRead.Load())
	}
	// 2 items for admin + 2 for user-1 + 1 for restricted user-2 = 5 account items.
	if len(view.Items) != 5 {
		t.Fatalf("account items = %d, want 5", len(view.Items))
	}
	foundInProgress := false
	for _, item := range view.Items {
		if item.AccountName == "Restricted" && item.RemoteID == "m-1" && item.Playback.Status == providers.PlaybackInProgress && item.Playback.DurationMS == 6_900_000 {
			foundInProgress = true
		}
	}
	if !foundInProgress {
		t.Fatal("secondary account playback or duration fallback was not preserved")
	}

	// If a secondary account sees an item absent from primary, only that account falls back to ReadInventory.
	adapter.mu.Lock()
	adapter.itemsByServerAcct["http://server.test|user-2"] = []providers.InventoryItem{userTwoMovieOne, restrictedOnly}
	adapter.mu.Unlock()
	adapter.fullReads.Store(0)
	adapter.accountPlaybackRead.Store(0)

	view, err = service.Scan(ctx)
	if err != nil {
		t.Fatalf("Scan(extra secondary item) error = %v", err)
	}
	if adapter.fullReads.Load() != 2 || adapter.accountPlaybackRead.Load() != 2 || len(view.Items) != 6 {
		t.Fatalf("secondary fallback = full:%d playback:%d items:%d, want full:2 playback:2 items:6", adapter.fullReads.Load(), adapter.accountPlaybackRead.Load(), len(view.Items))
	}

	// If the primary admin fails, a healthy secondary is promoted so other accounts still complete.
	adapter.mu.Lock()
	adapter.failFull["http://server.test|admin"] = errors.New("admin token expired")
	adapter.itemsByServerAcct["http://server.test|user-2"] = []providers.InventoryItem{userTwoMovieOne}
	adapter.mu.Unlock()
	adapter.fullReads.Store(0)
	adapter.accountPlaybackRead.Store(0)

	view, err = service.Scan(ctx)
	if err != nil {
		t.Fatalf("Scan(primary failed) error = %v", err)
	}
	if len(view.Issues) != 1 || view.Issues[0].AccountName != "Admin" {
		t.Fatalf("issues = %#v, want 1 issue for Admin", view.Issues)
	}
	if adapter.fullReads.Load() != 2 {
		t.Fatalf("fullReads when primary fails = %d, want 2 (1 failed admin + 1 promoted secondary)", adapter.fullReads.Load())
	}
}

func TestPollPlaybackHandlesChangesUnwatchFallbackAndOfflineServer(t *testing.T) {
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
	watchedAt := time.Unix(1_700_000_000, 0).UTC()
	movieOne := providers.InventoryItem{
		RemoteID: "m-1", Type: providers.MediaMovie, Title: "Arrival", Year: 2016, DurationMS: 6_900_000,
		DirectIDs: []providers.ProviderID{{Namespace: "tmdb", Value: "329865"}},
		Playback:  providers.Playback{Status: providers.PlaybackWatched, DurationMS: 6_900_000, LastPlayedAt: watchedAt},
	}
	movieTwo := providers.InventoryItem{
		RemoteID: "m-2", Type: providers.MediaMovie, Title: "Dune", Year: 2021, DurationMS: 9_300_000,
		DirectIDs: []providers.ProviderID{{Namespace: "tmdb", Value: "438631"}},
		Playback:  providers.Playback{Status: providers.PlaybackUnwatched, DurationMS: 9_300_000},
	}
	adapter := &lightPollAdapter{
		accounts:  []providers.RemoteAccount{{RemoteID: "alex", Name: "Alex", IsAdministrator: true, CredentialState: providers.CredentialConnection}},
		libraries: []providers.Library{{RemoteID: "movies", Name: "Movies", CollectionType: "movies", Supported: true}},
		itemsByServerAcct: map[string][]providers.InventoryItem{
			"http://one.test|alex": {movieOne, movieTwo},
			"http://two.test|alex": {movieOne, movieTwo},
		},
		failFull:   map[string]error{},
		failActive: map[string]error{},
	}
	registry := providers.NewTestRegistry(map[providers.Kind]providers.Adapter{providers.Jellyfin: adapter})
	connectionService := connections.NewService(store, registry, secretManager)
	peopleService := people.NewService(store)
	service := inventory.NewService(store, connectionService, peopleService, registry, zerolog.Nop())

	person, err := peopleService.Create(ctx, "Alex")
	if err != nil {
		t.Fatal(err)
	}
	for _, baseURL := range []string{"http://one.test", "http://two.test"} {
		conn, err := connectionService.Create(ctx, connections.CreateInput{
			Kind: providers.Jellyfin, Name: baseURL, BaseURL: baseURL, Token: "token",
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := peopleService.MapAccount(ctx, person.ID, conn.Accounts[0].ID); err != nil {
			t.Fatal(err)
		}
	}

	// 1. Initial full scan establishes baseline.
	if _, err := service.Scan(ctx); err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	adapter.fullReads.Store(0)
	adapter.activePlaybackReads.Store(0)
	adapter.singlePlaybackReads.Store(0)

	// 2. Quiet poll: zero full reads, zero changes.
	poll, err := service.PollPlayback(ctx)
	if err != nil {
		t.Fatalf("PollPlayback(quiet) error = %v", err)
	}
	if poll.FullReconcile || len(poll.ChangedGroups) != 0 || len(poll.Issues) != 0 || adapter.fullReads.Load() != 0 || adapter.activePlaybackReads.Load() != 2 {
		t.Fatalf("quiet poll = %+v, full=%d active=%d", poll, adapter.fullReads.Load(), adapter.activePlaybackReads.Load())
	}

	// 3. Newly watched item detected without a full scan.
	adapter.mu.Lock()
	movieTwoWatched := movieTwo
	movieTwoWatched.Playback = providers.Playback{Status: providers.PlaybackWatched, DurationMS: 9_300_000, LastPlayedAt: watchedAt.Add(time.Hour)}
	adapter.itemsByServerAcct["http://one.test|alex"] = []providers.InventoryItem{movieOne, movieTwoWatched}
	adapter.mu.Unlock()
	adapter.fullReads.Store(0)

	poll, err = service.PollPlayback(ctx)
	if err != nil {
		t.Fatalf("PollPlayback(watched) error = %v", err)
	}
	if poll.FullReconcile || len(poll.ChangedGroups) != 1 || adapter.fullReads.Load() != 0 {
		t.Fatalf("watched poll = %+v, full=%d", poll, adapter.fullReads.Load())
	}

	// 4. Manual unwatch verified via ReadPlayback without a full scan.
	adapter.mu.Lock()
	movieOneUnwatched := movieOne
	movieOneUnwatched.Playback = providers.Playback{Status: providers.PlaybackUnwatched, DurationMS: 6_900_000}
	adapter.itemsByServerAcct["http://one.test|alex"] = []providers.InventoryItem{movieOneUnwatched, movieTwoWatched}
	adapter.mu.Unlock()
	adapter.fullReads.Store(0)
	adapter.singlePlaybackReads.Store(0)

	poll, err = service.PollPlayback(ctx)
	if err != nil {
		t.Fatalf("PollPlayback(unwatch) error = %v", err)
	}
	if poll.FullReconcile || len(poll.ChangedGroups) != 1 || adapter.fullReads.Load() != 0 || adapter.singlePlaybackReads.Load() != 1 {
		t.Fatalf("unwatch poll = %+v, full=%d single=%d", poll, adapter.fullReads.Load(), adapter.singlePlaybackReads.Load())
	}

	// 5. Brand-new watched movie triggers per-library fallback (new_media) only on server one.
	movieThree := providers.InventoryItem{
		RemoteID: "m-3", Type: providers.MediaMovie, Title: "Interstellar", Year: 2014, DurationMS: 10_000_000,
		DirectIDs: []providers.ProviderID{{Namespace: "tmdb", Value: "157336"}},
		Playback:  providers.Playback{Status: providers.PlaybackWatched, DurationMS: 10_000_000, LastPlayedAt: watchedAt.Add(2 * time.Hour)},
	}
	adapter.mu.Lock()
	adapter.itemsByServerAcct["http://one.test|alex"] = []providers.InventoryItem{movieOneUnwatched, movieTwoWatched, movieThree}
	adapter.mu.Unlock()
	adapter.fullReads.Store(0)

	poll, err = service.PollPlayback(ctx)
	if err != nil {
		t.Fatalf("PollPlayback(new_media) error = %v", err)
	}
	if !poll.FullReconcile || poll.FallbackReason != "new_media" || adapter.fullReads.Load() != 1 {
		t.Fatalf("new_media poll = %+v, full=%d (want 1)", poll, adapter.fullReads.Load())
	}

	// 6. Deleted previously watched movie triggers per-library fallback (missing_media).
	adapter.mu.Lock()
	adapter.itemsByServerAcct["http://one.test|alex"] = []providers.InventoryItem{movieOneUnwatched, movieTwoWatched}
	adapter.mu.Unlock()
	adapter.fullReads.Store(0)

	poll, err = service.PollPlayback(ctx)
	if err != nil {
		t.Fatalf("PollPlayback(missing_media) error = %v", err)
	}
	if !poll.FullReconcile || poll.FallbackReason != "missing_media" || adapter.fullReads.Load() != 1 {
		t.Fatalf("missing_media poll = %+v, full=%d (want 1)", poll, adapter.fullReads.Load())
	}

	// 7. Offline server produces an issue without breaking the healthy server.
	adapter.mu.Lock()
	adapter.failActive["http://two.test"] = errors.New("connection refused")
	adapter.mu.Unlock()
	adapter.fullReads.Store(0)

	poll, err = service.PollPlayback(ctx)
	if err != nil {
		t.Fatalf("PollPlayback(offline) error = %v", err)
	}
	if poll.FullReconcile || len(poll.Issues) != 1 || adapter.fullReads.Load() != 0 {
		t.Fatalf("offline poll = %+v, full=%d", poll, adapter.fullReads.Load())
	}
}

type incrementalPollAdapter struct {
	lightPollAdapter
	accountWide        bool
	recentWatchedReads atomic.Int64
	inProgressReads    atomic.Int64
}

func (adapter *incrementalPollAdapter) SupportsAccountWidePoll() bool {
	return adapter.accountWide
}

func (adapter *incrementalPollAdapter) ReadRecentWatched(_ context.Context, request providers.InventoryRequest, start, limit int) (providers.WatchedHeadPage, error) {
	adapter.recentWatchedReads.Add(1)
	adapter.mu.Lock()
	defer adapter.mu.Unlock()
	if err := adapter.failActive[request.Endpoint.BaseURL]; err != nil {
		return providers.WatchedHeadPage{}, err
	}
	items := adapter.itemsByServerAcct[adapter.key(request.Endpoint.BaseURL, request.AccountRemoteID)]
	watched := make([]providers.PlaybackRecord, 0)
	for _, item := range items {
		if item.Playback.Status == providers.PlaybackWatched {
			watched = append(watched, providers.PlaybackRecord{RemoteID: item.RemoteID, Playback: item.Playback})
		}
	}
	sort.Slice(watched, func(i, j int) bool {
		return watched[i].Playback.LastPlayedAt.After(watched[j].Playback.LastPlayedAt)
	})
	total := len(watched)
	if start >= total {
		return providers.WatchedHeadPage{TotalWatched: total}, nil
	}
	end := min(start+limit, total)
	return providers.WatchedHeadPage{TotalWatched: total, Records: watched[start:end]}, nil
}

func (adapter *incrementalPollAdapter) ReadInProgress(_ context.Context, request providers.InventoryRequest) ([]providers.PlaybackRecord, error) {
	adapter.inProgressReads.Add(1)
	adapter.mu.Lock()
	defer adapter.mu.Unlock()
	if err := adapter.failActive[request.Endpoint.BaseURL]; err != nil {
		return nil, err
	}
	items := adapter.itemsByServerAcct[adapter.key(request.Endpoint.BaseURL, request.AccountRemoteID)]
	records := make([]providers.PlaybackRecord, 0)
	for _, item := range items {
		if item.Playback.Status == providers.PlaybackInProgress {
			records = append(records, providers.PlaybackRecord{RemoteID: item.RemoteID, Playback: item.Playback})
		}
	}
	return records, nil
}

func TestPollPlaybackIncrementalCountVerificationAndAccountWide(t *testing.T) {
	t.Parallel()
	for _, accountWide := range []bool{false, true} {
		name := "per_library"
		if accountWide {
			name = "account_wide"
		}
		t.Run(name, func(t *testing.T) {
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
			t0 := time.Unix(1_700_000_000, 0).UTC()
			m1 := providers.InventoryItem{
				RemoteID: "m-1", Type: providers.MediaMovie, Title: "Arrival", Year: 2016, DurationMS: 6_900_000,
				DirectIDs: []providers.ProviderID{{Namespace: "tmdb", Value: "329865"}},
				Playback:  providers.Playback{Status: providers.PlaybackWatched, DurationMS: 6_900_000, LastPlayedAt: t0},
			}
			m2 := providers.InventoryItem{
				RemoteID: "m-2", Type: providers.MediaMovie, Title: "Dune", Year: 2021, DurationMS: 9_300_000,
				DirectIDs: []providers.ProviderID{{Namespace: "tmdb", Value: "438631"}},
				Playback:  providers.Playback{Status: providers.PlaybackUnwatched, DurationMS: 9_300_000},
			}
			m3 := providers.InventoryItem{
				RemoteID: "m-3", Type: providers.MediaMovie, Title: "Blade Runner", Year: 2017, DurationMS: 9_800_000,
				DirectIDs: []providers.ProviderID{{Namespace: "tmdb", Value: "335984"}},
				Playback:  providers.Playback{Status: providers.PlaybackInProgress, PositionMS: 600_000, DurationMS: 9_800_000, LastPlayedAt: t0},
			}
			adapter := &incrementalPollAdapter{
				accountWide: accountWide,
				lightPollAdapter: lightPollAdapter{
					accounts:  []providers.RemoteAccount{{RemoteID: "alex", Name: "Alex", IsAdministrator: true, CredentialState: providers.CredentialConnection}},
					libraries: []providers.Library{{RemoteID: "movies", Name: "Movies", CollectionType: "movies", Supported: true}},
					itemsByServerAcct: map[string][]providers.InventoryItem{
						"http://one.test|alex": {m1, m2, m3},
						"http://two.test|alex": {m1, m2, m3},
					},
					failFull:   map[string]error{},
					failActive: map[string]error{},
				},
			}
			registry := providers.NewTestRegistry(map[providers.Kind]providers.Adapter{providers.Jellyfin: adapter})
			connectionService := connections.NewService(store, registry, secretManager)
			peopleService := people.NewService(store)
			service := inventory.NewService(store, connectionService, peopleService, registry, zerolog.Nop())

			person, err := peopleService.Create(ctx, "Alex")
			if err != nil {
				t.Fatal(err)
			}
			for _, baseURL := range []string{"http://one.test", "http://two.test"} {
				conn, err := connectionService.Create(ctx, connections.CreateInput{Kind: providers.Jellyfin, Name: baseURL, BaseURL: baseURL, Token: "token"})
				if err != nil {
					t.Fatal(err)
				}
				if _, err := peopleService.MapAccount(ctx, person.ID, conn.Accounts[0].ID); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := service.Scan(ctx); err != nil {
				t.Fatal(err)
			}
			reset := func() {
				adapter.fullReads.Store(0)
				adapter.activePlaybackReads.Store(0)
				adapter.recentWatchedReads.Store(0)
				adapter.inProgressReads.Store(0)
				adapter.singlePlaybackReads.Store(0)
			}

			// 1. Quiet incremental poll uses only ReadRecentWatched + ReadInProgress (0 ReadActivePlayback, 0 ReadInventory).
			reset()
			poll, err := service.PollPlayback(ctx)
			if err != nil || poll.FullReconcile || len(poll.ChangedGroups) != 0 ||
				adapter.recentWatchedReads.Load() != 2 || adapter.inProgressReads.Load() != 2 ||
				adapter.activePlaybackReads.Load() != 0 || adapter.fullReads.Load() != 0 {
				t.Fatalf("quiet incremental poll = %+v, err=%v, counts=(recent:%d inProg:%d active:%d full:%d)",
					poll, err, adapter.recentWatchedReads.Load(), adapter.inProgressReads.Load(), adapter.activePlaybackReads.Load(), adapter.fullReads.Load())
			}

			// 2. Newly watched item caught incrementally with 0 ReadActivePlayback and 0 ReadInventory.
			m2Watched := m2
			m2Watched.Playback = providers.Playback{Status: providers.PlaybackWatched, DurationMS: m2.DurationMS, LastPlayedAt: t0.Add(time.Hour)}
			adapter.mu.Lock()
			adapter.itemsByServerAcct["http://one.test|alex"] = []providers.InventoryItem{m1, m2Watched, m3}
			adapter.mu.Unlock()
			reset()
			poll, err = service.PollPlayback(ctx)
			if err != nil || poll.FullReconcile || len(poll.ChangedGroups) != 1 ||
				adapter.activePlaybackReads.Load() != 0 || adapter.fullReads.Load() != 0 {
				t.Fatalf("newly watched incremental = %+v, err=%v, active=%d full=%d", poll, err, adapter.activePlaybackReads.Load(), adapter.fullReads.Load())
			}

			// 3. Simultaneous watch (m3) + unwatch (m1) leaves total watched count unchanged (2 == 2),
			//    but count invariant (2 != 2 + 1) forces fallback to ReadActivePlayback + ReadPlayback!
			m1Unwatched := m1
			m1Unwatched.Playback = providers.Playback{Status: providers.PlaybackUnwatched, DurationMS: m1.DurationMS}
			m3Watched := m3
			m3Watched.Playback = providers.Playback{Status: providers.PlaybackWatched, DurationMS: m3.DurationMS, LastPlayedAt: t0.Add(2 * time.Hour)}
			adapter.mu.Lock()
			adapter.itemsByServerAcct["http://one.test|alex"] = []providers.InventoryItem{m1Unwatched, m2Watched, m3Watched}
			adapter.mu.Unlock()
			reset()
			poll, err = service.PollPlayback(ctx)
			if err != nil || poll.FullReconcile || len(poll.ChangedGroups) != 2 ||
				adapter.activePlaybackReads.Load() != 1 || adapter.singlePlaybackReads.Load() != 1 || adapter.fullReads.Load() != 0 {
				t.Fatalf("simultaneous watch+unwatch = %+v, err=%v, active=%d single=%d full=%d",
					poll, err, adapter.activePlaybackReads.Load(), adapter.singlePlaybackReads.Load(), adapter.fullReads.Load())
			}

			// 4. Backdated watch (older than stored newest) breaks count invariant (3 != 2 + 0) and falls back to ReadActivePlayback!
			m1Backdated := m1
			m1Backdated.Playback = providers.Playback{Status: providers.PlaybackWatched, DurationMS: m1.DurationMS, LastPlayedAt: t0.Add(-24 * time.Hour)}
			adapter.mu.Lock()
			adapter.itemsByServerAcct["http://one.test|alex"] = []providers.InventoryItem{m1Backdated, m2Watched, m3Watched}
			adapter.mu.Unlock()
			reset()
			poll, err = service.PollPlayback(ctx)
			if err != nil || poll.FullReconcile || len(poll.ChangedGroups) != 1 ||
				adapter.activePlaybackReads.Load() != 1 || adapter.fullReads.Load() != 0 {
				t.Fatalf("backdated watch = %+v, err=%v, active=%d full=%d", poll, err, adapter.activePlaybackReads.Load(), adapter.fullReads.Load())
			}
		})
	}
}
