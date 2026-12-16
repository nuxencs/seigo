package providers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPlexAdapterInventoryExcludesHeavyPayloadAndReadsLightweightPlayback(t *testing.T) {
	t.Parallel()

	var requests []*http.Request
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requests = append(requests, request.Clone(context.Background()))
		writer.Header().Set("Content-Type", "application/json")
		query := request.URL.Query()
		switch request.URL.Path {
		case "/library/sections/shows/all":
			switch query.Get("type") {
			case "2":
				if !strings.Contains(query.Get("excludeElements"), "Media") || query.Get("excludeFields") == "" {
					t.Errorf("show query did not exclude heavy payload: %s", request.URL.RawQuery)
				}
				writeTestJSON(t, writer, map[string]any{"MediaContainer": map[string]any{"Metadata": []any{
					map[string]any{"ratingKey": "show-1", "type": "show", "title": "Severance", "Guid": []any{map[string]string{"id": "tvdb://371980"}}},
				}}})
			case "4":
				switch {
				case query.Get("episode.unwatched") == "0":
					if query.Get("includeGuids") != "" || !strings.Contains(query.Get("excludeElements"), "Media") {
						t.Errorf("active watched query included metadata: %s", request.URL.RawQuery)
					}
					writeTestJSON(t, writer, map[string]any{"MediaContainer": map[string]any{"Metadata": []any{
						map[string]any{"ratingKey": "ep-1", "duration": 300000, "viewCount": 1, "lastViewedAt": 1_777_000_000},
					}}})
				case query.Get("episode.inProgress") == "1":
					if query.Get("includeGuids") != "" || !strings.Contains(query.Get("excludeElements"), "Media") {
						t.Errorf("active in-progress query included metadata: %s", request.URL.RawQuery)
					}
					writeTestJSON(t, writer, map[string]any{"MediaContainer": map[string]any{"Metadata": []any{
						map[string]any{"ratingKey": "ep-1", "duration": 300000, "viewCount": 1, "viewOffset": 60000, "lastViewedAt": 1_777_000_000},
						map[string]any{"ratingKey": "ep-2", "duration": 300000, "viewOffset": 120000, "lastViewedAt": 1_777_000_100},
					}}})
				case query.Get("includeGuids") == "":
					if !strings.Contains(query.Get("excludeElements"), "Media") {
						t.Errorf("account playback query did not exclude Media: %s", request.URL.RawQuery)
					}
					writeTestJSON(t, writer, map[string]any{"MediaContainer": map[string]any{"Metadata": []any{
						map[string]any{"ratingKey": "ep-1", "duration": 300000, "viewCount": 1, "lastViewedAt": 1_777_000_000},
						map[string]any{"ratingKey": "ep-2", "duration": 300000, "viewOffset": 120000},
						map[string]any{"ratingKey": "ep-3", "duration": 300000},
					}}})
				default:
					if strings.Contains(query.Get("excludeElements"), "Media") || !strings.Contains(query.Get("excludeElements"), "Role") || query.Get("excludeFields") == "" {
						t.Errorf("full episode query exclusions unexpected: %s", request.URL.RawQuery)
					}
					writeTestJSON(t, writer, map[string]any{"MediaContainer": map[string]any{"Metadata": []any{
						map[string]any{"ratingKey": "ep-1", "type": "episode", "title": "Pilot", "grandparentTitle": "Severance", "grandparentRatingKey": "show-1", "parentIndex": 1, "index": 1, "duration": 300000, "Media": []any{map[string]any{"Part": []any{map[string]string{"file": "/tv/ep1.mkv"}}}}},
					}}})
				}
			default:
				http.NotFound(writer, request)
			}
		case "/library/sections/movies/all":
			switch {
			case query.Get("unwatched") == "0":
				writeTestJSON(t, writer, map[string]any{"MediaContainer": map[string]any{"Metadata": []any{
					map[string]any{"ratingKey": "m-1", "duration": 6000000, "viewCount": 1, "lastViewedAt": 1_777_000_000},
				}}})
			case query.Get("inProgress") == "1":
				writeTestJSON(t, writer, map[string]any{"MediaContainer": map[string]any{"Metadata": []any{
					map[string]any{"ratingKey": "m-2", "duration": 6000000, "viewOffset": 90000},
				}}})
			default:
				http.NotFound(writer, request)
			}
		case "/library/metadata/missing":
			http.NotFound(writer, request)
		case "/library/metadata/ep-1":
			if !strings.Contains(query.Get("excludeElements"), "Media") || query.Get("excludeFields") == "" {
				t.Errorf("single playback query did not exclude heavy fields: %s", request.URL.RawQuery)
			}
			writeTestJSON(t, writer, map[string]any{"MediaContainer": map[string]any{"Metadata": []any{
				map[string]any{"ratingKey": "ep-1", "duration": 300000},
			}}})
		default:
			http.NotFound(writer, request)
		}
	}))
	t.Cleanup(server.Close)

	adapter := NewPlexAdapter(server.Client(), "https://plex.invalid")
	endpoint := Endpoint{BaseURL: server.URL, Token: "token"}

	full, err := adapter.ReadInventory(t.Context(), InventoryRequest{Endpoint: endpoint, LibraryRemoteID: "shows", CollectionType: "show"})
	if err != nil || len(full) != 1 || full[0].Path != "/tv/ep1.mkv" || len(full[0].SeriesIDs) != 1 {
		t.Fatalf("ReadInventory() = %#v, %v", full, err)
	}

	accountPlayback, err := adapter.ReadAccountPlayback(t.Context(), InventoryRequest{Endpoint: endpoint, LibraryRemoteID: "shows", CollectionType: "show"})
	if err != nil || len(accountPlayback) != 3 || accountPlayback[0].Playback.Status != PlaybackWatched || accountPlayback[1].Playback.Status != PlaybackInProgress || accountPlayback[2].Playback.Status != PlaybackUnwatched {
		t.Fatalf("ReadAccountPlayback() = %#v, %v", accountPlayback, err)
	}

	activeEpisodes, err := adapter.ReadActivePlayback(t.Context(), InventoryRequest{Endpoint: endpoint, LibraryRemoteID: "shows", CollectionType: "show"})
	if err != nil || len(activeEpisodes) != 2 || activeEpisodes[0].RemoteID != "ep-1" || activeEpisodes[0].Playback.Status != PlaybackWatched || activeEpisodes[1].RemoteID != "ep-2" || activeEpisodes[1].Playback.Status != PlaybackInProgress {
		t.Fatalf("ReadActivePlayback(show) = %#v, %v", activeEpisodes, err)
	}

	activeMovies, err := adapter.ReadActivePlayback(t.Context(), InventoryRequest{Endpoint: endpoint, LibraryRemoteID: "movies", CollectionType: "movie"})
	if err != nil || len(activeMovies) != 2 || activeMovies[0].RemoteID != "m-1" || activeMovies[1].RemoteID != "m-2" {
		t.Fatalf("ReadActivePlayback(movie) = %#v, %v", activeMovies, err)
	}

	playback, found, err := adapter.ReadPlayback(t.Context(), PlaybackReadRequest{Endpoint: endpoint, RemoteItemID: "ep-1"})
	if err != nil || !found || playback.Status != PlaybackUnwatched {
		t.Fatalf("ReadPlayback(ep-1) = %#v, %t, %v", playback, found, err)
	}

	_, found, err = adapter.ReadPlayback(t.Context(), PlaybackReadRequest{Endpoint: endpoint, RemoteItemID: "missing"})
	if err != nil || found {
		t.Fatalf("ReadPlayback(missing) = found=%t, err=%v, want false, nil", found, err)
	}
}

