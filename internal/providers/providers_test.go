package providers

import (
	"context"
	"encoding/json/v2"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestMediaBrowserAdaptersMeetDiscoveryContract(t *testing.T) {
	t.Parallel()

	for _, kind := range []Kind{Jellyfin, Emby} {
		t.Run(string(kind), func(t *testing.T) {
			t.Parallel()
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				if request.Header.Get("X-Emby-Token") != "test-token" {
					t.Errorf("X-Emby-Token = %q, want test-token", request.Header.Get("X-Emby-Token"))
				}
				writer.Header().Set("Content-Type", "application/json")
				switch request.URL.Path {
				case "/System/Info":
					writeTestJSON(t, writer, map[string]any{"Id": "server-1", "ServerName": "Living Room", "Version": "1.2.3"})
				case "/Users":
					writeTestJSON(t, writer, []any{
						map[string]any{"Id": "user-1", "Name": "Alex", "Policy": map[string]any{"IsAdministrator": true}},
						map[string]any{"Id": "user-2", "Name": "Sam", "Policy": map[string]any{"IsDisabled": false}},
					})
				case "/Library/VirtualFolders":
					writeTestJSON(t, writer, []any{
						map[string]any{"ItemId": "lib-1", "Name": "Films", "CollectionType": "movies"},
						map[string]any{"ItemId": "lib-2", "Name": "Music", "CollectionType": "music"},
					})
				default:
					http.NotFound(writer, request)
				}
			}))
			t.Cleanup(server.Close)

			adapter := NewMediaBrowserAdapter(kind, &http.Client{Timeout: time.Second})
			assertDiscoveryContract(t, adapter, Endpoint{BaseURL: server.URL, Token: "test-token"})
		})
	}
}

func TestPlexAdapterMeetsDiscoveryContract(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("X-Plex-Token") != "test-token" {
			t.Errorf("X-Plex-Token = %q, want test-token", request.Header.Get("X-Plex-Token"))
		}
		writer.Header().Set("Content-Type", "application/json")
		switch request.URL.Path {
		case "/":
			writeTestJSON(t, writer, map[string]any{"MediaContainer": map[string]any{
				"machineIdentifier": "server-1", "friendlyName": "Living Room", "version": "1.2.3",
			}})
		case "/library/sections":
			writeTestJSON(t, writer, map[string]any{"MediaContainer": map[string]any{"Directory": []any{
				map[string]any{"key": "lib-1", "title": "Films", "type": "movie"},
				map[string]any{"key": "lib-2", "title": "Music", "type": "artist"},
			}}})
		default:
			http.NotFound(writer, request)
		}
	}))
	t.Cleanup(server.Close)

	cloud := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("X-Plex-Token") != "test-token" {
			t.Errorf("cloud X-Plex-Token = %q, want test-token", request.Header.Get("X-Plex-Token"))
		}
		switch request.URL.Path {
		case "/api/v2/user":
			writer.Header().Set("Content-Type", "application/json")
			writeTestJSON(t, writer, map[string]any{"id": 1, "uuid": "user-1", "friendlyName": "Alex"})
		case "/api/v2/home/users":
			writer.Header().Set("Content-Type", "application/json")
			writeTestJSON(t, writer, map[string]any{"users": []any{
				map[string]any{"id": 1, "uuid": "user-1", "friendlyName": "Alex", "admin": true},
				map[string]any{"id": 2, "uuid": "user-2", "friendlyName": "Sam"},
			}})
		case "/api/users":
			writer.Header().Set("Content-Type", "application/xml")
			_, _ = writer.Write([]byte(`<MediaContainer><User id="3" uuid="user-3" title="Taylor" /></MediaContainer>`))
		case "/api/servers/server-1/shared_servers":
			writer.Header().Set("Content-Type", "application/xml")
			_, _ = writer.Write([]byte(`<MediaContainer><SharedServer userID="3" accessToken="shared-token" /></MediaContainer>`))
		default:
			http.NotFound(writer, request)
		}
	}))
	t.Cleanup(cloud.Close)

	adapter := NewPlexAdapter(&http.Client{Timeout: time.Second}, cloud.URL)
	assertDiscoveryContract(t, adapter, Endpoint{BaseURL: server.URL, Token: "test-token"})

	info, _ := adapter.Inspect(context.Background(), Endpoint{BaseURL: server.URL, Token: "test-token"})
	accounts, _ := adapter.DiscoverAccounts(context.Background(), Endpoint{BaseURL: server.URL, Token: "test-token"}, info)
	if len(accounts) != 3 {
		t.Fatalf("DiscoverAccounts() count = %d, want 3", len(accounts))
	}
	states := map[string]CredentialState{}
	for _, account := range accounts {
		states[account.RemoteID] = account.CredentialState
	}
	if states["user-1"] != CredentialConnection || states["user-2"] != CredentialRequiresPIN || states["user-3"] != CredentialAccount {
		t.Fatalf("DiscoverAccounts() credential states = %#v", states)
	}
}

