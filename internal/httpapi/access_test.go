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

func TestRemoteAccountAccessEndpoint(t *testing.T) {
	t.Parallel()
	server, store, _ := syncPlanFixture(t, 0)
	server.connections = connections.NewService(store, nil, nil)
	router := chi.NewRouter()
	router.Put("/api/v1/remote-accounts/{id}/access", server.updateRemoteAccountAccess)
	for _, test := range []struct {
		id, body string
		status   int
		mode     connections.AccessMode
	}{
		{id: "account", body: `{"access_mode":"read_only"}`, status: http.StatusOK, mode: connections.AccessReadOnly},
		{id: "account", body: `{"access_mode":"invalid"}`, status: http.StatusBadRequest},
		{id: "account", body: `{}`, status: http.StatusBadRequest},
		{id: "missing", body: `{"access_mode":"read_write"}`, status: http.StatusNotFound},
		{id: "account", body: `{"access_mode":"read_write"}`, status: http.StatusOK, mode: connections.AccessReadWrite},
	} {
		request := httptest.NewRequest(http.MethodPut, "/api/v1/remote-accounts/"+test.id+"/access", strings.NewReader(test.body))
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
		if err := json.Unmarshal(writer.Body.Bytes(), &account); err != nil || account.AccessMode != test.mode {
			t.Fatalf("response access = %q, error %v", account.AccessMode, err)
		}
	}
}
