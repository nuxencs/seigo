package sync

import (
	"context"
	"errors"
	"path/filepath"
	stdsync "sync"
	"sync/atomic"
	"testing"

	"github.com/nuxencs/seigo/internal/connections"
	"github.com/nuxencs/seigo/internal/providers"
	"github.com/nuxencs/seigo/internal/secrets"
)

type sessionCacheAdapter struct {
	reads atomic.Int32
	token atomic.Value
}

type connectionRepository struct {
	connection connections.Connection
	reads      *atomic.Int32
}

func TestPropagationRunUsesProviderStateWriteLimits(t *testing.T) {
	t.Parallel()

	run := newPropagationRun(t.Context(), &Service{}, "test")
	if got := cap(run.providerSlots); got != providers.MaximumConcurrentStateWrites {
		t.Fatalf("global provider write limit = %d, want %d", got, providers.MaximumConcurrentStateWrites)
	}
	if got := cap(run.serverSlot("server")); got != providers.MaximumConcurrentStateWrites {
		t.Fatalf("server write limit = %d, want %d", got, providers.MaximumConcurrentStateWrites)
	}
}

func (repository connectionRepository) SaveConnectionSnapshot(context.Context, connections.Connection) error {
	return errors.New("unexpected SaveConnectionSnapshot call")
}

func (repository connectionRepository) Connection(_ context.Context, id string) (connections.Connection, error) {
	repository.reads.Add(1)
	if id != repository.connection.ID {
		return connections.Connection{}, connections.ErrNotFound
	}
	return repository.connection, nil
}

func (repository connectionRepository) ListConnections(context.Context) ([]connections.Connection, error) {
	return []connections.Connection{repository.connection}, nil
}

func (connectionRepository) DeleteConnection(context.Context, string) error {
	return errors.New("unexpected DeleteConnection call")
}

func (connectionRepository) RemoteAccount(context.Context, string) (connections.RemoteAccount, error) {
	return connections.RemoteAccount{}, connections.ErrNotFound
}

func (connectionRepository) UpdateRemoteAccountCredential(context.Context, string, providers.CredentialState, []byte) error {
	return errors.New("unexpected UpdateRemoteAccountCredential call")
}

func (connectionRepository) UpdateRemoteAccountSyncDirection(context.Context, string, *connections.SyncDirection) error {
	return errors.New("unexpected UpdateRemoteAccountSyncDirection call")
}

func (connectionRepository) UpdateConnectionSyncDirection(context.Context, string, connections.SyncDirection) error {
	return errors.New("unexpected UpdateConnectionSyncDirection call")
}

func (connectionRepository) UpdateLibraryEnabled(context.Context, string, string, bool) error {
	return errors.New("unexpected UpdateLibraryEnabled call")
}

func (*sessionCacheAdapter) Inspect(context.Context, providers.Endpoint) (providers.ServerInfo, error) {
	return providers.ServerInfo{ID: "server", Name: "Server", Version: "1"}, nil
}

func (*sessionCacheAdapter) DiscoverAccounts(context.Context, providers.Endpoint, providers.ServerInfo) ([]providers.RemoteAccount, error) {
	return []providers.RemoteAccount{{RemoteID: "alex", Name: "Alex", CredentialState: providers.CredentialConnection}}, nil
}

func (*sessionCacheAdapter) DiscoverLibraries(context.Context, providers.Endpoint) ([]providers.Library, error) {
	return []providers.Library{{RemoteID: "movies", Name: "Movies", CollectionType: "movies", Supported: true}}, nil
}

func (adapter *sessionCacheAdapter) ActiveSessions(_ context.Context, request providers.ActiveSessionRequest) ([]providers.ActiveSession, error) {
	adapter.reads.Add(1)
	adapter.token.Store(request.Endpoint.Token)
	return []providers.ActiveSession{{RemoteItemID: "arrival", AccountRemoteID: "alex", AccountName: "Alex"}}, nil
}

func TestPropagationRunFetchesActiveSessionsOncePerServer(t *testing.T) {
	ctx := context.Background()
	secretManager, err := secrets.LoadOrCreate(filepath.Join(t.TempDir(), "secret.key"))
	if err != nil {
		t.Fatalf("secrets.LoadOrCreate() error = %v", err)
	}
	encryptedToken, err := secretManager.Seal("connection-token", "connection:connection")
	if err != nil {
		t.Fatalf("Seal() error = %v", err)
	}
	adapter := &sessionCacheAdapter{}
	registry := providers.NewTestRegistry(map[providers.Kind]providers.Adapter{providers.Plex: adapter})
	connection := connections.Connection{
		ID: "connection", Kind: providers.Plex, Name: "Server", BaseURL: "http://server.test", EncryptedToken: encryptedToken,
	}
	var connectionReads atomic.Int32
	connectionService := connections.NewService(connectionRepository{connection: connection, reads: &connectionReads}, registry, secretManager)
	run := newPropagationRun(t.Context(), &Service{connections: connectionService, providers: registry}, "test")

	var calls stdsync.WaitGroup
	calls.Add(8)
	for range 8 {
		go func() {
			defer calls.Done()
			sessions, sessionsErr := run.activeSessions(ctx, connection.ID, connection.Kind)
			if sessionsErr != nil || len(sessions) != 1 {
				t.Errorf("activeSessions() = %#v, %v", sessions, sessionsErr)
			}
		}()
	}
	calls.Wait()
	if reads := adapter.reads.Load(); reads != 1 {
		t.Fatalf("active-session provider reads = %d, want 1", reads)
	}
	if reads := connectionReads.Load(); reads != 1 {
		t.Fatalf("connection credential reads = %d, want 1", reads)
	}
	if token, _ := adapter.token.Load().(string); token != "connection-token" {
		t.Fatalf("active-session credential = %q, want connection credential", token)
	}
}

func TestActiveSessionMatchingPreservesProviderIdentityRules(t *testing.T) {
	account := connections.RemoteAccount{RemoteID: "user-1", Name: "Alex"}
	tests := []struct {
		name    string
		kind    providers.Kind
		session providers.ActiveSession
		want    bool
	}{
		{name: "Jellyfin matching remote ID", kind: providers.Jellyfin, session: providers.ActiveSession{RemoteItemID: "movie", AccountRemoteID: "user-1"}, want: true},
		{name: "Jellyfin different remote ID", kind: providers.Jellyfin, session: providers.ActiveSession{RemoteItemID: "movie", AccountRemoteID: "user-2"}},
		{name: "Plex matching name", kind: providers.Plex, session: providers.ActiveSession{RemoteItemID: "movie", AccountName: "Alex"}, want: true},
		{name: "Plex different name", kind: providers.Plex, session: providers.ActiveSession{RemoteItemID: "movie", AccountName: "Sam"}},
		{name: "Plex missing session identity stays safe", kind: providers.Plex, session: providers.ActiveSession{RemoteItemID: "movie"}, want: true},
		{name: "Different item", kind: providers.Plex, session: providers.ActiveSession{RemoteItemID: "other", AccountName: "Alex"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := activeSessionMatches(test.kind, []providers.ActiveSession{test.session}, account, "movie"); got != test.want {
				t.Fatalf("activeSessionMatches() = %t, want %t", got, test.want)
			}
		})
	}
}
