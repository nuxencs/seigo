package providers

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestStateWritesReuseConnectionsAcrossBursts(t *testing.T) {
	for _, kind := range []Kind{Plex, Jellyfin, Emby} {
		t.Run(string(kind), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			const width = MaximumConcurrentStateWrites
			var connections, requests atomic.Int32
			barriers := []chan struct{}{make(chan struct{}), make(chan struct{})}
			server := httptest.NewUnstartedServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				index := int(requests.Add(1)) - 1
				if index >= 2*width {
					t.Error("unexpected extra write request")
					writer.WriteHeader(http.StatusBadRequest)
					return
				}
				barrier := barriers[index/width]
				if index%width == width-1 {
					close(barrier)
				}
				select {
				case <-barrier:
					writer.WriteHeader(http.StatusNoContent)
				case <-ctx.Done():
					writer.WriteHeader(http.StatusRequestTimeout)
				}
			}))
			server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
				if state == http.StateNew {
					connections.Add(1)
				}
			}
			server.Start()
			defer server.Close()
			client := NewHTTPClient()
			defer client.CloseIdleConnections()
			writer, err := NewRegistry(client).StateWriter(kind)
			if err != nil {
				t.Fatal(err)
			}
			for round := range 2 {
				var group sync.WaitGroup
				for index := range width {
					group.Go(func() {
						err := writer.WritePlaybackState(ctx, StateWriteRequest{
							Endpoint: Endpoint{BaseURL: server.URL, Token: "fixture-token"}, AccountRemoteID: "alex",
							RemoteItemID: strconv.Itoa(round*width + index), Playback: Playback{Status: PlaybackWatched},
						})
						if err != nil {
							t.Error(err)
						}
					})
				}
				group.Wait()
			}
			if got := connections.Load(); got > width {
				t.Fatalf("two bursts opened %d connections; want reuse of the first %d", got, width)
			}
			if got := requests.Load(); got != 2*width {
				t.Fatalf("requests=%d, want %d", got, 2*width)
			}
		})
	}
}
