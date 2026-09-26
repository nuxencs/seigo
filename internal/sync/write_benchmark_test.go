package sync_test

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime/pprof"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nuxencs/seigo/internal/connections"
	"github.com/nuxencs/seigo/internal/inventory"
	"github.com/nuxencs/seigo/internal/people"
	"github.com/nuxencs/seigo/internal/providers"
	"github.com/nuxencs/seigo/internal/secrets"
	"github.com/nuxencs/seigo/internal/storage"
	syncdomain "github.com/nuxencs/seigo/internal/sync"
	"github.com/rs/zerolog"
)

type writeBenchmarkAdapter struct {
	largeSyncAdapter
	writer   providers.StateWriter
	sessions providers.ActiveSessionReader
}

func (adapter *writeBenchmarkAdapter) WritePlaybackState(ctx context.Context, request providers.StateWriteRequest) error {
	return adapter.writer.WritePlaybackState(ctx, request)
}

func (adapter *writeBenchmarkAdapter) ActiveSessions(ctx context.Context, request providers.ActiveSessionRequest) ([]providers.ActiveSession, error) {
	return adapter.sessions.ActiveSessions(ctx, request)
}

type writeBenchmarkStore struct {
	*storage.Store
	resultDuration atomic.Int64
}

func (store *writeBenchmarkStore) SetMutationResult(ctx context.Context, mutationID string, state syncdomain.MutationState, message string, at time.Time, observation *syncdomain.Observation) error {
	started := time.Now()
	err := store.Store.SetMutationResult(ctx, mutationID, state, message, at, observation)
	store.resultDuration.Add(int64(time.Since(started)))
	return err
}

// Only writes and session reads use HTTP. All endpoints, credentials, and data are local fixtures.
func BenchmarkApplyPlayback(b *testing.B) {
	for _, kind := range []providers.Kind{providers.Plex, providers.Jellyfin, providers.Emby} {
		for _, protocol := range []string{"http", "https"} {
			for _, scenario := range []struct {
				name          string
				responseDelay time.Duration
				connectDelay  time.Duration
			}{
				{name: "immediate"},
				{name: "response_10ms", responseDelay: 10 * time.Millisecond},
				{name: "response_10ms_connect_20ms", responseDelay: 10 * time.Millisecond, connectDelay: 20 * time.Millisecond},
			} {
				for _, pool := range []string{"default", "provider"} {
					b.Run(string(kind)+"/"+protocol+"/"+scenario.name+"/"+pool, func(b *testing.B) {
						benchmarkApplyPlayback(b, kind, protocol, scenario.responseDelay, scenario.connectDelay, pool)
					})
				}
			}
		}
	}
}

func benchmarkApplyPlayback(b *testing.B, kind providers.Kind, protocol string, latency, connectDelay time.Duration, pool string) {
	b.Helper()
	var requests, accepted atomic.Int64
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requests.Add(1)
		if latency > 0 {
			select {
			case <-request.Context().Done():
				return
			case <-time.After(latency):
			}
		}
		_, _ = io.Copy(io.Discard, request.Body)
		switch request.URL.Path {
		case "/Sessions":
			_, _ = io.WriteString(writer, `[]`)
		case "/status/sessions":
			_, _ = io.WriteString(writer, `{"MediaContainer":{"Metadata":[]}}`)
		default:
			writer.WriteHeader(http.StatusNoContent)
		}
	}))
	server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			accepted.Add(1)
		}
	}
	client := providers.NewHTTPClient()
	if pool == "default" {
		client.Transport = http.DefaultTransport.(*http.Transport).Clone()
	}
	transport := client.Transport.(*http.Transport)
	if connectDelay > 0 {
		dial := transport.DialContext
		transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(connectDelay):
				return dial(ctx, network, address)
			}
		}
	}
	if protocol == "https" {
		server.StartTLS()
		transport.TLSClientConfig = server.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	} else {
		server.Start()
	}
	b.Cleanup(server.Close)
	b.Cleanup(client.CloseIdleConnections)
	actual := providers.NewRegistry(client)
	writer, err := actual.StateWriter(kind)
	if err != nil {
		b.Fatal(err)
	}
	sessions, err := actual.ActiveSessionReader(kind)
	if err != nil {
		b.Fatal(err)
	}
	adapter := &writeBenchmarkAdapter{
		largeSyncAdapter: largeSyncAdapter{states: map[string]providers.Playback{
			"http://baseline.test": {Status: providers.PlaybackWatched},
			server.URL:             {Status: providers.PlaybackUnwatched},
		}}, writer: writer, sessions: sessions,
	}
	registry := providers.NewTestRegistry(map[providers.Kind]providers.Adapter{kind: adapter})
	ctx := b.Context()
	database, err := storage.Open(ctx, "sqlite://"+filepath.Join(b.TempDir(), "seigo.db"))
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = database.Close() })
	store := &writeBenchmarkStore{Store: database}
	secretManager, err := secrets.LoadOrCreate(filepath.Join(b.TempDir(), "secret.key"))
	if err != nil {
		b.Fatal(err)
	}
	connectionService := connections.NewService(store, registry, secretManager)
	peopleService := people.NewService(store)
	inventoryService := inventory.NewService(store, connectionService, peopleService, registry, zerolog.Nop())
	service := syncdomain.NewService(store, inventoryService, connectionService, peopleService, registry, zerolog.Nop())
	person, err := peopleService.Create(ctx, "Alex")
	if err != nil {
		b.Fatal(err)
	}
	baselineID := ""
	for _, endpoint := range []string{"http://baseline.test", server.URL} {
		connection, err := connectionService.Create(ctx, connections.CreateInput{Kind: kind, Name: endpoint, BaseURL: endpoint, Token: "fixture-token"})
		if err != nil {
			b.Fatal(err)
		}
		if _, err := peopleService.MapAccount(ctx, person.ID, connection.Accounts[0].ID); err != nil {
			b.Fatal(err)
		}
		if baselineID == "" {
			baselineID = connection.Accounts[0].ID
		}
	}
	if _, err := inventoryService.Scan(ctx); err != nil {
		b.Fatal(err)
	}
	var totalRequests, totalConnections, totalResultDuration int64
	for b.Loop() {
		b.StopTimer()
		plan, err := service.Preview(ctx, person.ID, baselineID)
		if err != nil || plan.MutationCount != 1001 {
			b.Fatalf("preview count=%d, error=%v", plan.MutationCount, err)
		}
		requests.Store(0)
		accepted.Store(0)
		store.resultDuration.Store(0)
		b.StartTimer()
		var applied syncdomain.Plan
		pprof.Do(ctx, pprof.Labels("phase", "apply"), func(ctx context.Context) {
			applied, err = service.Apply(ctx, plan.ID)
		})
		if err != nil || applied.Status != syncdomain.PlanApplied || len(applied.Mutations) != 1001 {
			b.Fatalf("apply status=%s, count=%d, error=%v", applied.Status, len(applied.Mutations), err)
		}
		b.StopTimer()
		if got := requests.Load(); got != 1002 {
			b.Fatalf("provider requests=%d, want 1001 writes and one session read", got)
		}
		totalRequests += requests.Load()
		totalConnections += accepted.Load()
		totalResultDuration += store.resultDuration.Load()
		b.StartTimer()
	}
	b.ReportMetric(float64(totalRequests)/float64(b.N), "requests/op")
	b.ReportMetric(float64(totalConnections)/float64(b.N), "connections/op")
	b.ReportMetric(float64(totalResultDuration)/float64(b.N)/1e6, "persistence-total-ms/op")
}
