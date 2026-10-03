package httpapi

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/nuxencs/seigo/internal/auth"
	"github.com/nuxencs/seigo/internal/automation"
	"github.com/nuxencs/seigo/internal/connections"
	"github.com/nuxencs/seigo/internal/inventory"
	"github.com/nuxencs/seigo/internal/people"
	"github.com/nuxencs/seigo/internal/providers"
	"github.com/nuxencs/seigo/internal/secrets"
	"github.com/nuxencs/seigo/internal/storage"
	syncdomain "github.com/nuxencs/seigo/internal/sync"
	"github.com/rs/zerolog"
)

func TestCompressesStaticAssets(t *testing.T) {
	t.Parallel()

	store, err := storage.Open(context.Background(), "sqlite://"+filepath.Join(t.TempDir(), "seigo.db"))
	if err != nil {
		t.Fatalf("storage.Open() error = %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	server := httptest.NewServer(NewServer(Dependencies{Auth: auth.NewService(store, time.Hour), Store: store}, zerolog.Nop(), false))
	t.Cleanup(server.Close)

	request, err := http.NewRequest(http.MethodGet, server.URL+"/", nil)
	if err != nil {
		t.Fatalf("http.NewRequest() error = %v", err)
	}
	request.Header.Set("Accept-Encoding", "gzip")
	response, err := server.Client().Do(request)
	if err != nil {
		t.Fatalf("GET / error = %v", err)
	}
	defer response.Body.Close()
	if response.Header.Get("Content-Encoding") != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", response.Header.Get("Content-Encoding"))
	}
	compressed, err := gzip.NewReader(response.Body)
	if err != nil {
		t.Fatalf("gzip.NewReader() error = %v", err)
	}
	defer compressed.Close()
	payload, err := io.ReadAll(compressed)
	if err != nil || !bytes.Contains(payload, []byte("<div id=\"root\"></div>")) {
		t.Fatalf("compressed index payload = %q, %v", payload, err)
	}
}

func TestClientDisconnectDoesNotEscapeRecovery(t *testing.T) {
	t.Parallel()

	logger := zerolog.Nop()
	server := &Server{logger: logger}
	handler := server.recoverPanic(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writeJSON(writer, http.StatusOK, map[string]string{"status": "ok"})
	}))
	writer := &failingResponseWriter{header: make(http.Header), writeErr: syscall.EPIPE}

	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("client disconnect escaped recovery: %v", recovered)
		}
	}()
	handler.ServeHTTP(writer, httptest.NewRequest(http.MethodGet, "/api/v1/overview", nil))
}