func TestNormalizeBaseURL(t *testing.T) {
	t.Parallel()

	normalized, err := NormalizeBaseURL(" https://media.example.test/jellyfin/ ")
	if err != nil {
		t.Fatalf("NormalizeBaseURL() error = %v", err)
	}
	if normalized != "https://media.example.test/jellyfin" {
		t.Fatalf("NormalizeBaseURL() = %q", normalized)
	}
	if _, err := NormalizeBaseURL("ftp://media.example.test"); err == nil {
		t.Fatal("NormalizeBaseURL() ftp error = nil, want error")
	}
}

func TestProviderCapabilities(t *testing.T) {
	t.Parallel()
	for _, kind := range []Kind{Plex, Jellyfin, Emby} {
		capabilities, err := CapabilitiesFor(kind)
		if err != nil {
			t.Fatalf("CapabilitiesFor(%s) error = %v", kind, err)
		}
		if !capabilities.PlaybackStates || !capabilities.ResumePosition || !capabilities.ActiveSessionGuard {
			t.Fatalf("CapabilitiesFor(%s) missing core behavior = %#v", kind, capabilities)
		}
	}
	plex, _ := CapabilitiesFor(Plex)
	if plex.LastPlayedAtWrite || plex.AccountCredentials != "per_account" || plex.ActiveSessionIdentity != "display_name" {
		t.Fatalf("CapabilitiesFor(plex) = %#v", plex)
	}
	for _, kind := range []Kind{Jellyfin, Emby} {
		capabilities, _ := CapabilitiesFor(kind)
		if !capabilities.LastPlayedAtWrite || capabilities.AccountCredentials != "connection" || capabilities.ActiveSessionIdentity != "remote_id" {
			t.Fatalf("CapabilitiesFor(%s) = %#v", kind, capabilities)
		}
	}
}

func TestMediaBrowserAdaptersMeetInventoryContract(t *testing.T) {
	t.Parallel()
	for _, kind := range []Kind{Jellyfin, Emby} {
		t.Run(string(kind), func(t *testing.T) {
			t.Parallel()
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				if request.URL.Path != "/Users/user-1/Items" || request.URL.Query().Get("Recursive") != "true" {
					t.Errorf("inventory request = %s?%s", request.URL.Path, request.URL.RawQuery)
				}
				writeTestJSON(t, writer, map[string]any{"TotalRecordCount": 3, "Items": []any{
					map[string]any{"Id": "series-1", "Type": "Series", "Name": "Severance", "ProviderIds": map[string]string{"Tvdb": "371980"}},
					map[string]any{"Id": "episode-1", "Type": "Episode", "Name": "Pilot", "SeriesId": "series-1", "SeriesName": "Severance", "ParentIndexNumber": 1, "IndexNumber": 1, "RunTimeTicks": 3_000_000_000, "Path": "/tv/severance/s01e01.mkv", "ProviderIds": map[string]string{"Tvdb": "8110898"}},
					map[string]any{"Id": "movie-1", "Type": "Movie", "Name": "Arrival", "ProductionYear": 2016, "ProviderIds": map[string]string{"Tmdb": "329865"}},
				}})
			}))
			t.Cleanup(server.Close)
			adapter := NewMediaBrowserAdapter(kind, &http.Client{Timeout: time.Second})
			items, err := adapter.ReadInventory(context.Background(), InventoryRequest{Endpoint: Endpoint{BaseURL: server.URL, Token: "test-token"}, AccountRemoteID: "user-1", LibraryRemoteID: "library-1"})
			if err != nil {
				t.Fatalf("ReadInventory() error = %v", err)
			}
			if len(items) != 2 || len(items[0].SeriesIDs) != 1 || items[0].SeriesIDs[0].Namespace != "tvdb" || items[0].DurationMS != 300_000 {
				t.Fatalf("ReadInventory() = %#v", items)
			}
		})
	}
}

