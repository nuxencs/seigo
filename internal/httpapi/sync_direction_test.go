package httpapi

import (
	"bytes"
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
	if _, err := server.connections.SetConnectionSyncDirection(t.Context(), "connection", connections.SendOnly); err != nil {
		t.Fatal(err)
	}
	router := chi.NewRouter()
	router.Put("/api/v1/remote-accounts/{id}/sync-direction", server.updateRemoteAccountSyncDirection)
	for _, test := range []struct {
		id, body  string
		status    int
		direction connections.SyncDirection
		inherited bool
	}{
		{id: "account", body: `{"sync_direction":"send_only"}`, status: http.StatusOK, direction: connections.SendOnly},
		{id: "account", body: `{"sync_direction":"invalid"}`, status: http.StatusBadRequest},
		{id: "account", body: `{}`, status: http.StatusBadRequest},
		{id: "missing", body: `{"sync_direction":"send_receive"}`, status: http.StatusNotFound},
		{id: "account", body: `{"sync_direction":"send_receive"}`, status: http.StatusOK, direction: connections.SendAndReceive},
		{id: "account", body: `{"sync_direction":null}`, status: http.StatusOK, direction: connections.SendOnly, inherited: true},
		{id: "account", body: `{}`, status: http.StatusBadRequest},
		{id: "account", body: `null`, status: http.StatusBadRequest},
		{id: "account", body: `{"sync_direction":false}`, status: http.StatusBadRequest},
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
		if test.inherited {
			if account.SyncDirectionOverride != nil || !bytes.Contains(writer.Body.Bytes(), []byte(`"sync_direction_override":null`)) {
				t.Fatalf("cleared override is not explicit null in response: %s", writer.Body.String())
			}
		} else if account.SyncDirectionOverride == nil || *account.SyncDirectionOverride != test.direction {
			t.Fatalf("response override = %v", account.SyncDirectionOverride)
		}
	}
}

func TestConnectionSyncDirectionEndpoint(t *testing.T) {
	t.Parallel()
	server, store, _ := syncPlanFixture(t, 0)
	server.connections = connections.NewService(store, nil, nil)
	router := chi.NewRouter()
	router.Put("/api/v1/connections/{id}/sync-direction", server.updateConnectionSyncDirection)
	for _, test := range []struct {
		id, body  string
		status    int
		direction connections.SyncDirection
	}{
		{id: "connection", body: `{"sync_direction":"send_only"}`, status: http.StatusOK, direction: connections.SendOnly},
		{id: "connection", body: `{"sync_direction":"invalid"}`, status: http.StatusBadRequest},
		{id: "connection", body: `{}`, status: http.StatusBadRequest},
		{id: "connection", body: `{"sync_direction":null}`, status: http.StatusBadRequest},
		{id: "connection", body: `null`, status: http.StatusBadRequest},
		{id: "missing", body: `{"sync_direction":"send_receive"}`, status: http.StatusNotFound},
		{id: "connection", body: `{"sync_direction":"send_receive"}`, status: http.StatusOK, direction: connections.SendAndReceive},
	} {
		request := httptest.NewRequest(http.MethodPut, "/api/v1/connections/"+test.id+"/sync-direction", strings.NewReader(test.body))
		request.Header.Set("Content-Type", "application/json")
		writer := httptest.NewRecorder()
		router.ServeHTTP(writer, request)
		if writer.Code != test.status {
			t.Fatalf("PUT %s %s status %d: %s", test.id, test.body, writer.Code, writer.Body.String())
		}
		if test.status != http.StatusOK {
			continue
		}
		var connection connections.Connection
		if err := json.Unmarshal(writer.Body.Bytes(), &connection); err != nil || connection.SyncDirection != test.direction || len(connection.Accounts) != 1 {
			t.Fatalf("response = %+v, error %v", connection, err)
		}
		if account := connection.Accounts[0]; account.SyncDirection != test.direction || account.SyncDirectionOverride != nil {
			t.Fatalf("response account does not inherit updated server default: %+v", account)
		}
	}
}
