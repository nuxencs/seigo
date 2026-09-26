package providers

import (
	"encoding/json/v2"
	"net/http"
	"strconv"
	"testing"
)

// Responses are built before timing, so the benchmark measures provider decoding and conversion.
func BenchmarkInventoryPages(b *testing.B) {
	const total = 18_000
	for _, kind := range []Kind{Plex, Jellyfin, Emby} {
		b.Run(string(kind), func(b *testing.B) {
			transport := &inventoryPageTransport{}
			for start := 0; start < total; start += 1000 {
				page := make([]map[string]any, 0, 1000)
				for index := start; index < start+1000; index++ {
					remoteID := strconv.Itoa(index + 1)
					if kind == Plex {
						page = append(page, map[string]any{
							"ratingKey": remoteID, "type": "movie", "title": "Benchmark movie " + remoteID,
							"year": 2020, "duration": 6_000_000, "viewCount": 1, "lastViewedAt": 1_700_000_000,
							"Guid":  []map[string]string{{"id": "tmdb://" + remoteID}},
							"Media": []map[string]any{{"Part": []map[string]string{{"file": "/movies/movie-" + remoteID + "/movie.mkv"}}}},
						})
					} else {
						page = append(page, map[string]any{
							"Id": remoteID, "Type": "Movie", "Name": "Benchmark movie " + remoteID,
							"ProductionYear": 2020, "RunTimeTicks": 60_000_000_000, "Path": "/movies/movie-" + remoteID + "/movie.mkv",
							"ProviderIds": map[string]string{"Tmdb": remoteID},
							"UserData":    map[string]any{"Played": true, "LastPlayedDate": "2023-11-14T22:13:20Z"},
						})
					}
				}
				var response any = map[string]any{"Items": page, "TotalRecordCount": total}
				if kind == Plex {
					response = map[string]any{"MediaContainer": map[string]any{"Metadata": page, "totalSize": total}}
				}
				encoded, err := json.Marshal(response)
				if err != nil {
					b.Fatal(err)
				}
				transport.pages = append(transport.pages, encoded)
			}
			registry := NewRegistry(&http.Client{Transport: transport})
			reader, err := registry.InventoryReader(kind)
			if err != nil {
				b.Fatal(err)
			}
			for b.Loop() {
				transport.requests = 0
				items, err := reader.ReadInventory(b.Context(), InventoryRequest{
					Endpoint:        Endpoint{BaseURL: "http://provider.test", Token: "test-token"},
					AccountRemoteID: "account", LibraryRemoteID: "movies", CollectionType: "movie",
				})
				if err != nil {
					b.Fatal(err)
				}
				if len(items) != total || transport.requests != total/1000 || items[total-1].RemoteID != strconv.Itoa(total) {
					b.Fatal("inventory pagination lost items or changed request count")
				}
			}
		})
	}
}
