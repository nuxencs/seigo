package inventory_test

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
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

// BenchmarkRealisticScanAndPoll simulates the production 18,000-item × 2-server ×
// 3-account topology (108,000 account items, ~17% watched, 16 in-progress) using
// real PlexAdapter and MediaBrowserAdapter HTTP decoding against realistic
// pre-encoded provider responses.
func BenchmarkRealisticScanAndPoll(b *testing.B) {
	const (
		totalMovies      = 2_000
		totalEpisodes    = 16_000
		totalShows       = 400
		fullPageSize     = 1000
		playbackPageSize = 2000
		headPageSize     = 50
	)
	type serverStats struct {
		requests atomic.Int64
		bytes    atomic.Int64
	}
	var stats serverStats

	// Pre-encode realistic Plex & Jellyfin pages so the mock server never dominates CPU.
	buildPlexPages := func(count int, mediaType string, includeBloat, includeMedia, includeGUIDs bool, filterMode string, chunkSize int) [][]byte {
		var items []map[string]any
		for i := 1; i <= count; i++ {
			watched := i%6 == 0 // ~16.7% watched
			inProgress := !watched && i <= 16
			if filterMode == "watched" && !watched {
				continue
			}
			if filterMode == "in_progress" && !inProgress {
				continue
			}
			idStr := mediaType + "-" + strconv.Itoa(i)
			entry := map[string]any{
				"ratingKey": idStr,
				"duration":  2_700_000,
			}
			if watched {
				entry["viewCount"] = 1
				entry["lastViewedAt"] = int64(1_777_000_000 + i)
			} else if inProgress {
				entry["viewOffset"] = int64(900_000)
				entry["lastViewedAt"] = int64(1_777_000_000 + i)
			}
			if includeGUIDs || includeMedia {
				entry["type"] = mediaType
				entry["title"] = "Benchmark " + mediaType + " " + strconv.Itoa(i)
				entry["year"] = 2020
				if mediaType == "episode" {
					showIdx := (i % totalShows) + 1
					entry["grandparentTitle"] = "Benchmark Show " + strconv.Itoa(showIdx)
					entry["grandparentRatingKey"] = "show-" + strconv.Itoa(showIdx)
					entry["parentIndex"] = (i/totalShows)%5 + 1
					entry["index"] = (i % 20) + 1
				}
			}
			if includeGUIDs {
				entry["Guid"] = []map[string]string{
					{"id": "tmdb://" + strconv.Itoa(i)},
					{"id": "imdb://tt" + strconv.Itoa(1000000+i)},
				}
			}
			if includeMedia {
				entry["Media"] = []map[string]any{{
					"id": 100000 + i, "duration": 2_700_000, "bitrate": 8500, "width": 1920, "height": 1080,
					"videoCodec": "h264", "audioCodec": "eac3", "container": "mkv",
					"Part": []map[string]any{{"file": "/media/" + mediaType + "s/" + idStr + "/video.mkv", "size": 4_200_000_000}},
				}}
			}
			if includeBloat {
				entry["summary"] = strings.Repeat("Detailed episode synopsis and production metadata returned by Plex by default. ", 6)
				entry["tagline"] = "A realistic tagline string"
				entry["thumb"] = "/library/metadata/" + idStr + "/thumb/1777000000"
				entry["art"] = "/library/metadata/" + idStr + "/art/1777000000"
				entry["contentRating"] = "TV-MA"
				entry["Genre"] = []map[string]string{{"tag": "Drama"}, {"tag": "Sci-Fi"}, {"tag": "Thriller"}}
				entry["Director"] = []map[string]string{{"tag": "Jane Director"}}
				entry["Writer"] = []map[string]string{{"tag": "John Writer"}, {"tag": "Alex CoWriter"}}
				entry["Role"] = []map[string]string{
					{"tag": "Actor One"},
					{"tag": "Actor Two"},
					{"tag": "Actor Three"},
					{"tag": "Actor Four"},
					{"tag": "Actor Five"},
					{"tag": "Actor Six"},
				}
			}
			items = append(items, entry)
		}
		var pages [][]byte
		for start := 0; start < len(items); start += chunkSize {
			end := min(start+chunkSize, len(items))
			encoded, err := json.Marshal(map[string]any{
				"MediaContainer": map[string]any{"totalSize": len(items), "Metadata": items[start:end]},
			})
			if err != nil {
				b.Fatal(err)
			}
			pages = append(pages, encoded)
		}
		if len(pages) == 0 {
			encoded, _ := json.Marshal(map[string]any{"MediaContainer": map[string]any{"totalSize": 0, "Metadata": []any{}}})
			pages = append(pages, encoded)
		}
		return pages
	}

	buildJellyfinItems := func(count int, itemType string, includeFields bool, filterMode string) []map[string]any {
		var items []map[string]any
		if includeFields && itemType == "Episode" && filterMode == "" {
			for s := 1; s <= totalShows; s++ {
				items = append(items, map[string]any{
					"Id": "show-" + strconv.Itoa(s), "Type": "Series", "Name": "Benchmark Show " + strconv.Itoa(s),
					"ProviderIds": map[string]string{"Tvdb": strconv.Itoa(500000 + s)},
				})
			}
		}
		for i := 1; i <= count; i++ {
			watched := i%6 == 0
			inProgress := !watched && i <= 16
			if filterMode == "IsPlayed" && !watched {
				continue
			}
			if filterMode == "IsResumable" && !inProgress {
				continue
			}
			idStr := strings.ToLower(itemType) + "-" + strconv.Itoa(i)
			userData := map[string]any{"Played": watched}
			if watched {
				userData["LastPlayedDate"] = time.Unix(1_777_000_000+int64(i), 0).UTC().Format(time.RFC3339)
			} else if inProgress {
				userData["PlaybackPositionTicks"] = int64(9_000_000_000)
				userData["LastPlayedDate"] = time.Unix(1_777_000_000+int64(i), 0).UTC().Format(time.RFC3339)
			}
			entry := map[string]any{"Id": idStr, "RunTimeTicks": int64(27_000_000_000), "UserData": userData}
			if includeFields {
				entry["Type"] = itemType
				entry["Name"] = "Benchmark " + itemType + " " + strconv.Itoa(i)
				entry["ProductionYear"] = 2020
				entry["Path"] = "/media/" + strings.ToLower(itemType) + "s/" + idStr + "/video.mkv"
				entry["ProviderIds"] = map[string]string{"Tmdb": strconv.Itoa(i)}
				if itemType == "Episode" {
					showIdx := (i % totalShows) + 1
					entry["SeriesId"] = "show-" + strconv.Itoa(showIdx)
					entry["SeriesName"] = "Benchmark Show " + strconv.Itoa(showIdx)
					entry["ParentIndexNumber"] = (i/totalShows)%5 + 1
					entry["IndexNumber"] = (i % 20) + 1
				}
			}
			items = append(items, entry)
		}
		return items
	}
	paginateJellyfin := func(items []map[string]any, chunkSize int) [][]byte {
		var pages [][]byte
		for start := 0; start < len(items); start += chunkSize {
			end := min(start+chunkSize, len(items))
			encoded, err := json.Marshal(map[string]any{"TotalRecordCount": len(items), "Items": items[start:end]})
			if err != nil {
				b.Fatal(err)
			}
			pages = append(pages, encoded)
		}
		if len(pages) == 0 {
			encoded, _ := json.Marshal(map[string]any{"TotalRecordCount": 0, "Items": []any{}})
			pages = append(pages, encoded)
		}
		return pages
	}

	plexShowsSlim := buildPlexPages(totalShows, "show", false, false, true, "", fullPageSize)
	plexShowsBloat := buildPlexPages(totalShows, "show", true, false, true, "", fullPageSize)
	plexMoviesFullSlim := buildPlexPages(totalMovies, "movie", false, true, true, "", fullPageSize)
	plexMoviesFullBloat := buildPlexPages(totalMovies, "movie", true, true, true, "", fullPageSize)
	plexMoviesPlayback := buildPlexPages(totalMovies, "movie", false, false, false, "", playbackPageSize)
	plexMoviesWatched := buildPlexPages(totalMovies, "movie", false, false, false, "watched", playbackPageSize)
	plexMoviesWatchedHead := buildPlexPages(totalMovies, "movie", false, false, false, "watched", headPageSize)
	plexMoviesInProgress := buildPlexPages(totalMovies, "movie", false, false, false, "in_progress", playbackPageSize)

	plexEpisodesFullSlim := buildPlexPages(totalEpisodes, "episode", false, true, true, "", fullPageSize)
	plexEpisodesFullBloat := buildPlexPages(totalEpisodes, "episode", true, true, true, "", fullPageSize)
	plexEpisodesPlayback := buildPlexPages(totalEpisodes, "episode", false, false, false, "", playbackPageSize)
	plexEpisodesWatched := buildPlexPages(totalEpisodes, "episode", false, false, false, "watched", playbackPageSize)
	plexEpisodesWatchedHead := buildPlexPages(totalEpisodes, "episode", false, false, false, "watched", headPageSize)
	plexEpisodesInProgress := buildPlexPages(totalEpisodes, "episode", false, false, false, "in_progress", playbackPageSize)

	jfMoviesFull := paginateJellyfin(buildJellyfinItems(totalMovies, "Movie", true, ""), fullPageSize)
	jfMoviesPlayback := paginateJellyfin(buildJellyfinItems(totalMovies, "Movie", false, ""), playbackPageSize)
	jfMoviesWatchedItems := buildJellyfinItems(totalMovies, "Movie", false, "IsPlayed")
	jfMoviesInProgressItems := buildJellyfinItems(totalMovies, "Movie", false, "IsResumable")
	jfMoviesWatched := paginateJellyfin(jfMoviesWatchedItems, playbackPageSize)
	jfMoviesInProgress := paginateJellyfin(jfMoviesInProgressItems, playbackPageSize)

	jfEpisodesFull := paginateJellyfin(buildJellyfinItems(totalEpisodes, "Episode", true, ""), fullPageSize)
	jfEpisodesPlayback := paginateJellyfin(buildJellyfinItems(totalEpisodes, "Episode", false, ""), playbackPageSize)
	jfEpisodesWatchedItems := buildJellyfinItems(totalEpisodes, "Episode", false, "IsPlayed")
	jfEpisodesInProgressItems := buildJellyfinItems(totalEpisodes, "Episode", false, "IsResumable")
	jfEpisodesWatched := paginateJellyfin(jfEpisodesWatchedItems, playbackPageSize)
	jfEpisodesInProgress := paginateJellyfin(jfEpisodesInProgressItems, playbackPageSize)

	jfAllWatchedHead := paginateJellyfin(append(append([]map[string]any(nil), jfMoviesWatchedItems...), jfEpisodesWatchedItems...), headPageSize)
	jfAllInProgress := paginateJellyfin(append(append([]map[string]any(nil), jfMoviesInProgressItems...), jfEpisodesInProgressItems...), playbackPageSize)

	writePage := func(writer http.ResponseWriter, pages [][]byte, start, chunkSize int) {
		idx := start / chunkSize
		var payload []byte
		if idx < len(pages) {
			payload = pages[idx]
		} else {
			payload = []byte(`{"MediaContainer":{"totalSize":0,"Metadata":[]},"Items":[],"TotalRecordCount":0}`)
		}
		stats.requests.Add(1)
		stats.bytes.Add(int64(len(payload)))
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write(payload)
	}

	plexServer := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/":
			_, _ = writer.Write([]byte(`{"MediaContainer":{"machineIdentifier":"plex-1","friendlyName":"Plex","version":"1.41"}}`))
		case "/library/sections":
			_, _ = writer.Write([]byte(`{"MediaContainer":{"Directory":[{"key":"movies","title":"Movies","type":"movie"},{"key":"shows","title":"TV Shows","type":"show"}]}}`))
		default:
			start, _ := strconv.Atoi(request.Header.Get("X-Plex-Container-Start"))
			q := request.URL.Query()
			hasExclude := q.Get("excludeElements") != ""
			switch request.URL.Path {
			case "/library/sections/movies/all":
				switch {
				case q.Get("unwatched") == "0" && q.Get("sort") != "":
					writePage(writer, plexMoviesWatchedHead, start, headPageSize)
				case q.Get("unwatched") == "0":
					writePage(writer, plexMoviesWatched, start, playbackPageSize)
				case q.Get("inProgress") == "1":
					writePage(writer, plexMoviesInProgress, start, playbackPageSize)
				case q.Get("includeGuids") == "":
					writePage(writer, plexMoviesPlayback, start, playbackPageSize)
				case hasExclude:
					writePage(writer, plexMoviesFullSlim, start, fullPageSize)
				default:
					writePage(writer, plexMoviesFullBloat, start, fullPageSize)
				}
			case "/library/sections/shows/all":
				switch q.Get("type") {
				case "2":
					if hasExclude {
						writePage(writer, plexShowsSlim, start, fullPageSize)
					} else {
						writePage(writer, plexShowsBloat, start, fullPageSize)
					}
				case "4":
					switch {
					case q.Get("episode.unwatched") == "0" && q.Get("sort") != "":
						writePage(writer, plexEpisodesWatchedHead, start, headPageSize)
					case q.Get("episode.unwatched") == "0":
						writePage(writer, plexEpisodesWatched, start, playbackPageSize)
					case q.Get("episode.inProgress") == "1":
						writePage(writer, plexEpisodesInProgress, start, playbackPageSize)
					case q.Get("includeGuids") == "":
						writePage(writer, plexEpisodesPlayback, start, playbackPageSize)
					case hasExclude:
						writePage(writer, plexEpisodesFullSlim, start, fullPageSize)
					default:
						writePage(writer, plexEpisodesFullBloat, start, fullPageSize)
					}
				}
			}
		}
	}))
	b.Cleanup(plexServer.Close)

	plexCloud := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/api/v2/user":
			_, _ = writer.Write([]byte(`{"id":1,"uuid":"u-1","friendlyName":"Alex"}`))
		case "/api/v2/home/users":
			_, _ = writer.Write([]byte(`{"users":[{"id":1,"uuid":"u-1","friendlyName":"Alex","admin":true}]}`))
		case "/api/users":
			_, _ = writer.Write([]byte(`<MediaContainer><User id="2" uuid="u-2" title="Sam"/><User id="3" uuid="u-3" title="Taylor"/></MediaContainer>`))
		case "/api/servers/plex-1/shared_servers":
			_, _ = writer.Write([]byte(`<MediaContainer><SharedServer userID="2" accessToken="tok-2"/><SharedServer userID="3" accessToken="tok-3"/></MediaContainer>`))
		}
	}))
	b.Cleanup(plexCloud.Close)

	jfServer := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/System/Info":
			_, _ = writer.Write([]byte(`{"Id":"jf-1","ServerName":"Jellyfin","Version":"10.10"}`))
		case "/Users":
			_, _ = writer.Write([]byte(`[{"Id":"u-1","Name":"Alex","Policy":{"IsAdministrator":true}},{"Id":"u-2","Name":"Sam","Policy":{}},{"Id":"u-3","Name":"Taylor","Policy":{}}]`))
		case "/Library/VirtualFolders":
			_, _ = writer.Write([]byte(`[{"ItemId":"movies","Name":"Movies","CollectionType":"movies"},{"ItemId":"shows","Name":"TV Shows","CollectionType":"tvshows"}]`))
		default:
			q := request.URL.Query()
			start, _ := strconv.Atoi(q.Get("StartIndex"))
			parentID := q.Get("ParentId")
			isMovies := parentID == "movies"
			switch q.Get("Filters") {
			case "IsPlayed":
				if parentID == "" {
					writePage(writer, jfAllWatchedHead, start, headPageSize)
				} else if isMovies {
					writePage(writer, jfMoviesWatched, start, playbackPageSize)
				} else {
					writePage(writer, jfEpisodesWatched, start, playbackPageSize)
				}
			case "IsResumable":
				if parentID == "" {
					writePage(writer, jfAllInProgress, start, playbackPageSize)
				} else if isMovies {
					writePage(writer, jfMoviesInProgress, start, playbackPageSize)
				} else {
					writePage(writer, jfEpisodesInProgress, start, playbackPageSize)
				}
			default:
				if q.Get("Fields") == "" {
					if isMovies {
						writePage(writer, jfMoviesPlayback, start, playbackPageSize)
					} else {
						writePage(writer, jfEpisodesPlayback, start, playbackPageSize)
					}
				} else if isMovies {
					writePage(writer, jfMoviesFull, start, fullPageSize)
				} else {
					writePage(writer, jfEpisodesFull, start, fullPageSize)
				}
			}
		}
	}))
	b.Cleanup(jfServer.Close)

	setupService := func(b *testing.B, legacy bool) (*inventory.Service, func()) {
		b.Helper()
		ctx := b.Context()
		store, err := storage.Open(ctx, "sqlite://"+filepath.Join(b.TempDir(), "seigo.db"))
		if err != nil {
			b.Fatal(err)
		}
		secretManager, err := secrets.LoadOrCreate(filepath.Join(b.TempDir(), "secret.key"))
		if err != nil {
			b.Fatal(err)
		}
		client := providers.NewHTTPClient()
		plexAdapter := providers.NewPlexAdapter(client, plexCloud.URL)
		jfAdapter := providers.NewMediaBrowserAdapter(providers.Jellyfin, client)
		var registry *providers.Registry
		if legacy {
			registry = providers.NewTestRegistry(map[providers.Kind]providers.Adapter{
				providers.Plex:     legacyPlexWrapper{inner: plexAdapter, client: client},
				providers.Jellyfin: legacyMediaBrowserWrapper{inner: jfAdapter},
			})
		} else {
			registry = providers.NewTestRegistry(map[providers.Kind]providers.Adapter{
				providers.Plex:     plexAdapter,
				providers.Jellyfin: jfAdapter,
			})
		}
		connectionService := connections.NewService(store, registry, secretManager)
		peopleService := people.NewService(store)
		service := inventory.NewService(store, connectionService, peopleService, registry, zerolog.Nop())

		plexConn, err := connectionService.Create(ctx, connections.CreateInput{Kind: providers.Plex, Name: "Plex", BaseURL: plexServer.URL, Token: "tok-1"})
		if err != nil {
			b.Fatal(err)
		}
		jfConn, err := connectionService.Create(ctx, connections.CreateInput{Kind: providers.Jellyfin, Name: "Jellyfin", BaseURL: jfServer.URL, Token: "tok-jf"})
		if err != nil {
			b.Fatal(err)
		}
		for _, name := range []string{"Alex", "Sam", "Taylor"} {
			person, err := peopleService.Create(ctx, name)
			if err != nil {
				b.Fatal(err)
			}
			for _, acct := range plexConn.Accounts {
				if acct.Name == name {
					if _, err := peopleService.MapAccount(ctx, person.ID, acct.ID); err != nil {
						b.Fatal(err)
					}
				}
			}
			for _, acct := range jfConn.Accounts {
				if acct.Name == name {
					if _, err := peopleService.MapAccount(ctx, person.ID, acct.ID); err != nil {
						b.Fatal(err)
					}
				}
			}
		}
		// Seed initial snapshot so steady-state scans/polls measure realistic warm DB state.
		if _, err := service.ScanPlayback(ctx); err != nil {
			b.Fatal(err)
		}
		return service, func() { _ = store.Close() }
	}

	b.Run("before_legacy_full_scan_poll", func(b *testing.B) {
		service, cleanup := setupService(b, true)
		defer cleanup()
		stats.requests.Store(0)
		stats.bytes.Store(0)
		var totalReqs, totalBytes int64
		for b.Loop() {
			stats.requests.Store(0)
			stats.bytes.Store(0)
			if _, err := service.ScanPlayback(b.Context()); err != nil {
				b.Fatal(err)
			}
			totalReqs += stats.requests.Load()
			totalBytes += stats.bytes.Load()
		}
		b.ReportMetric(float64(totalReqs)/float64(b.N), "http-reqs/op")
		b.ReportMetric(float64(totalBytes)/float64(b.N)/(1024*1024), "response-MB/op")
	})

	b.Run("after_optimized_full_scan", func(b *testing.B) {
		service, cleanup := setupService(b, false)
		defer cleanup()
		var totalReqs, totalBytes int64
		for b.Loop() {
			stats.requests.Store(0)
			stats.bytes.Store(0)
			if _, err := service.ScanPlayback(b.Context()); err != nil {
				b.Fatal(err)
			}
			totalReqs += stats.requests.Load()
			totalBytes += stats.bytes.Load()
		}
		b.ReportMetric(float64(totalReqs)/float64(b.N), "http-reqs/op")
		b.ReportMetric(float64(totalBytes)/float64(b.N)/(1024*1024), "response-MB/op")
	})

	b.Run("after_lightweight_poll_quiet", func(b *testing.B) {
		service, cleanup := setupService(b, false)
		defer cleanup()
		var totalReqs, totalBytes int64
		for b.Loop() {
			stats.requests.Store(0)
			stats.bytes.Store(0)
			res, err := service.PollPlayback(b.Context())
			if err != nil {
				b.Fatal(err)
			}
			if res.FullReconcile || len(res.Issues) > 0 {
				b.Fatalf("unexpected fallback/issues: %+v", res)
			}
			totalReqs += stats.requests.Load()
			totalBytes += stats.bytes.Load()
		}
		b.ReportMetric(float64(totalReqs)/float64(b.N), "http-reqs/op")
		b.ReportMetric(float64(totalBytes)/float64(b.N)/(1024*1024), "response-MB/op")
	})
}

