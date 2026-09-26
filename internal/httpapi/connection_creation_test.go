package httpapi

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nuxencs/seigo/internal/connections"
	"github.com/nuxencs/seigo/internal/providers"
	"github.com/nuxencs/seigo/internal/secrets"
	"github.com/nuxencs/seigo/internal/storage"
	"github.com/rs/zerolog"
)

func TestCreateConnectionSyncDirection(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name      string
		field     string
		status    int
		direction connections.SyncDirection
	}{
		{name: "omitted", status: http.StatusCreated, direction: connections.SendAndReceive},
		{name: "send only", field: `,"sync_direction":"send_only"`, status: http.StatusCreated, direction: connections.SendOnly},
		{name: "send and receive", field: `,"sync_direction":"send_receive"`, status: http.StatusCreated, direction: connections.SendAndReceive},
		{name: "unknown", field: `,"sync_direction":"invalid"`, status: http.StatusBadRequest},
		{name: "empty", field: `,"sync_direction":""`, status: http.StatusBadRequest},
		{name: "null", field: `,"sync_direction":null`, status: http.StatusBadRequest},
		{name: "boolean", field: `,"sync_direction":false`, status: http.StatusBadRequest},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			store, err := storage.Open(t.Context(), "sqlite://"+filepath.Join(t.TempDir(), "seigo.db"))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = store.Close() })
			secretManager, err := secrets.New(bytes.Repeat([]byte{0x42}, 32))
			if err != nil {
				t.Fatal(err)
			}
			adapter := &creationDirectionFixture{}
			registry := providers.NewTestRegistry(map[providers.Kind]providers.Adapter{providers.Jellyfin: adapter})
			server := &Server{connections: connections.NewService(store, registry, secretManager), logger: zerolog.Nop()}
			request := httptest.NewRequest(http.MethodPost, "/api/v1/connections", strings.NewReader(`{"kind":"jellyfin","name":"Living Room","base_url":"http://jellyfin:8096","token":"provider-token"`+test.field+`}`))
			request.Header.Set("Content-Type", "application/json")
			writer := httptest.NewRecorder()
			server.createConnection(writer, request)
			if writer.Code != test.status {
				t.Fatalf("POST status %d, want %d: %s", writer.Code, test.status, writer.Body.String())
			}
			saved, err := store.ListConnections(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if test.status != http.StatusCreated {
				if adapter.inspections != 0 || len(saved) != 0 {
					t.Fatalf("invalid direction caused %d provider calls and %d saved connections", adapter.inspections, len(saved))
				}
				return
			}
			var response connections.Connection
			if err := json.Unmarshal(writer.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			if len(saved) != 1 || saved[0].ID != response.ID {
				t.Fatalf("saved connections do not match response: %+v", saved)
			}
			for _, connection := range []connections.Connection{response, saved[0]} {
				if connection.SyncDirection != test.direction || len(connection.Accounts) != 2 {
					t.Fatalf("connection = %+v, want direction %q and two accounts", connection, test.direction)
				}
				for _, account := range connection.Accounts {
					if account.SyncDirection != test.direction || account.SyncDirectionOverride != nil {
						t.Fatalf("account does not inherit the initial default: %+v", account)
					}
				}
			}
		})
	}
}

type creationDirectionFixture struct {
	fixtureAdapter
	inspections int
}

func (fixture *creationDirectionFixture) Inspect(ctx context.Context, endpoint providers.Endpoint) (providers.ServerInfo, error) {
	fixture.inspections++
	return fixture.fixtureAdapter.Inspect(ctx, endpoint)
}
