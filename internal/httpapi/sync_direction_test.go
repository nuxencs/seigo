package httpapi

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/nuxencs/seigo/internal/connections"
)

func TestRemoteAccountSyncDirectionEndpoint(t *testing.T) {
	t.Parallel()
	server, store, _ := syncPlanFixture(t, 0)
	server.connections = connections.NewService(store, nil, nil)
	router := chi.NewRouter()
	router.Put("/api/v1/remote-accounts/{id}/sync-direction", server.updateRemoteAccountSyncDirection)
	for _, test := range []struct {
		id, body  string
		status    int
		direction connections.SyncDirection
	}{
		{id: "account", body: `{"sync_direction":"send_only"}`, status: http.StatusOK, direction: connections.SendOnly},
		{id: "account", body: `{"sync_direction":"invalid"}`, status: http.StatusBadRequest},
		{id: "account", body: `{}`, status: http.StatusBadRequest},
		{id: "missing", body: `{"sync_direction":"send_receive"}`, status: http.StatusNotFound},
		{id: "account", body: `{"sync_direction":"send_receive"}`, status: http.StatusOK, direction: connections.SendAndReceive},
	} {
		request := httptest.NewRequest(http.MethodPut, "/api/v1/remote-accounts/"+test.id+"/sync-direction", strings.NewReader(test.body))
		request.Header.Set("Content-Type", "application/json")
		writer := httptest.NewRecorder()
		router.ServeHTTP(writer, request)
		if writer.Code != test.status {
			t.Fatalf("PUT %s %s status %d: %s", test.id, test.body, writer.Code, writer.Body.String())
		}
		if test.status != http.StatusOK {
			continue
		}
		var account connections.RemoteAccount
		if err := json.Unmarshal(writer.Body.Bytes(), &account); err != nil || account.SyncDirection != test.direction {
			t.Fatalf("response direction = %q, error %v", account.SyncDirection, err)
		}
	}
}