func TestPlexAdapterMeetsInventoryContract(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Query().Get("type") {
		case "2":
			writeTestJSON(t, writer, map[string]any{"MediaContainer": map[string]any{"Metadata": []any{
				map[string]any{"ratingKey": "series-1", "guid": "plex://show/series-1", "type": "show", "title": "Severance", "Guid": []any{map[string]string{"id": "tvdb://371980"}}},
			}}})
		case "4":
			writeTestJSON(t, writer, map[string]any{"MediaContainer": map[string]any{"Metadata": []any{
				map[string]any{"ratingKey": "episode-1", "guid": "plex://episode/episode-1", "type": "episode", "title": "Pilot", "grandparentTitle": "Severance", "grandparentRatingKey": "series-1", "parentIndex": 1, "index": 1, "duration": 300000, "Guid": []any{map[string]string{"id": "tvdb://8110898"}}, "Media": []any{map[string]any{"Part": []any{map[string]string{"file": "/tv/severance/s01e01.mkv"}}}}},
			}}})
		default:
			http.NotFound(writer, request)
		}
	}))
	t.Cleanup(server.Close)
	adapter := NewPlexAdapter(&http.Client{Timeout: time.Second}, "https://plex.invalid")
	items, err := adapter.ReadInventory(context.Background(), InventoryRequest{Endpoint: Endpoint{BaseURL: server.URL, Token: "test-token"}, LibraryRemoteID: "library-1", CollectionType: "show"})
	if err != nil {
		t.Fatalf("ReadInventory() error = %v", err)
	}
	if len(items) != 1 || items[0].SeriesIDs[0].Value != "371980" || items[0].Path == "" {
		t.Fatalf("ReadInventory() = %#v", items)
	}
}