func TestOverviewCountsSuggestedAndConflictingMatches(t *testing.T) {
	t.Parallel()

	store, err := storage.Open(context.Background(), "sqlite://"+filepath.Join(t.TempDir(), "seigo.db"))
	if err != nil {
		t.Fatalf("storage.Open() error = %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	now := time.Unix(1_700_000_000, 0).UTC()
	connection := connections.Connection{
		ID: "connection-1", Kind: providers.Jellyfin, Name: "Jellyfin", BaseURL: "http://jellyfin:8096",
		ServerID: "server-1", ServerName: "Jellyfin", Status: "available", EncryptedToken: []byte("sealed"),
		LastCheckedAt: now, CreatedAt: now, UpdatedAt: now,
		Accounts: []connections.RemoteAccount{{
			ID: "account-1", ConnectionID: "connection-1", RemoteID: "user-1", Name: "Alex",
			CredentialState: providers.CredentialConnection, LastSeenAt: now,
		}},
		Libraries: []connections.Library{{
			ID: "library-1", ConnectionID: "connection-1", RemoteID: "library-1", Name: "Films",
			CollectionType: "movies", Supported: true, Enabled: true,
		}},
	}
	if err := store.SaveConnectionSnapshot(context.Background(), connection); err != nil {
		t.Fatalf("SaveConnectionSnapshot() error = %v", err)
	}
	person := people.Person{ID: "person-1", Name: "Alex", CreatedAt: now, UpdatedAt: now, Mappings: []people.Mapping{}}
	if err := store.CreatePerson(context.Background(), person); err != nil {
		t.Fatalf("CreatePerson() error = %v", err)
	}
	items := make([]inventory.AccountItem, 4)
	for index := range items {
		items[index] = inventory.AccountItem{
			ID: fmt.Sprintf("source-%d", index+1), PersonID: person.ID, RemoteAccountID: "account-1",
			LibraryID: "library-1", ConnectionID: connection.ID, ProviderKind: providers.Jellyfin,
			RemoteID: fmt.Sprintf("movie-%d", index+1), MediaType: providers.MediaMovie,
			Title: fmt.Sprintf("Movie %d", index+1), NormalizedTitle: fmt.Sprintf("movie %d", index+1), ScannedAt: now,
		}
	}
	if err := store.ReplaceInventory(context.Background(), "account-1", "library-1", items); err != nil {
		t.Fatalf("ReplaceInventory() error = %v", err)
	}
	if err := store.ReplaceMatchResults(context.Background(), inventory.MatchResult{Candidates: []inventory.Candidate{
		{ID: "conflict-1", LeftID: "source-1", RightID: "source-2", Status: inventory.MatchConflict},
		{ID: "suggestion-1", LeftID: "source-3", RightID: "source-4", Status: inventory.MatchSuggested},
	}}); err != nil {
		t.Fatalf("ReplaceMatchResults() error = %v", err)
	}

	server := &Server{inventory: inventory.NewService(store, nil, nil, nil, zerolog.Nop()), store: store, startedAt: now, logger: zerolog.Nop()}
	writer := httptest.NewRecorder()
	server.overview(writer, httptest.NewRequest(http.MethodGet, "/api/v1/overview", nil))
	var overview struct {
		Counts struct {
			Blocked int `json:"blocked"`
		} `json:"counts"`
	}
	if err := json.Unmarshal(writer.Body.Bytes(), &overview); err != nil {
		t.Fatalf("decode overview: %v", err)
	}
	if overview.Counts.Blocked != 2 {
		t.Fatalf("overview blocked count = %d, want 2", overview.Counts.Blocked)
	}
}

func TestCanceledRequestDoesNotLogOrWriteAnError(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer
	server := &Server{logger: zerolog.New(&logs)}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/events", nil).WithContext(ctx)
	writer := &failingResponseWriter{header: make(http.Header)}

	server.internalError(writer, request, context.Canceled)

	if writer.status != 0 || logs.Len() != 0 {
		t.Fatalf("canceled request wrote status %d and logs %q", writer.status, logs.String())
	}
}

func TestRequestLoggingUsesLevelsAndRedactsWebhookSecrets(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer
	server := &Server{logger: zerolog.New(&logs).Level(zerolog.InfoLevel)}
	handler := middleware.RequestID(server.logRequests(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/ok" {
			writer.WriteHeader(http.StatusNoContent)
			return
		}
		writeProblem(writer, http.StatusUnauthorized, "invalid_webhook", "Invalid webhook.")
	})))

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/ok", nil))
	if logs.Len() != 0 {
		t.Fatalf("successful info-level request log = %q, want none", logs.String())
	}

	const secret = "do-not-log-this-secret"
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/connection-1/"+secret, nil))
	if strings.Contains(logs.String(), secret) {
		t.Fatalf("request log exposed webhook secret: %q", logs.String())
	}
	var event map[string]any
	if err := json.Unmarshal(logs.Bytes(), &event); err != nil {
		t.Fatalf("decode request log: %v", err)
	}
	if event["level"] != "warn" || event["path"] != "/api/v1/webhooks/connection-1/[redacted]" || event["request_id"] == "" {
		t.Fatalf("request log = %#v", event)
	}
}

type failingResponseWriter struct {
	header   http.Header
	status   int
	writeErr error
}

func (writer *failingResponseWriter) Header() http.Header {
	return writer.header
}

func (writer *failingResponseWriter) WriteHeader(status int) {
	writer.status = status
}

func (writer *failingResponseWriter) Write(payload []byte) (int, error) {
	if writer.writeErr != nil {
		return 0, writer.writeErr
	}
	return len(payload), nil
}

