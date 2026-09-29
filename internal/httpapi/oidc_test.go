package httpapi

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nuxencs/seigo/internal/auth"
	"github.com/nuxencs/seigo/internal/secrets"
	"github.com/nuxencs/seigo/internal/storage"
	"github.com/rs/zerolog"
)

// The provider fixture is an external protocol boundary, with real signed tokens.
type testOIDCProvider struct {
	server           *httptest.Server
	key              *rsa.PrivateKey
	mu               sync.Mutex
	codes            map[string]url.Values
	subject          string
	invalidClaim     string
	insecureEndpoint string
}

func newTestOIDCProvider(t *testing.T) *testOIDCProvider {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	provider := &testOIDCProvider{key: key, codes: make(map[string]url.Values), subject: "administrator-id"}
	provider.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		provider.mu.Lock()
		defer provider.mu.Unlock()
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			metadata := map[string]any{"issuer": provider.server.URL, "authorization_endpoint": provider.server.URL + "/authorize", "token_endpoint": provider.server.URL + "/token", "jwks_uri": provider.server.URL + "/keys", "id_token_signing_alg_values_supported": []string{"RS256"}, "response_types_supported": []string{"code"}, "code_challenge_methods_supported": []string{"S256"}}
			if provider.insecureEndpoint != "" {
				metadata[provider.insecureEndpoint] = "http://identity.example.com/insecure"
			}
			writeJSON(w, http.StatusOK, metadata)
		case "/keys":
			writeJSON(w, http.StatusOK, map[string]any{"keys": []any{map[string]string{"kty": "RSA", "alg": "RS256", "use": "sig", "kid": "test", "n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()), "e": "AQAB"}}})
		case "/authorize":
			values := r.URL.Query()
			if values.Get("code_challenge_method") != "S256" || values.Get("nonce") == "" {
				http.Error(w, "missing PKCE or nonce", 400)
				return
			}
			code := rand.Text()
			provider.codes[code] = values
			redirect, _ := url.Parse(values.Get("redirect_uri"))
			redirect.RawQuery = url.Values{"code": {code}, "state": {values.Get("state")}}.Encode()
			http.Redirect(w, r, redirect.String(), http.StatusFound)
		case "/token":
			if err := r.ParseForm(); err != nil {
				http.Error(w, "bad form", 400)
				return
			}
			values, ok := provider.codes[r.Form.Get("code")]
			delete(provider.codes, r.Form.Get("code"))
			challenge := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
			if !ok || base64.RawURLEncoding.EncodeToString(challenge[:]) != values.Get("code_challenge") || r.Form.Get("redirect_uri") != values.Get("redirect_uri") {
				http.Error(w, "bad code exchange", 400)
				return
			}
			clientID, secret, _ := r.BasicAuth()
			if clientID != "seigo" || secret != "test-secret" {
				http.Error(w, "bad client", 401)
				return
			}
			claims := map[string]any{"iss": provider.server.URL, "sub": provider.subject, "aud": "seigo", "exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Unix(), "nonce": values.Get("nonce")}
			switch provider.invalidClaim {
			case "issuer":
				claims["iss"] = "https://other.example"
			case "subject":
				claims["sub"] = "someone-else"
			case "audience":
				claims["aud"] = "another-client"
			case "expiry":
				claims["exp"] = time.Now().Add(-time.Hour).Unix()
			case "nonce":
				claims["nonce"] = "different-transaction"
			case "authorized-party":
				claims["aud"], claims["azp"] = []string{"seigo", "another-client"}, "another-client"
			}
			header, _ := json.Marshal(map[string]string{"alg": "RS256", "kid": "test"})
			body, _ := json.Marshal(claims)
			unsigned := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(body)
			digest := sha256.Sum256([]byte(unsigned))
			signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
			if err != nil {
				http.Error(w, "signing failed", 500)
				return
			}
			if provider.invalidClaim == "signature" {
				signature[0] ^= 1
			}
			writeJSON(w, http.StatusOK, map[string]any{"token_type": "Bearer", "access_token": "unused-access-token", "id_token": unsigned + "." + base64.RawURLEncoding.EncodeToString(signature), "expires_in": 3600})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(provider.server.Close)
	return provider
}

func TestOIDCRejectsUntrustedTokens(t *testing.T) {
	for _, invalidClaim := range []string{"issuer", "subject", "audience", "expiry", "nonce", "authorized-party", "signature"} {
		t.Run(invalidClaim, func(t *testing.T) {
			provider := newTestOIDCProvider(t)
			provider.invalidClaim = invalidClaim
			store, err := storage.Open(t.Context(), "sqlite://"+filepath.Join(t.TempDir(), "seigo.db"))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = store.Close() })
			service := auth.NewService(store, time.Hour)
			server := httptest.NewUnstartedServer(NewServer(Dependencies{Auth: service, Store: store}, zerolog.Nop(), false))
			manager, _ := secrets.New(make([]byte, 32))
			if err := service.Configure(t.Context(), manager, &auth.LoginConfig{OIDC: &auth.OIDCConfig{Name: "Test", IssuerURL: provider.server.URL, ClientID: "seigo", ClientSecret: "test-secret", Subject: "administrator-id", PublicURL: "http://" + server.Listener.Addr().String()}}); err != nil {
				t.Fatal(err)
			}
			server.Start()
			t.Cleanup(server.Close)
			client := server.Client()
			client.Jar, _ = cookiejar.New(nil)
			response, err := client.Get(server.URL + "/api/v1/oidc/start")
			if err != nil {
				t.Fatal(err)
			}
			_ = response.Body.Close()
			if response.Request.URL.Query().Get("oidc_error") != "denied" {
				t.Fatalf("untrusted token was not rejected: %s", response.Request.URL.Path)
			}
			response, err = client.Get(server.URL + "/api/v1/session")
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			if response.StatusCode != http.StatusUnauthorized {
				t.Fatal("untrusted token created a session")
			}
		})
	}
}

func TestOIDCOnlyFirstRunAuthenticatesBoundAdministrator(t *testing.T) {
	provider := newTestOIDCProvider(t)
	store, err := storage.Open(t.Context(), "sqlite://"+filepath.Join(t.TempDir(), "seigo.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	service := auth.NewService(store, time.Hour)
	server := httptest.NewUnstartedServer(NewServer(Dependencies{Auth: service, Store: store}, zerolog.Nop(), false))
	manager, err := secrets.New(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	config := &auth.LoginConfig{PasswordEnabled: false, OIDC: &auth.OIDCConfig{Name: "Test provider", IssuerURL: provider.server.URL, ClientID: "seigo", ClientSecret: "test-secret", Subject: "administrator-id", PublicURL: "http://" + server.Listener.Addr().String()}}
	if err := service.Configure(t.Context(), manager, config); err != nil {
		t.Fatal(err)
	}
	server.Start()
	t.Cleanup(server.Close)
	client := server.Client()
	client.Jar, _ = cookiejar.New(nil)
	response, err := client.Get(server.URL + "/api/v1/oidc/start")
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	response, err = client.Get(server.URL + "/api/v1/session")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("OIDC login status = %d; want authenticated administrator", response.StatusCode)
	}
	setup := sendJSON(t, client, http.MethodPost, server.URL+"/api/v1/setup", map[string]string{"username": "intruder", "password": "correct horse battery staple"}, nil)
	defer setup.Body.Close()
	if setup.StatusCode != http.StatusConflict {
		t.Fatal(fmt.Sprintf("OIDC-only installation exposed local setup: %d", setup.StatusCode))
	}
}

func TestOIDCLinkReplacesIdentityOnlyAfterSuccessfulLogin(t *testing.T) {
	provider := newTestOIDCProvider(t)
	store, err := storage.Open(t.Context(), "sqlite://"+filepath.Join(t.TempDir(), "seigo.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	service := auth.NewService(store, time.Hour)
	manager, _ := secrets.New(make([]byte, 32))
	if err := service.Configure(t.Context(), manager, nil); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(NewServer(Dependencies{Auth: service, Store: store}, zerolog.Nop(), false))
	t.Cleanup(server.Close)
	client := server.Client()
	client.Jar, _ = cookiejar.New(nil)
	setup := sendJSON(t, client, http.MethodPost, server.URL+"/api/v1/setup", map[string]string{"username": "local-admin", "password": "correct horse battery staple"}, nil)
	_ = setup.Body.Close()
	oldSession := setup.Cookies()[0]
	response := sendJSON(t, client, http.MethodPost, server.URL+"/api/v1/authentication/oidc", map[string]string{"name": "Test provider", "issuer_url": provider.server.URL, "client_id": "seigo", "client_secret": "test-secret", "public_url": server.URL}, nil)
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("begin identity binding status = %d", response.StatusCode)
	}
	var start struct {
		URL string `json:"authorization_url"`
	}
	if err := json.UnmarshalRead(response.Body, &start); err != nil {
		t.Fatal(err)
	}
	response, err = client.Get(start.URL)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.Request.URL.Path != "/settings" {
		t.Fatalf("link did not return to Settings: %s", response.Request.URL.Path)
	}
	stale := sendJSON(t, server.Client(), http.MethodGet, server.URL+"/api/v1/session", nil, oldSession)
	_ = stale.Body.Close()
	if stale.StatusCode != http.StatusUnauthorized {
		t.Fatal("binding did not revoke the local session")
	}
	response = sendJSON(t, client, http.MethodPut, server.URL+"/api/v1/authentication/password", map[string]bool{"enabled": false}, nil)
	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("OIDC session could not disable password login: %d", response.StatusCode)
	}
	response = sendJSON(t, client, http.MethodPost, server.URL+"/api/v1/session", map[string]string{"username": "local-admin", "password": "correct horse battery staple"}, nil)
	_ = response.Body.Close()
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatal("disabled password still works")
	}
	response = sendJSON(t, client, http.MethodGet, server.URL+"/api/v1/authentication", nil, nil)
	defer response.Body.Close()
	var view struct {
		Source string `json:"source"`
		OIDC   struct {
			Subject string `json:"subject"`
			Secret  string `json:"client_secret"`
		} `json:"oidc"`
	}
	if err := json.UnmarshalRead(response.Body, &view); err != nil {
		t.Fatal(err)
	}
	if view.Source != "settings" || view.OIDC.Subject != "administrator-id" || view.OIDC.Secret != "" {
		t.Fatal("bound identity missing or secret exposed")
	}
}

func TestOIDCRejectsInsecureDiscoveredEndpoints(t *testing.T) {
	for _, endpoint := range []string{"authorization_endpoint", "token_endpoint", "jwks_uri"} {
		t.Run(endpoint, func(t *testing.T) {
			provider := newTestOIDCProvider(t)
			provider.insecureEndpoint = endpoint
			store, err := storage.Open(t.Context(), "sqlite://"+filepath.Join(t.TempDir(), "seigo.db"))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = store.Close() })
			service := auth.NewService(store, time.Hour)
			manager, _ := secrets.New(make([]byte, 32))
			if err := service.Configure(t.Context(), manager, &auth.LoginConfig{OIDC: &auth.OIDCConfig{Name: "Test", IssuerURL: provider.server.URL, ClientID: "seigo", ClientSecret: "test-secret", Subject: "administrator-id", PublicURL: "http://127.0.0.1:7346"}}); err != nil {
				t.Fatal(err)
			}
			server := httptest.NewServer(NewServer(Dependencies{Auth: service, Store: store}, zerolog.Nop(), false))
			t.Cleanup(server.Close)
			client := server.Client()
			client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
			response, err := client.Get(server.URL + "/api/v1/oidc/start")
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			if response.Header.Get("Location") != "/settings?oidc_error=unavailable" {
				t.Fatal("insecure discovery endpoints accepted")
			}
		})
	}
}

type oidcApplication struct {
	server  *httptest.Server
	client  *http.Client
	service *auth.Service
	store   *storage.Store
	manager *secrets.Manager
	config  auth.LoginConfig
}

func newOIDCApplication(t *testing.T, provider *testOIDCProvider, environment bool) oidcApplication {
	t.Helper()
	store, err := storage.Open(t.Context(), "sqlite://"+filepath.Join(t.TempDir(), "seigo.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	service := auth.NewService(store, time.Hour)
	manager, err := secrets.New(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewUnstartedServer(NewServer(Dependencies{Auth: service, Store: store}, zerolog.Nop(), false))
	config := auth.LoginConfig{OIDC: &auth.OIDCConfig{Name: "Test provider", IssuerURL: provider.server.URL, ClientID: "seigo", ClientSecret: "test-secret", Subject: provider.subject, PublicURL: "http://" + server.Listener.Addr().String()}}
	var effective *auth.LoginConfig
	if environment {
		effective = &config
	}
	if err := service.Configure(t.Context(), manager, effective); err != nil {
		t.Fatal(err)
	}
	server.Start()
	t.Cleanup(server.Close)
	client := server.Client()
	client.Jar, _ = cookiejar.New(nil)
	return oidcApplication{server: server, client: client, service: service, store: store, manager: manager, config: config}
}

func (app oidcApplication) request(t *testing.T, method, path string, body any) *http.Response {
	t.Helper()
	return sendJSON(t, app.client, method, app.server.URL+path, body, nil)
}

func (app oidcApplication) start(t *testing.T) (string, *http.Cookie) {
	t.Helper()
	app.client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response := app.request(t, http.MethodGet, "/api/v1/oidc/start", nil)
	defer response.Body.Close()
	if response.StatusCode != http.StatusSeeOther || len(response.Cookies()) != 1 {
		t.Fatal("login did not start")
	}
	cookie := response.Cookies()[0]
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode || cookie.Path != auth.OIDCCallbackPath {
		t.Fatal("transaction cookie protection missing")
	}
	response, err := app.client.Get(response.Header.Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	return response.Header.Get("Location"), cookie
}

func TestOIDCCallbackIsBoundToBrowserAndSingleUse(t *testing.T) {
	app := newOIDCApplication(t, newTestOIDCProvider(t), true)
	callback, cookie := app.start(t)
	outsider := &http.Client{CheckRedirect: app.client.CheckRedirect}
	response, err := outsider.Get(callback)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.Header.Get("Location") != "/settings?oidc_error=expired" {
		t.Fatal("callback without browser cookie accepted")
	}
	response, err = app.client.Get(callback)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.Header.Get("Location") != "/" {
		t.Fatal("legitimate callback failed after wrong browser")
	}
	response = sendJSON(t, outsider, http.MethodGet, callback, nil, cookie)
	_ = response.Body.Close()
	if response.Header.Get("Location") != "/settings?oidc_error=expired" {
		t.Fatal("callback replay accepted")
	}
	response = app.request(t, http.MethodGet, "/api/v1/session", nil)
	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatal("login did not create a session")
	}
}

func TestOIDCProviderOutagePreservesSessionAndPolicy(t *testing.T) {
	provider := newTestOIDCProvider(t)
	app := newOIDCApplication(t, provider, true)
	response := app.request(t, http.MethodGet, "/api/v1/oidc/start", nil)
	_ = response.Body.Close()
	provider.server.Close()
	response = app.request(t, http.MethodGet, "/api/v1/oidc/start", nil)
	_ = response.Body.Close()
	if response.Request.URL.Query().Get("oidc_error") != "unavailable" {
		t.Fatal("provider outage did not show retryable error")
	}
	response = app.request(t, http.MethodGet, "/api/v1/session", nil)
	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatal("provider outage ended existing session")
	}
	if app.service.LoginMethods().PasswordEnabled {
		t.Fatal("provider outage enabled password login")
	}
}

func TestOIDCEnvironmentOverridesAndRestoresSavedConfiguration(t *testing.T) {
	provider := newTestOIDCProvider(t)
	app := newOIDCApplication(t, provider, false)
	response := app.request(t, http.MethodPost, "/api/v1/setup", map[string]string{"username": "local-admin", "password": "correct horse battery staple"})
	_ = response.Body.Close()
	response = app.request(t, http.MethodPut, "/api/v1/authentication/password", map[string]bool{"enabled": false})
	_ = response.Body.Close()
	if response.StatusCode != http.StatusUnprocessableEntity {
		t.Fatal("password session could disable password login")
	}
	response = app.request(t, http.MethodPost, "/api/v1/authentication/oidc", app.config.OIDC)
	var start struct {
		URL string `json:"authorization_url"`
	}
	if err := json.UnmarshalRead(response.Body, &start); err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	response, err := app.client.Get(start.URL)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	stored, err := app.store.AuthenticationSettings(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(stored.EncryptedOIDC) == 0 || strings.Contains(string(stored.EncryptedOIDC), "test-secret") {
		t.Fatal("saved provider secret is not encrypted")
	}
	override := *app.config.OIDC
	override.Subject = "replacement"
	override.Name = "Environment provider"
	if err := app.service.Configure(t.Context(), app.manager, &auth.LoginConfig{OIDC: &override}); err != nil {
		t.Fatal(err)
	}
	response = app.request(t, http.MethodGet, "/api/v1/session", nil)
	_ = response.Body.Close()
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatal("identity change retained session")
	}
	provider.mu.Lock()
	provider.subject = "replacement"
	provider.mu.Unlock()
	response = app.request(t, http.MethodGet, "/api/v1/oidc/start", nil)
	_ = response.Body.Close()
	response = app.request(t, http.MethodPost, "/api/v1/authentication/oidc", app.config.OIDC)
	_ = response.Body.Close()
	if response.StatusCode != http.StatusUnprocessableEntity {
		t.Fatal("environment allowed settings changes")
	}
	response = app.request(t, http.MethodPut, "/api/v1/authentication/password", map[string]bool{"enabled": true})
	_ = response.Body.Close()
	if response.StatusCode != http.StatusUnprocessableEntity {
		t.Fatal("environment allowed password policy changes")
	}
	if err := app.service.Configure(t.Context(), app.manager, nil); err != nil {
		t.Fatal(err)
	}
	if methods := app.service.LoginMethods(); !methods.PasswordEnabled || methods.ProviderName != "Test provider" {
		t.Fatal("saved UI configuration was not restored")
	}
	response = app.request(t, http.MethodGet, "/api/v1/session", nil)
	_ = response.Body.Close()
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatal("restoring policy retained session")
	}
	provider.mu.Lock()
	provider.subject = "administrator-id"
	provider.mu.Unlock()
	response = app.request(t, http.MethodGet, "/api/v1/oidc/start", nil)
	_ = response.Body.Close()
	response = app.request(t, http.MethodGet, "/api/v1/session", nil)
	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatal("saved binding no longer works")
	}
}

func TestOIDCFailedReplacementAndRevokedInitiatorPreserveBinding(t *testing.T) {
	for _, failure := range []string{"invalid-token", "signed-out"} {
		t.Run(failure, func(t *testing.T) {
			provider := newTestOIDCProvider(t)
			app := newOIDCApplication(t, provider, false)
			response := app.request(t, http.MethodPost, "/api/v1/setup", map[string]string{"username": "local-admin", "password": "correct horse battery staple"})
			_ = response.Body.Close()
			// Establish a saved binding through the same API used by Settings.
			begin := func() string {
				t.Helper()
				response := app.request(t, http.MethodPost, "/api/v1/authentication/oidc", app.config.OIDC)
				defer response.Body.Close()
				var start struct {
					URL string `json:"authorization_url"`
				}
				if err := json.UnmarshalRead(response.Body, &start); err != nil {
					t.Fatal(err)
				}
				return start.URL
			}
			response, err := app.client.Get(begin())
			if err != nil {
				t.Fatal(err)
			}
			_ = response.Body.Close()
			previous, err := app.store.AuthenticationSettings(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			replacement := begin()
			if failure == "signed-out" {
				response = app.request(t, http.MethodDelete, "/api/v1/session", nil)
				_ = response.Body.Close()
			} else {
				provider.mu.Lock()
				provider.invalidClaim = "nonce"
				provider.mu.Unlock()
			}
			response, err = app.client.Get(replacement)
			if err != nil {
				t.Fatal(err)
			}
			_ = response.Body.Close()
			if response.Request.URL.Query().Get("oidc_error") == "" {
				t.Fatal("invalid replacement succeeded")
			}
			current, err := app.store.AuthenticationSettings(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(previous.EncryptedOIDC, current.EncryptedOIDC) || previous.PasswordEnabled != current.PasswordEnabled {
				t.Fatal("failed replacement changed saved configuration")
			}
		})
	}
}

func TestOIDCRestartInvalidatesPendingLogin(t *testing.T) {
	app := newOIDCApplication(t, newTestOIDCProvider(t), true)
	callback, _ := app.start(t)
	if err := app.service.Configure(t.Context(), app.manager, &app.config); err != nil {
		t.Fatal(err)
	}
	response, err := app.client.Get(callback)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.Header.Get("Location") != "/settings?oidc_error=expired" {
		t.Fatal("pending login survived configuration reload")
	}
}

func TestOIDCProviderErrorCannotAuthenticateWithCode(t *testing.T) {
	app := newOIDCApplication(t, newTestOIDCProvider(t), true)
	callback, _ := app.start(t)
	response, err := app.client.Get(callback + "&error=access_denied")
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.Header.Get("Location") != "/settings?oidc_error=canceled" {
		t.Fatal("provider error was ignored")
	}
	response = app.request(t, http.MethodGet, "/api/v1/session", nil)
	_ = response.Body.Close()
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatal("provider error created a session")
	}
}

func TestOIDCOnlyInstallationRequiresRecoveryBeforeEnablingPassword(t *testing.T) {
	app := newOIDCApplication(t, newTestOIDCProvider(t), true)
	config := app.config
	config.PasswordEnabled = true
	if err := app.service.Configure(t.Context(), app.manager, &config); err == nil {
		t.Fatal("enabled a password that does not exist")
	}
	if _, err := app.store.RecoverAdministrator(t.Context(), "recovered-hash", false); err != nil {
		t.Fatal(err)
	}
	if err := app.service.Configure(t.Context(), app.manager, &config); err != nil {
		t.Fatal(err)
	}
}