func TestMediaBrowserAdapterReadsLightweightAndActivePlayback(t *testing.T) {
	t.Parallel()

	for _, kind := range []Kind{Jellyfin, Emby} {
		t.Run(string(kind), func(t *testing.T) {
			t.Parallel()
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				writer.Header().Set("Content-Type", "application/json")
				query := request.URL.Query()
				switch request.URL.Path {
				case "/Users/user-1/Items":
					if query.Get("IncludeItemTypes") != "Movie,Episode" || query.Get("Fields") != "" || query.Get("EnableTotalRecordCount") != "false" {
						t.Errorf("lightweight query = %s", request.URL.RawQuery)
					}
					switch query.Get("Filters") {
					case "":
						writeTestJSON(t, writer, map[string]any{"Items": []any{
							map[string]any{"Id": "m-1", "RunTimeTicks": 3_000_000_000, "UserData": map[string]any{"Played": true, "LastPlayedDate": "2026-08-22T10:00:00Z"}},
							map[string]any{"Id": "m-2", "RunTimeTicks": 3_000_000_000, "UserData": map[string]any{"Played": false}},
						}})
					case "IsPlayed":
						writeTestJSON(t, writer, map[string]any{"Items": []any{
							map[string]any{"Id": "m-1", "RunTimeTicks": 3_000_000_000, "UserData": map[string]any{"Played": true, "LastPlayedDate": "2026-08-22T10:00:00Z"}},
						}})
					case "IsResumable":
						writeTestJSON(t, writer, map[string]any{"Items": []any{
							map[string]any{"Id": "m-1", "RunTimeTicks": 3_000_000_000, "UserData": map[string]any{"Played": true, "PlaybackPositionTicks": 500_000_000}},
							map[string]any{"Id": "m-3", "RunTimeTicks": 3_000_000_000, "UserData": map[string]any{"PlaybackPositionTicks": 1_500_000_000}},
						}})
					default:
						http.NotFound(writer, request)
					}
				case "/Users/user-1/Items/missing":
					http.NotFound(writer, request)
				default:
					http.NotFound(writer, request)
				}
			}))
			t.Cleanup(server.Close)

			adapter := NewMediaBrowserAdapter(kind, server.Client())
			req := InventoryRequest{Endpoint: Endpoint{BaseURL: server.URL, Token: "token"}, AccountRemoteID: "user-1", LibraryRemoteID: "lib-1"}

			accountPlayback, err := adapter.ReadAccountPlayback(t.Context(), req)
			if err != nil || len(accountPlayback) != 2 || accountPlayback[0].Playback.Status != PlaybackWatched || accountPlayback[1].Playback.Status != PlaybackUnwatched {
				t.Fatalf("ReadAccountPlayback() = %#v, %v", accountPlayback, err)
			}

			active, err := adapter.ReadActivePlayback(t.Context(), req)
			if err != nil || len(active) != 2 || active[0].RemoteID != "m-1" || active[0].Playback.Status != PlaybackWatched || active[1].RemoteID != "m-3" || active[1].Playback.Status != PlaybackInProgress || active[1].Playback.PositionMS != 150_000 {
				t.Fatalf("ReadActivePlayback() = %#v, %v", active, err)
			}

			_, found, err := adapter.ReadPlayback(t.Context(), PlaybackReadRequest{Endpoint: req.Endpoint, AccountRemoteID: "user-1", RemoteItemID: "missing"})
			if err != nil || found {
				t.Fatalf("ReadPlayback(missing) = found=%t, err=%v, want false, nil", found, err)
			}
		})
	}
}