// legacyPlexWrapper mimics the pre-optimization PlexAdapter: no excludeElements/
// excludeFields and does not implement PlaybackInventoryReader.
type legacyPlexWrapper struct {
	inner  *providers.PlexAdapter
	client *http.Client
}

func (wrapper legacyPlexWrapper) Inspect(ctx context.Context, endpoint providers.Endpoint) (providers.ServerInfo, error) {
	return wrapper.inner.Inspect(ctx, endpoint)
}

func (wrapper legacyPlexWrapper) DiscoverAccounts(ctx context.Context, endpoint providers.Endpoint, server providers.ServerInfo) ([]providers.RemoteAccount, error) {
	return wrapper.inner.DiscoverAccounts(ctx, endpoint, server)
}

func (wrapper legacyPlexWrapper) DiscoverLibraries(ctx context.Context, endpoint providers.Endpoint) ([]providers.Library, error) {
	return wrapper.inner.DiscoverLibraries(ctx, endpoint)
}

func (wrapper legacyPlexWrapper) ReadInventory(ctx context.Context, request providers.InventoryRequest) ([]providers.InventoryItem, error) {
	legacyClient := &http.Client{
		Transport: stripPlexExcludesTransport{base: wrapper.client.Transport},
	}
	return providers.NewPlexAdapter(legacyClient, "https://plex.invalid").ReadInventory(ctx, request)
}