func TestMediaBrowserPlaybackWriteContract(t *testing.T) {
	t.Parallel()
	for _, kind := range []Kind{Jellyfin, Emby} {
		t.Run(string(kind), func(t *testing.T) {
			t.Parallel()
			type receivedRequest struct{ method, path, body string }
			received := make(chan receivedRequest, 3)
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				body, _ := io.ReadAll(request.Body)
				received <- receivedRequest{request.Method, request.URL.Path, string(body)}
				writer.WriteHeader(http.StatusNoContent)
			}))
			t.Cleanup(server.Close)
			adapter := NewMediaBrowserAdapter(kind, &http.Client{Timeout: time.Second})
			endpoint := Endpoint{BaseURL: server.URL, Token: "token"}
			requests := []StateWriteRequest{
				{Endpoint: endpoint, AccountRemoteID: "user", RemoteItemID: "movie", Playback: Playback{Status: PlaybackWatched}},
				{Endpoint: endpoint, AccountRemoteID: "user", RemoteItemID: "movie", Playback: Playback{Status: PlaybackUnwatched}},
				{Endpoint: endpoint, AccountRemoteID: "user", RemoteItemID: "movie", Playback: Playback{Status: PlaybackInProgress, PositionMS: 12_345}},
			}
			for _, request := range requests {
				if err := adapter.WritePlaybackState(context.Background(), request); err != nil {
					t.Fatalf("WritePlaybackState() error = %v", err)
				}
			}
			want := []receivedRequest{
				{http.MethodPost, "/Users/user/PlayedItems/movie", ""},
				{http.MethodDelete, "/Users/user/PlayedItems/movie", ""},
			}
			for _, expected := range want {
				actual := <-received
				if actual != expected {
					t.Fatalf("playback request = %#v, want %#v", actual, expected)
				}
			}
			progress := <-received
			var progressBody struct {
				PlaybackPositionTicks int64 `json:"PlaybackPositionTicks"`
				Played                bool  `json:"Played"`
			}
			if err := json.Unmarshal([]byte(progress.body), &progressBody); err != nil {
				t.Fatalf("decode progress request: %v", err)
			}
			if progress.method != http.MethodPost || progress.path != "/Users/user/Items/movie/UserData" || progressBody.PlaybackPositionTicks != 123_450_000 || progressBody.Played {
				t.Fatalf("progress request = %#v", progress)
			}
		})
	}
}

func TestMediaBrowserActiveSessionContract(t *testing.T) {
	t.Parallel()
	for _, kind := range []Kind{Jellyfin, Emby} {
		t.Run(string(kind), func(t *testing.T) {
			t.Parallel()
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				if request.URL.Path != "/Sessions" {
					t.Errorf("session request path = %q", request.URL.Path)
				}
				writeTestJSON(t, writer, []any{
					map[string]any{"UserId": "user", "NowPlayingItem": map[string]any{"Id": "active-item"}},
					map[string]any{"UserId": "other", "NowPlayingItem": map[string]any{"Id": "other-item"}},
				})
			}))
			t.Cleanup(server.Close)
			adapter := NewMediaBrowserAdapter(kind, &http.Client{Timeout: time.Second})
			active, err := adapter.ActiveItemIDs(context.Background(), ActiveSessionRequest{
				Endpoint: Endpoint{BaseURL: server.URL, Token: "token"}, AccountRemoteID: "user",
			})
			if err != nil {
				t.Fatalf("ActiveItemIDs() error = %v", err)
			}
			if !active["active-item"] || active["other-item"] || len(active) != 1 {
				t.Fatalf("ActiveItemIDs() = %#v", active)
			}
		})
	}
}

func TestPlexActiveSessionContract(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/status/sessions" {
			t.Errorf("session request path = %q", request.URL.Path)
		}
		writeTestJSON(t, writer, map[string]any{"MediaContainer": map[string]any{"Metadata": []any{
			map[string]any{"ratingKey": "active-item", "User": map[string]any{"title": "Alex"}},
			map[string]any{"ratingKey": "other-item", "User": map[string]any{"title": "Sam"}},
		}}})
	}))
	t.Cleanup(server.Close)
	adapter := NewPlexAdapter(&http.Client{Timeout: time.Second}, "https://plex.invalid")
	active, err := adapter.ActiveItemIDs(context.Background(), ActiveSessionRequest{
		Endpoint: Endpoint{BaseURL: server.URL, Token: "token"}, AccountName: "Alex",
	})
	if err != nil {
		t.Fatalf("ActiveItemIDs() error = %v", err)
	}
	if !active["active-item"] || active["other-item"] || len(active) != 1 {
		t.Fatalf("ActiveItemIDs() = %#v", active)
	}
}