func TestMediaBrowserPlaybackPaginationIgnoresPerPageTotalRecordCount(t *testing.T) {
	t.Parallel()
	const pageSize = 2000
	page0 := make([]map[string]any, pageSize)
	for index := range page0 {
		page0[index] = map[string]any{
			"Id":           "item-" + string(rune('0'+index/1000)) + string(rune('0'+(index/100)%10)) + string(rune('0'+(index/10)%10)) + string(rune('0'+index%10)),
			"RunTimeTicks": int64(3_000_000_000),
			"UserData":     map[string]any{"Played": true},
		}
	}
	page1 := []map[string]any{{
		"Id": "item-last", "RunTimeTicks": int64(3_000_000_000),
		"UserData": map[string]any{"Played": true},
	}}
	var requestedStarts []string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		start := request.URL.Query().Get("StartIndex")
		requestedStarts = append(requestedStarts, start)
		writer.Header().Set("Content-Type", "application/json")
		// Mimic Jellyfin 12+ with EnableTotalRecordCount=false: TotalRecordCount equals len(Items).
		if start == "0" {
			writeTestJSON(t, writer, map[string]any{"Items": page0, "TotalRecordCount": len(page0)})
			return
		}
		writeTestJSON(t, writer, map[string]any{"Items": page1, "TotalRecordCount": len(page1)})
	}))
	t.Cleanup(server.Close)

	adapter := NewMediaBrowserAdapter(Jellyfin, server.Client())
	records, err := adapter.ReadAccountPlayback(t.Context(), InventoryRequest{
		Endpoint: Endpoint{BaseURL: server.URL, Token: "token"}, AccountRemoteID: "user-1", LibraryRemoteID: "lib-1",
	})
	if err != nil {
		t.Fatalf("ReadAccountPlayback() error = %v", err)
	}
	if len(records) != pageSize+1 || len(requestedStarts) != 2 || requestedStarts[0] != "0" || requestedStarts[1] != "2000" {
		t.Fatalf("ReadAccountPlayback() len=%d starts=%v, want len=%d starts=[0 2000]", len(records), requestedStarts, pageSize+1)
	}
}