type stripPlexExcludesTransport struct {
	base http.RoundTripper
}

func (transport stripPlexExcludesTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	cloned := request.Clone(request.Context())
	query := cloned.URL.Query()
	query.Del("excludeElements")
	query.Del("excludeFields")
	cloned.URL.RawQuery = query.Encode()
	return transport.base.RoundTrip(cloned)
}

// legacyMediaBrowserWrapper hides PlaybackInventoryReader to mimic pre-optimization full-scan polling.
type legacyMediaBrowserWrapper struct {
	inner *providers.MediaBrowserAdapter
}

func (wrapper legacyMediaBrowserWrapper) Inspect(ctx context.Context, endpoint providers.Endpoint) (providers.ServerInfo, error) {
	return wrapper.inner.Inspect(ctx, endpoint)
}

func (wrapper legacyMediaBrowserWrapper) DiscoverAccounts(ctx context.Context, endpoint providers.Endpoint, server providers.ServerInfo) ([]providers.RemoteAccount, error) {
	return wrapper.inner.DiscoverAccounts(ctx, endpoint, server)
}

func (wrapper legacyMediaBrowserWrapper) DiscoverLibraries(ctx context.Context, endpoint providers.Endpoint) ([]providers.Library, error) {
	return wrapper.inner.DiscoverLibraries(ctx, endpoint)
}

func (wrapper legacyMediaBrowserWrapper) ReadInventory(ctx context.Context, request providers.InventoryRequest) ([]providers.InventoryItem, error) {
	return wrapper.inner.ReadInventory(ctx, request)
}