func TestPlexAccountCredentialContract(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/api/v2/home/users/user-2/switch":
			if request.Method != http.MethodPost || request.URL.Query().Get("pin") != "1234" || request.Header.Get("X-Plex-Token") != "admin-token" {
				t.Errorf("switch request = %s %s, token %q", request.Method, request.URL.String(), request.Header.Get("X-Plex-Token"))
			}
			writeTestJSON(t, writer, map[string]string{"authToken": "temporary-token"})
		case "/api/v2/resources":
			if request.Header.Get("X-Plex-Token") != "temporary-token" {
				t.Errorf("resource token = %q", request.Header.Get("X-Plex-Token"))
			}
			writeTestJSON(t, writer, []any{
				map[string]string{"provides": "server", "clientIdentifier": "other-server", "accessToken": "other-token"},
				map[string]string{"provides": "server", "clientIdentifier": "server-1", "accessToken": "account-token"},
			})
		default:
			http.NotFound(writer, request)
		}
	}))
	t.Cleanup(server.Close)
	adapter := NewPlexAdapter(&http.Client{Timeout: time.Second}, server.URL)
	token, err := adapter.ProvisionAccountCredential(context.Background(), AccountCredentialRequest{
		Endpoint: Endpoint{Token: "admin-token"}, ServerID: "server-1", AccountRemoteID: "user-2", PIN: "1234",
	})
	if err != nil {
		t.Fatalf("ProvisionAccountCredential() error = %v", err)
	}
	if token != "account-token" {
		t.Fatalf("ProvisionAccountCredential() = %q, want account-token", token)
	}
	if _, err := adapter.ProvisionAccountCredential(context.Background(), AccountCredentialRequest{PIN: "12ab"}); err == nil {
		t.Fatal("ProvisionAccountCredential() invalid PIN error = nil")
	}
}

func TestPlexPlaybackWriteContract(t *testing.T) {
	t.Parallel()
	type receivedRequest struct{ method, path, state string }
	received := make(chan receivedRequest, 2)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		received <- receivedRequest{request.Method, request.URL.Path, request.URL.Query().Get("state")}
		writer.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(server.Close)
	adapter := NewPlexAdapter(&http.Client{Timeout: time.Second}, "https://plex.invalid")
	err := adapter.WritePlaybackState(context.Background(), StateWriteRequest{
		Endpoint: Endpoint{BaseURL: server.URL, Token: "token"}, RemoteItemID: "42",
		PreviousStatus: PlaybackWatched, Playback: Playback{Status: PlaybackInProgress, PositionMS: 12_345, DurationMS: 100_000},
	})
	if err != nil {
		t.Fatalf("WritePlaybackState() error = %v", err)
	}
	if first := <-received; first.method != http.MethodGet || first.path != "/:/unscrobble" {
		t.Fatalf("first Plex request = %#v", first)
	}
	if second := <-received; second.method != http.MethodPost || second.path != "/:/timeline/" || second.state != "stopped" {
		t.Fatalf("second Plex request = %#v", second)
	}
}

func assertDiscoveryContract(t *testing.T, adapter Adapter, endpoint Endpoint) {
	t.Helper()

	info, err := adapter.Inspect(context.Background(), endpoint)
	if err != nil {
		t.Fatalf("Inspect() error = %v", err)
	}
	if info.ID != "server-1" || info.Name != "Living Room" {
		t.Fatalf("Inspect() = %#v", info)
	}
	accounts, err := adapter.DiscoverAccounts(context.Background(), endpoint, info)
	if err != nil {
		t.Fatalf("DiscoverAccounts() error = %v", err)
	}
	if len(accounts) < 2 || accounts[0].Name != "Alex" {
		t.Fatalf("DiscoverAccounts() = %#v", accounts)
	}
	libraries, err := adapter.DiscoverLibraries(context.Background(), endpoint)
	if err != nil {
		t.Fatalf("DiscoverLibraries() error = %v", err)
	}
	if len(libraries) != 2 || !libraries[0].Supported || libraries[1].Supported {
		t.Fatalf("DiscoverLibraries() = %#v", libraries)
	}
}

func writeTestJSON(t *testing.T, writer http.ResponseWriter, value any) {
	t.Helper()
	if err := json.MarshalWrite(writer, value); err != nil {
		t.Fatalf("encode fixture: %v", err)
	}
}
