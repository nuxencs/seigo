package providers

import (
	"bytes"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"testing"
)

type inventoryPageTransport struct {
	pages    [][]byte
	requests int
}

func (transport *inventoryPageTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	transport.requests++
	start := request.URL.Query().Get("StartIndex")
	if start == "" {
		start = request.Header.Get("X-Plex-Container-Start")
	}
	offset, err := strconv.Atoi(start)
	if err != nil || offset < 0 || offset%1000 != 0 || offset/1000 >= len(transport.pages) {
		return nil, fmt.Errorf("unexpected inventory offset %q", start)
	}
	return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(transport.pages[offset/1000])), Request: request}, nil
}

func TestMediaBrowserResolvesSeriesFromLaterPages(t *testing.T) {
	t.Parallel()
	for _, kind := range []Kind{Jellyfin, Emby} {
		t.Run(string(kind), func(t *testing.T) {
			episodes := make([]map[string]any, 1000)
			for index := range episodes {
				episodes[index] = map[string]any{
					"Id": strconv.Itoa(index + 1), "Type": "Episode", "Name": "Episode", "SeriesId": "series", "SeriesName": "Show", "ParentIndexNumber": 1, "IndexNumber": index + 1,
					"RunTimeTicks": 3_000_000_000, "UserData": map[string]any{"Played": true},
				}
			}
			first, err := json.Marshal(map[string]any{"Items": episodes, "TotalRecordCount": 1001})
			if err != nil {
				t.Fatal(err)
			}
			last := []byte(`{"Items":[{"Id":"series","Type":"Series","Name":"Show","ProviderIds":{"Tvdb":"123"}}],"TotalRecordCount":1001}`)
			transport := &inventoryPageTransport{pages: [][]byte{first, last}}
			adapter := NewMediaBrowserAdapter(kind, &http.Client{Transport: transport})
			items, err := adapter.ReadInventory(t.Context(), InventoryRequest{Endpoint: Endpoint{BaseURL: "http://provider.test"}, AccountRemoteID: "account", LibraryRemoteID: "shows"})
			if err != nil || len(items) != 1000 || transport.requests != 2 {
				t.Fatalf("items=%d, requests=%d, error=%v", len(items), transport.requests, err)
			}
			for index, item := range items {
				if item.RemoteID != strconv.Itoa(index+1) || len(item.SeriesIDs) != 1 || item.SeriesIDs[0].Value != "123" || item.Playback.Status != PlaybackWatched || item.DurationMS != 300_000 {
					t.Fatalf("page conversion lost episode identity or playback at %d", index)
				}
			}
		})
	}
}

func TestInventoryDiscardsEarlierPagesWhenALaterPageFails(t *testing.T) {
	t.Parallel()
	for _, kind := range []Kind{Plex, Jellyfin, Emby} {
		t.Run(string(kind), func(t *testing.T) {
			movies := make([]map[string]any, 1000)
			for index := range movies {
				if kind == Plex {
					movies[index] = map[string]any{"ratingKey": strconv.Itoa(index + 1), "type": "movie", "title": "Movie"}
				} else {
					movies[index] = map[string]any{"Id": strconv.Itoa(index + 1), "Type": "Movie", "Name": "Movie"}
				}
			}
			var response any = map[string]any{"Items": movies, "TotalRecordCount": 1001}
			if kind == Plex {
				response = map[string]any{"MediaContainer": map[string]any{"Metadata": movies, "totalSize": 1001}}
			}
			first, err := json.Marshal(response)
			if err != nil {
				t.Fatal(err)
			}
			transport := &inventoryPageTransport{pages: [][]byte{first, []byte(`{"invalid"`)}}
			reader, err := NewRegistry(&http.Client{Transport: transport}).InventoryReader(kind)
			if err != nil {
				t.Fatal(err)
			}
			items, err := reader.ReadInventory(t.Context(), InventoryRequest{Endpoint: Endpoint{BaseURL: "http://provider.test"}, AccountRemoteID: "account", LibraryRemoteID: "movies", CollectionType: "movie"})
			if err == nil || len(items) != 0 || transport.requests != 2 {
				t.Fatalf("partial library escaped after a page failure: items=%d, requests=%d, error=%v", len(items), transport.requests, err)
			}
		})
	}
}