func TestOperatorSetupSessionAndLogout(t *testing.T) {
	t.Parallel()

	store, err := storage.Open(context.Background(), "sqlite://"+filepath.Join(t.TempDir(), "seigo.db"))
	if err != nil {
		t.Fatalf("storage.Open() error = %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	logger := zerolog.Nop()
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

	eventsResponse := sendJSON(t, client, http.MethodGet, server.URL+"/api/v1/events", nil, sessionCookie)
	if eventsResponse.StatusCode != http.StatusOK {
		t.Fatalf("events status = %d, want %d", eventsResponse.StatusCode, http.StatusOK)
	}
	_ = eventsResponse.Body.Close()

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

	logger := zerolog.Nop()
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
	logger := zerolog.Nop()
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
	if err := json.UnmarshalRead(connectionResponse.Body, &createdConnection); err != nil {
		t.Fatalf("decode connection: %v", err)
	}
	_ = connectionResponse.Body.Close()
	if len(createdConnection.Accounts) != 2 {
		t.Fatalf("created connection accounts = %d, want 2", len(createdConnection.Accounts))
	}

	updateResponse := sendJSON(t, server.Client(), http.MethodPut, server.URL+"/api/v1/connections/"+createdConnection.ID, map[string]string{
		"name": "Main Jellyfin", "base_url": "http://jellyfin-new:8096", "token": "", "storage_group": "Primary media",
	}, sessionCookie)
	if updateResponse.StatusCode != http.StatusOK {
		t.Fatalf("update connection status = %d, want %d", updateResponse.StatusCode, http.StatusOK)
	}
	var updatedConnection connections.Connection
	if err := json.UnmarshalRead(updateResponse.Body, &updatedConnection); err != nil {
		t.Fatalf("decode updated connection: %v", err)
	}
	_ = updateResponse.Body.Close()
	if updatedConnection.Name != "Main Jellyfin" || updatedConnection.BaseURL != "http://jellyfin-new:8096" || updatedConnection.StorageGroup != "Primary media" {
		t.Fatalf("updated connection = %#v", updatedConnection)
	}

	libraryResponse := sendJSON(t, server.Client(), http.MethodPut, server.URL+"/api/v1/connections/"+createdConnection.ID+"/libraries/"+createdConnection.Libraries[0].ID, map[string]bool{
		"enabled": false,
	}, sessionCookie)
	if libraryResponse.StatusCode != http.StatusOK {
		t.Fatalf("update library status = %d, want %d", libraryResponse.StatusCode, http.StatusOK)
	}
	var libraryConnection connections.Connection
	if err := json.UnmarshalRead(libraryResponse.Body, &libraryConnection); err != nil {
		t.Fatalf("decode library connection: %v", err)
	}
	_ = libraryResponse.Body.Close()
	if libraryConnection.Libraries[0].Enabled {
		t.Fatalf("updated library = %#v", libraryConnection.Libraries[0])
	}

	personResponse := sendJSON(t, server.Client(), http.MethodPost, server.URL+"/api/v1/people", map[string]string{
		"name": "Alex",
	}, sessionCookie)
	if personResponse.StatusCode != http.StatusCreated {
		t.Fatalf("person status = %d, want %d", personResponse.StatusCode, http.StatusCreated)
	}
	var createdPerson people.Person
	if err := json.UnmarshalRead(personResponse.Body, &createdPerson); err != nil {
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
	if err := json.UnmarshalRead(peopleResponse.Body, &listed); err != nil {
		t.Fatalf("decode people: %v", err)
	}
	if len(listed.People) != 1 || len(listed.People[0].Mappings) != 1 {
		t.Fatalf("listed people = %#v", listed.People)
	}
}

func TestDeletePersonRejectsActiveInventoryScan(t *testing.T) {
	ctx := context.Background()
	store, err := storage.Open(ctx, "sqlite://"+filepath.Join(t.TempDir(), "seigo.db"))
	if err != nil {
		t.Fatalf("storage.Open() error = %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	secretManager, err := secrets.New(bytes.Repeat([]byte{0x42}, 32))
	if err != nil {
		t.Fatalf("secrets.New() error = %v", err)
	}
	adapter := &blockingInventoryFixture{started: make(chan struct{}, 1), release: make(chan struct{})}
	registry := providers.NewTestRegistry(map[providers.Kind]providers.Adapter{providers.Jellyfin: adapter})
	connectionService := connections.NewService(store, registry, secretManager)
	peopleService := people.NewService(store)
	inventoryService := inventory.NewService(store, connectionService, peopleService, registry, zerolog.Nop())
	connection, err := connectionService.Create(ctx, connections.CreateInput{
		Kind: providers.Jellyfin, Name: "Living Room", BaseURL: "http://jellyfin:8096", Token: "provider-token",
	})
	if err != nil {
		t.Fatalf("connections.Create() error = %v", err)
	}
	person, err := peopleService.Create(ctx, "Alex")
	if err != nil {
		t.Fatalf("people.Create() error = %v", err)
	}
	if _, err := peopleService.MapAccount(ctx, person.ID, connection.Accounts[0].ID); err != nil {
		t.Fatalf("people.MapAccount() error = %v", err)
	}
	if _, err := inventoryService.StartScan(ctx); err != nil {
		t.Fatalf("inventory.StartScan() error = %v", err)
	}
	select {
	case <-adapter.started:
	case <-time.After(time.Second):
		t.Fatal("inventory scan did not start")
	}
	releaseScan := func() {
		select {
		case <-adapter.release:
		default:
			close(adapter.release)
		}
	}
	t.Cleanup(releaseScan)

	logger := zerolog.Nop()
	server := httptest.NewServer(NewServer(Dependencies{
		Auth: auth.NewService(store, time.Hour), Connections: connectionService, People: peopleService,
		Inventory: inventoryService, Store: store,
	}, logger, false))
	t.Cleanup(server.Close)
	setupResponse := sendJSON(t, server.Client(), http.MethodPost, server.URL+"/api/v1/setup", map[string]string{
		"username": "operator", "password": "correct horse battery staple",
	}, nil)
	sessionCookie := setupResponse.Cookies()[0]
	_ = setupResponse.Body.Close()

	startedAt := time.Now()
	response := sendJSON(t, server.Client(), http.MethodDelete, server.URL+"/api/v1/people/"+person.ID, nil, sessionCookie)
	defer response.Body.Close()
	if response.StatusCode != http.StatusConflict {
		t.Fatalf("delete during scan status = %d, want %d", response.StatusCode, http.StatusConflict)
	}
	if elapsed := time.Since(startedAt); elapsed > 500*time.Millisecond {
		t.Fatalf("delete during scan took %v, want a prompt response", elapsed)
	}
	listed, err := peopleService.List(ctx)
	if err != nil || len(listed) != 1 {
		t.Fatalf("people.List() after rejected delete = %#v, %v", listed, err)
	}
	releaseScan()
	deadline := time.Now().Add(time.Second)
	for inventoryService.Status().State == "running" {
		if time.Now().After(deadline) {
			t.Fatal("inventory scan did not stop")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestDeletePersonRejectsActiveSynchronization(t *testing.T) {
	ctx := context.Background()
	store, err := storage.Open(ctx, "sqlite://"+filepath.Join(t.TempDir(), "seigo.db"))
	if err != nil {
		t.Fatalf("storage.Open() error = %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	secretManager, err := secrets.New(bytes.Repeat([]byte{0x42}, 32))
	if err != nil {
		t.Fatalf("secrets.New() error = %v", err)
	}
	adapter := &blockingPlaybackFixture{started: make(chan struct{}, 1), release: make(chan struct{})}
	registry := providers.NewTestRegistry(map[providers.Kind]providers.Adapter{providers.Jellyfin: adapter})
	connectionService := connections.NewService(store, registry, secretManager)
	peopleService := people.NewService(store)
	inventoryService := inventory.NewService(store, connectionService, peopleService, registry, zerolog.Nop())
	syncService := syncdomain.NewService(store, inventoryService, connectionService, peopleService, registry, zerolog.Nop())
	connection, err := connectionService.Create(ctx, connections.CreateInput{
		Kind: providers.Jellyfin, Name: "Living Room", BaseURL: "http://jellyfin:8096", Token: "provider-token",
	})
	if err != nil {
		t.Fatalf("connections.Create() error = %v", err)
	}
	person, err := peopleService.Create(ctx, "Alex")
	if err != nil {
		t.Fatalf("people.Create() error = %v", err)
	}
	if _, err := peopleService.MapAccount(ctx, person.ID, connection.Accounts[0].ID); err != nil {
		t.Fatalf("people.MapAccount() error = %v", err)
	}

	// A webhook reconcile holds the sync operation lock without marking an inventory scan as running.
	reconciled := make(chan error, 1)
	go func() {
		_, err := syncService.ReconcileWebhook(ctx, syncdomain.PlaybackRefreshHint{
			ConnectionID: connection.ID, AccountRemoteID: "user-1", RemoteItemID: "arrival",
		})
		reconciled <- err
	}()
	select {
	case <-adapter.started:
	case <-time.After(time.Second):
		t.Fatal("webhook synchronization did not start")
	}
	releaseSync := func() {
		select {
		case <-adapter.release:
		default:
			close(adapter.release)
		}
	}
	t.Cleanup(releaseSync)

	server := httptest.NewServer(NewServer(Dependencies{
		Auth: auth.NewService(store, time.Hour), Connections: connectionService, People: peopleService,
		Inventory: inventoryService, Sync: syncService, Store: store,
	}, zerolog.Nop(), false))
	t.Cleanup(server.Close)
	setupResponse := sendJSON(t, server.Client(), http.MethodPost, server.URL+"/api/v1/setup", map[string]string{
		"username": "operator", "password": "correct horse battery staple",
	}, nil)
	sessionCookie := setupResponse.Cookies()[0]
	_ = setupResponse.Body.Close()

	startedAt := time.Now()
	response := sendJSON(t, server.Client(), http.MethodDelete, server.URL+"/api/v1/people/"+person.ID, nil, sessionCookie)
	var problem struct {
		Code string `json:"code"`
	}
	decodeErr := json.UnmarshalRead(response.Body, &problem)
	_ = response.Body.Close()
	if response.StatusCode != http.StatusConflict || decodeErr != nil || problem.Code != "sync_in_progress" {
		t.Fatalf("delete during sync = %d %q (%v), want %d sync_in_progress", response.StatusCode, problem.Code, decodeErr, http.StatusConflict)
	}
	if elapsed := time.Since(startedAt); elapsed > 500*time.Millisecond {
		t.Fatalf("delete during sync took %v, want a prompt response", elapsed)
	}
	listed, err := peopleService.List(ctx)
	if err != nil || len(listed) != 1 {
		t.Fatalf("people.List() after rejected delete = %#v, %v", listed, err)
	}

	releaseSync()
	select {
	case <-reconciled:
	case <-time.After(time.Second):
		t.Fatal("webhook synchronization did not finish")
	}
	response = sendJSON(t, server.Client(), http.MethodDelete, server.URL+"/api/v1/people/"+person.ID, nil, sessionCookie)
	_ = response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("delete after sync status = %d, want %d", response.StatusCode, http.StatusNoContent)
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
	logger := zerolog.Nop()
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
	if err := json.UnmarshalRead(connectionResponse.Body, &created); err != nil {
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
	if err := json.UnmarshalRead(credentialResponse.Body, &account); err != nil {
		t.Fatalf("decode account: %v", err)
	}
	if account.CredentialState != providers.CredentialAccount || adapter.pin != "1234" {
		t.Fatalf("provisioned account = %#v, PIN = %q", account, adapter.pin)
	}
	reprovisionResponse := sendJSON(t, server.Client(), http.MethodPost, server.URL+"/api/v1/remote-accounts/"+accountID+"/credential", map[string]string{
		"pin": "4321",
	}, sessionCookie)
	defer reprovisionResponse.Body.Close()
	if reprovisionResponse.StatusCode != http.StatusOK || adapter.pin != "4321" {
		t.Fatalf("updated credential status = %d, PIN = %q", reprovisionResponse.StatusCode, adapter.pin)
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
	logger := zerolog.Nop()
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
	if err := json.UnmarshalRead(connectionResponse.Body, &connection); err != nil {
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
		"poll_interval_seconds": 1800, "reconcile_interval_seconds": 900,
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
	if err := json.UnmarshalRead(webhookResponse.Body, &webhook); err != nil {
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
		decodeErr := json.UnmarshalRead(viewResponse.Body, &view)
		_ = viewResponse.Body.Close()
		if decodeErr == nil && len(view.Runs) >= 2 {
			webhookCompleted := false
			for _, run := range view.Runs {
				if run.Trigger == automation.TriggerWebhook && run.State == "completed" {
					webhookCompleted = true
				}
			}
			if webhookCompleted {
				if view.Settings.PollIntervalSeconds != 1800 {
					t.Fatalf("automation view = %#v", view)
				}
				break
			}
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
	if err := json.UnmarshalRead(overviewResponse.Body, &overview); err != nil {
		t.Fatalf("decode overview: %v", err)
	}
	_ = overviewResponse.Body.Close()
	if len(overview.Connections) != 1 || len(overview.Activity) < 2 || overview.Activity[0].Kind != "run" {
		t.Fatalf("overview operational data = %#v", overview)
	}
}

type fixtureAdapter struct{}

type blockingInventoryFixture struct {
	fixtureAdapter
	started chan struct{}
	release chan struct{}
}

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

func (fixture *blockingInventoryFixture) ReadInventory(ctx context.Context, _ providers.InventoryRequest) ([]providers.InventoryItem, error) {
	fixture.started <- struct{}{}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-fixture.release:
		return []providers.InventoryItem{{RemoteID: "arrival", Type: providers.MediaMovie, Title: "Arrival"}}, nil
	}
}

type blockingPlaybackFixture struct {
	fixtureAdapter
	started chan struct{}
	release chan struct{}
}

func (fixture *blockingPlaybackFixture) ReadPlayback(ctx context.Context, _ providers.PlaybackReadRequest) (providers.Playback, bool, error) {
	fixture.started <- struct{}{}
	select {
	case <-ctx.Done():
		return providers.Playback{}, false, ctx.Err()
	case <-fixture.release:
		return providers.Playback{}, false, nil
	}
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
