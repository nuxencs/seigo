package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/nuxencs/seigo/internal/auth"
	"github.com/nuxencs/seigo/internal/automation"
	"github.com/nuxencs/seigo/internal/connections"
	"github.com/nuxencs/seigo/internal/people"
	"github.com/nuxencs/seigo/internal/providers"
	"github.com/nuxencs/seigo/internal/secrets"
	"github.com/nuxencs/seigo/internal/storage"
	syncdomain "github.com/nuxencs/seigo/internal/sync"
)

func TestOperatorSetupSessionAndLogout(t *testing.T) {
	t.Parallel()

	store, err := storage.Open(context.Background(), "sqlite://"+filepath.Join(t.TempDir(), "seigo.db"))
	if err != nil {
		t.Fatalf("storage.Open() error = %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := httptest.NewServer(NewServer(Dependencies{Auth: auth.NewService(store, time.Hour), Store: store}, logger, false))
	t.Cleanup(server.Close)

	client := server.Client()
	setupResponse := sendJSON(t, client, http.MethodPost, server.URL+"/api/v1/setup", map[string]string{
		"username": "operator",
		"password": "correct horse battery staple",
	}, nil)
	if setupResponse.StatusCode != http.StatusCreated {
		t.Fatalf("setup status = %d, want %d", setupResponse.StatusCode, http.StatusCreated)
	}
	if len(setupResponse.Cookies()) != 1 {
		t.Fatalf("setup cookie count = %d, want 1", len(setupResponse.Cookies()))
	}
	sessionCookie := setupResponse.Cookies()[0]
	if !sessionCookie.HttpOnly || sessionCookie.SameSite != http.SameSiteStrictMode {
		t.Fatalf("session cookie flags = HttpOnly %v, SameSite %v", sessionCookie.HttpOnly, sessionCookie.SameSite)
	}
	_ = setupResponse.Body.Close()

	sessionResponse := sendJSON(t, client, http.MethodGet, server.URL+"/api/v1/session", nil, sessionCookie)
	if sessionResponse.StatusCode != http.StatusOK {
		t.Fatalf("session status = %d, want %d", sessionResponse.StatusCode, http.StatusOK)
	}
	_ = sessionResponse.Body.Close()

	logoutResponse := sendJSON(t, client, http.MethodDelete, server.URL+"/api/v1/session", nil, sessionCookie)
	if logoutResponse.StatusCode != http.StatusNoContent {
		t.Fatalf("logout status = %d, want %d", logoutResponse.StatusCode, http.StatusNoContent)
	}
	_ = logoutResponse.Body.Close()

	staleSessionResponse := sendJSON(t, client, http.MethodGet, server.URL+"/api/v1/session", nil, sessionCookie)
	if staleSessionResponse.StatusCode != http.StatusUnauthorized {
		t.Fatalf("stale session status = %d, want %d", staleSessionResponse.StatusCode, http.StatusUnauthorized)
	}
	_ = staleSessionResponse.Body.Close()
}

func TestSetupCanOnlyRunOnce(t *testing.T) {
	t.Parallel()

	store, err := storage.Open(context.Background(), "sqlite://"+filepath.Join(t.TempDir(), "seigo.db"))
	if err != nil {
		t.Fatalf("storage.Open() error = %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := httptest.NewServer(NewServer(Dependencies{Auth: auth.NewService(store, time.Hour), Store: store}, logger, false))
	t.Cleanup(server.Close)

	payload := map[string]string{"username": "operator", "password": "correct horse battery staple"}
	firstResponse := sendJSON(t, server.Client(), http.MethodPost, server.URL+"/api/v1/setup", payload, nil)
	_ = firstResponse.Body.Close()
	secondResponse := sendJSON(t, server.Client(), http.MethodPost, server.URL+"/api/v1/setup", payload, nil)
	defer secondResponse.Body.Close()
	if secondResponse.StatusCode != http.StatusConflict {
		t.Fatalf("second setup status = %d, want %d", secondResponse.StatusCode, http.StatusConflict)
	}
}

func TestConnectionPersonAndMappingFlow(t *testing.T) {
	t.Parallel()

	store, err := storage.Open(context.Background(), "sqlite://"+filepath.Join(t.TempDir(), "seigo.db"))
	if err != nil {
		t.Fatalf("storage.Open() error = %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	secretManager, err := secrets.New(bytes.Repeat([]byte{0x42}, 32))
	if err != nil {
		t.Fatalf("secrets.New() error = %v", err)
	}
	registry := providers.NewTestRegistry(map[providers.Kind]providers.Adapter{
		providers.Jellyfin: fixtureAdapter{},
	})
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := httptest.NewServer(NewServer(Dependencies{
		Auth:        auth.NewService(store, time.Hour),
		Connections: connections.NewService(store, registry, secretManager),
		People:      people.NewService(store),
		Store:       store,
	}, logger, false))
	t.Cleanup(server.Close)

	setupResponse := sendJSON(t, server.Client(), http.MethodPost, server.URL+"/api/v1/setup", map[string]string{
		"username": "operator", "password": "correct horse battery staple",
	}, nil)
	sessionCookie := setupResponse.Cookies()[0]
	_ = setupResponse.Body.Close()

	connectionResponse := sendJSON(t, server.Client(), http.MethodPost, server.URL+"/api/v1/connections", map[string]string{
		"kind": "jellyfin", "name": "Living Room", "base_url": "http://jellyfin:8096", "token": "provider-token",
	}, sessionCookie)
	if connectionResponse.StatusCode != http.StatusCreated {
		t.Fatalf("connection status = %d, want %d", connectionResponse.StatusCode, http.StatusCreated)
	}
	var createdConnection connections.Connection
	if err := json.NewDecoder(connectionResponse.Body).Decode(&createdConnection); err != nil {
		t.Fatalf("decode connection: %v", err)
	}
	_ = connectionResponse.Body.Close()
	if len(createdConnection.Accounts) != 2 {
		t.Fatalf("created connection accounts = %d, want 2", len(createdConnection.Accounts))
	}

	personResponse := sendJSON(t, server.Client(), http.MethodPost, server.URL+"/api/v1/people", map[string]string{
		"name": "Alex",
	}, sessionCookie)
	if personResponse.StatusCode != http.StatusCreated {
		t.Fatalf("person status = %d, want %d", personResponse.StatusCode, http.StatusCreated)
	}
	var createdPerson people.Person
	if err := json.NewDecoder(personResponse.Body).Decode(&createdPerson); err != nil {
		t.Fatalf("decode person: %v", err)
	}
	_ = personResponse.Body.Close()

	mappingResponse := sendJSON(
		t,
		server.Client(),
		http.MethodPost,
		server.URL+"/api/v1/people/"+createdPerson.ID+"/mappings",
		map[string]string{"remote_account_id": createdConnection.Accounts[0].ID},
		sessionCookie,
	)
	if mappingResponse.StatusCode != http.StatusCreated {
		t.Fatalf("mapping status = %d, want %d", mappingResponse.StatusCode, http.StatusCreated)
	}
	_ = mappingResponse.Body.Close()

	peopleResponse := sendJSON(t, server.Client(), http.MethodGet, server.URL+"/api/v1/people", nil, sessionCookie)
	defer peopleResponse.Body.Close()
	var listed struct {
		People []people.Person `json:"people"`
	}
	if err := json.NewDecoder(peopleResponse.Body).Decode(&listed); err != nil {
		t.Fatalf("decode people: %v", err)
	}
	if len(listed.People) != 1 || len(listed.People[0].Mappings) != 1 {
		t.Fatalf("listed people = %#v", listed.People)
	}
}

func TestPlexHomeCredentialProvisioningFlow(t *testing.T) {
	t.Parallel()
	store, err := storage.Open(context.Background(), "sqlite://"+filepath.Join(t.TempDir(), "seigo.db"))
	if err != nil {
		t.Fatalf("storage.Open() error = %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	secretManager, err := secrets.New(bytes.Repeat([]byte{0x42}, 32))
	if err != nil {
		t.Fatalf("secrets.New() error = %v", err)
	}
	adapter := &plexCredentialFixture{}
	registry := providers.NewTestRegistry(map[providers.Kind]providers.Adapter{providers.Plex: adapter})
	connectionService := connections.NewService(store, registry, secretManager)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := httptest.NewServer(NewServer(Dependencies{
		Auth: auth.NewService(store, time.Hour), Connections: connectionService, Store: store,
	}, logger, false))
	t.Cleanup(server.Close)

	setupResponse := sendJSON(t, server.Client(), http.MethodPost, server.URL+"/api/v1/setup", map[string]string{
		"username": "operator", "password": "correct horse battery staple",
	}, nil)
	sessionCookie := setupResponse.Cookies()[0]
	_ = setupResponse.Body.Close()
	connectionResponse := sendJSON(t, server.Client(), http.MethodPost, server.URL+"/api/v1/connections", map[string]string{
		"kind": "plex", "name": "Plex", "base_url": "http://plex:32400", "token": "admin-token",
	}, sessionCookie)
	var created connections.Connection
	if err := json.NewDecoder(connectionResponse.Body).Decode(&created); err != nil {
		t.Fatalf("decode connection: %v", err)
	}
	_ = connectionResponse.Body.Close()
	if len(created.Accounts) != 1 || created.Accounts[0].CredentialState != providers.CredentialRequiresPIN {
		t.Fatalf("created accounts = %#v", created.Accounts)
	}

	accountID := created.Accounts[0].ID
	credentialResponse := sendJSON(t, server.Client(), http.MethodPost, server.URL+"/api/v1/remote-accounts/"+accountID+"/credential", map[string]string{
		"pin": "1234",
	}, sessionCookie)
	defer credentialResponse.Body.Close()
	if credentialResponse.StatusCode != http.StatusOK {
		t.Fatalf("credential status = %d, want %d", credentialResponse.StatusCode, http.StatusOK)
	}
	var account connections.RemoteAccount
	if err := json.NewDecoder(credentialResponse.Body).Decode(&account); err != nil {
		t.Fatalf("decode account: %v", err)
	}
	if account.CredentialState != providers.CredentialAccount || adapter.pin != "1234" {
		t.Fatalf("provisioned account = %#v, PIN = %q", account, adapter.pin)
	}
	_, _, endpoint, err := connectionService.InventoryAccess(context.Background(), account.ID)
	if err != nil || endpoint.Token != "account-token" {
		t.Fatalf("InventoryAccess() endpoint = %#v, %v", endpoint, err)
	}
}

func TestAutomationSettingsAndWebhookFlow(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	store, err := storage.Open(ctx, "sqlite://"+filepath.Join(t.TempDir(), "seigo.db"))
	if err != nil {
		t.Fatalf("storage.Open() error = %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	secretManager, err := secrets.New(bytes.Repeat([]byte{0x42}, 32))
	if err != nil {
		t.Fatalf("secrets.New() error = %v", err)
	}
	registry := providers.NewTestRegistry(map[providers.Kind]providers.Adapter{providers.Jellyfin: fixtureAdapter{}})
	connectionService := connections.NewService(store, registry, secretManager)
	reconciler := &automationReconciler{calls: make(chan struct{}, 4)}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	automationService := automation.NewService(store, reconciler, connectionService, secretManager, logger)
	if err := automationService.Start(ctx); err != nil {
		t.Fatalf("automation.Start() error = %v", err)
	}
	server := httptest.NewServer(NewServer(Dependencies{
		Auth: auth.NewService(store, time.Hour), Connections: connectionService, Automation: automationService, Store: store,
	}, logger, false))
	t.Cleanup(server.Close)

	setupResponse := sendJSON(t, server.Client(), http.MethodPost, server.URL+"/api/v1/setup", map[string]string{
		"username": "operator", "password": "correct horse battery staple",
	}, nil)
	sessionCookie := setupResponse.Cookies()[0]
	_ = setupResponse.Body.Close()
	connectionResponse := sendJSON(t, server.Client(), http.MethodPost, server.URL+"/api/v1/connections", map[string]string{
		"kind": "jellyfin", "name": "Living Room", "base_url": "http://jellyfin:8096", "token": "provider-token",
	}, sessionCookie)
	var connection connections.Connection
	if err := json.NewDecoder(connectionResponse.Body).Decode(&connection); err != nil {
		t.Fatalf("decode connection: %v", err)
	}
	_ = connectionResponse.Body.Close()

	invalidSettings := sendJSON(t, server.Client(), http.MethodPut, server.URL+"/api/v1/automation/settings", map[string]int64{
		"poll_interval_seconds": 10, "reconcile_interval_seconds": 900,
	}, sessionCookie)
	if invalidSettings.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("invalid settings status = %d", invalidSettings.StatusCode)
	}
	_ = invalidSettings.Body.Close()
	validSettings := sendJSON(t, server.Client(), http.MethodPut, server.URL+"/api/v1/automation/settings", map[string]int64{
		"poll_interval_seconds": 30, "reconcile_interval_seconds": 900,
	}, sessionCookie)
	if validSettings.StatusCode != http.StatusOK {
		t.Fatalf("valid settings status = %d", validSettings.StatusCode)
	}
	_ = validSettings.Body.Close()

	webhookResponse := sendJSON(t, server.Client(), http.MethodPost, server.URL+"/api/v1/connections/"+connection.ID+"/webhook", map[string]bool{
		"rotate": false,
	}, sessionCookie)
	if webhookResponse.StatusCode != http.StatusOK {
		t.Fatalf("webhook configuration status = %d", webhookResponse.StatusCode)
	}
	var webhook automation.Webhook
	if err := json.NewDecoder(webhookResponse.Body).Decode(&webhook); err != nil {
		t.Fatalf("decode webhook: %v", err)
	}
	_ = webhookResponse.Body.Close()

	unauthorized := sendJSON(t, server.Client(), http.MethodPost, server.URL+"/api/v1/webhooks/"+connection.ID+"/wrong", map[string]string{"event": "play"}, nil)
	if unauthorized.StatusCode != http.StatusUnauthorized {
		t.Fatalf("invalid webhook status = %d", unauthorized.StatusCode)
	}
	_ = unauthorized.Body.Close()
	accepted := sendJSON(t, server.Client(), http.MethodPost, server.URL+webhook.Path, map[string]string{"event": "play"}, nil)
	if accepted.StatusCode != http.StatusAccepted {
		t.Fatalf("valid webhook status = %d", accepted.StatusCode)
	}
	_ = accepted.Body.Close()
	select {
	case <-reconciler.calls:
	case <-time.After(2 * time.Second):
		t.Fatal("webhook reconciliation did not start")
	}

	deadline := time.Now().Add(2 * time.Second)
	for {
		viewResponse := sendJSON(t, server.Client(), http.MethodGet, server.URL+"/api/v1/automation", nil, sessionCookie)
		var view automation.View
		decodeErr := json.NewDecoder(viewResponse.Body).Decode(&view)
		_ = viewResponse.Body.Close()
		if decodeErr == nil && len(view.Runs) == 1 && view.Runs[0].State == "completed" {
			if view.Runs[0].Trigger != automation.TriggerWebhook || view.Settings.PollIntervalSeconds != 30 {
				t.Fatalf("automation view = %#v", view)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("automation run was not persisted: %#v, %v", view, decodeErr)
		}
		time.Sleep(10 * time.Millisecond)
	}
	overviewResponse := sendJSON(t, server.Client(), http.MethodGet, server.URL+"/api/v1/overview", nil, sessionCookie)
	var overview struct {
		Connections []connections.Connection `json:"connections"`
		Activity    []activityItem           `json:"activity"`
	}
	if err := json.NewDecoder(overviewResponse.Body).Decode(&overview); err != nil {
		t.Fatalf("decode overview: %v", err)
	}
	_ = overviewResponse.Body.Close()
	if len(overview.Connections) != 1 || len(overview.Activity) != 1 || overview.Activity[0].Kind != "run" {
		t.Fatalf("overview operational data = %#v", overview)
	}
}

type fixtureAdapter struct{}

func (fixtureAdapter) Inspect(context.Context, providers.Endpoint) (providers.ServerInfo, error) {
	return providers.ServerInfo{ID: "server-1", Name: "Living Room", Version: "1.2.3"}, nil
}

func (fixtureAdapter) DiscoverAccounts(context.Context, providers.Endpoint, providers.ServerInfo) ([]providers.RemoteAccount, error) {
	return []providers.RemoteAccount{
		{RemoteID: "user-1", Name: "Alex", CredentialState: providers.CredentialConnection},
		{RemoteID: "user-2", Name: "Sam", CredentialState: providers.CredentialConnection},
	}, nil
}

func (fixtureAdapter) DiscoverLibraries(context.Context, providers.Endpoint) ([]providers.Library, error) {
	return []providers.Library{{RemoteID: "library-1", Name: "Films", CollectionType: "movies", Supported: true}}, nil
}

type plexCredentialFixture struct {
	fixtureAdapter
	pin string
}

type automationReconciler struct {
	calls chan struct{}
}

func (fixture *automationReconciler) Reconcile(context.Context) (syncdomain.ReconcileReport, error) {
	fixture.calls <- struct{}{}
	return syncdomain.ReconcileReport{Observed: 2, Writes: 1}, nil
}

func (*plexCredentialFixture) DiscoverAccounts(context.Context, providers.Endpoint, providers.ServerInfo) ([]providers.RemoteAccount, error) {
	return []providers.RemoteAccount{{RemoteID: "home-user", Name: "Sam", CredentialState: providers.CredentialRequiresPIN}}, nil
}

func (fixture *plexCredentialFixture) ProvisionAccountCredential(_ context.Context, request providers.AccountCredentialRequest) (string, error) {
	fixture.pin = request.PIN
	return "account-token", nil
}

func sendJSON(
	t *testing.T,
	client *http.Client,
	method string,
	url string,
	payload any,
	cookie *http.Cookie,
) *http.Response {
	t.Helper()

	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("json.Marshal() error = %v", err)
		}
		body = bytes.NewReader(encoded)
	}
	request, err := http.NewRequest(method, url, body)
	if err != nil {
		t.Fatalf("http.NewRequest() error = %v", err)
	}
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		request.AddCookie(cookie)
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("client.Do() error = %v", err)
	}
	return response
}