func TestIncrementalPlaybackReadersMeetContract(t *testing.T) {
	t.Parallel()

	plexServer := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		q := request.URL.Query()
		writer.Header().Set("Content-Type", "application/json")
		switch {
		case q.Get("episode.unwatched") == "0":
			if q.Get("sort") != "lastViewedAt:desc" || request.Header.Get("X-Plex-Container-Size") != "50" || !strings.Contains(q.Get("excludeFields"), "grandparentTitle") {
				t.Errorf("plex recent watched query unexpected: %s size=%s", request.URL.RawQuery, request.Header.Get("X-Plex-Container-Size"))
			}
			writeTestJSON(t, writer, map[string]any{"MediaContainer": map[string]any{
				"totalSize": 3189,
				"Metadata":  []any{map[string]any{"ratingKey": "ep-9", "duration": 1_400_000, "viewCount": 1, "lastViewedAt": 1_777_000_999}},
			}})
		case q.Get("episode.inProgress") == "1":
			writeTestJSON(t, writer, map[string]any{"MediaContainer": map[string]any{
				"totalSize": 1,
				"Metadata":  []any{map[string]any{"ratingKey": "ep-2", "duration": 1_400_000, "viewOffset": 300_000, "lastViewedAt": 1_777_000_500}},
			}})
		default:
			http.NotFound(writer, request)
		}
	}))
	t.Cleanup(plexServer.Close)
	plexAdapter := NewPlexAdapter(plexServer.Client(), "https://plex.invalid")
	if plexAdapter.SupportsAccountWidePoll() {
		t.Fatal("PlexAdapter.SupportsAccountWidePoll() = true, want false")
	}
	head, err := plexAdapter.ReadRecentWatched(t.Context(), InventoryRequest{
		Endpoint: Endpoint{BaseURL: plexServer.URL, Token: "tok"}, LibraryRemoteID: "shows", CollectionType: "show",
	}, 0, 50)
	if err != nil || head.TotalWatched != 3189 || len(head.Records) != 1 || head.Records[0].RemoteID != "ep-9" {
		t.Fatalf("Plex ReadRecentWatched() = %+v, %v", head, err)
	}
	inProg, err := plexAdapter.ReadInProgress(t.Context(), InventoryRequest{
		Endpoint: Endpoint{BaseURL: plexServer.URL, Token: "tok"}, LibraryRemoteID: "shows", CollectionType: "show",
	})
	if err != nil || len(inProg) != 1 || inProg[0].Playback.Status != PlaybackInProgress || inProg[0].Playback.PositionMS != 300_000 {
		t.Fatalf("Plex ReadInProgress() = %+v, %v", inProg, err)
	}

	jfServer := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		q := request.URL.Query()
		writer.Header().Set("Content-Type", "application/json")
		if q.Get("ParentId") != "" {
			t.Errorf("account-wide query included ParentId=%q", q.Get("ParentId"))
		}
		switch q.Get("Filters") {
		case "IsPlayed":
			if q.Get("SortBy") != "DatePlayed" || q.Get("SortOrder") != "Descending" || q.Get("EnableTotalRecordCount") != "true" || q.Get("Limit") != "50" {
				t.Errorf("jf recent watched query unexpected: %s", request.URL.RawQuery)
			}
			writeTestJSON(t, writer, map[string]any{
				"TotalRecordCount": 5694,
				"Items":            []any{map[string]any{"Id": "m-1", "RunTimeTicks": 60_000_000_000, "UserData": map[string]any{"Played": true, "LastPlayedDate": "2026-08-22T10:00:00Z"}}},
			})
		case "IsResumable":
			writeTestJSON(t, writer, map[string]any{
				"Items": []any{map[string]any{"Id": "m-2", "RunTimeTicks": 60_000_000_000, "UserData": map[string]any{"PlaybackPositionTicks": 1_200_000_000}}},
			})
		default:
			http.NotFound(writer, request)
		}
	}))
	t.Cleanup(jfServer.Close)
	jfAdapter := NewMediaBrowserAdapter(Jellyfin, jfServer.Client())
	if !jfAdapter.SupportsAccountWidePoll() {
		t.Fatal("MediaBrowserAdapter.SupportsAccountWidePoll() = false, want true")
	}
	jfHead, err := jfAdapter.ReadRecentWatched(t.Context(), InventoryRequest{
		Endpoint: Endpoint{BaseURL: jfServer.URL, Token: "tok"}, AccountRemoteID: "user-1",
	}, 0, 50)
	if err != nil || jfHead.TotalWatched != 5694 || len(jfHead.Records) != 1 || jfHead.Records[0].RemoteID != "m-1" {
		t.Fatalf("JF ReadRecentWatched() = %+v, %v", jfHead, err)
	}
	jfInProg, err := jfAdapter.ReadInProgress(t.Context(), InventoryRequest{
		Endpoint: Endpoint{BaseURL: jfServer.URL, Token: "tok"}, AccountRemoteID: "user-1",
	})
	if err != nil || len(jfInProg) != 1 || jfInProg[0].Playback.Status != PlaybackInProgress || jfInProg[0].Playback.PositionMS != 120_000 {
		t.Fatalf("JF ReadInProgress() = %+v, %v", jfInProg, err)
	}
}
