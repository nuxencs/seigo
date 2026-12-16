package httpapi

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"runtime/debug"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/nuxencs/seigo/internal/auth"
	"github.com/nuxencs/seigo/internal/automation"
	"github.com/nuxencs/seigo/internal/connections"
	"github.com/nuxencs/seigo/internal/inventory"
	"github.com/nuxencs/seigo/internal/people"
	"github.com/nuxencs/seigo/internal/storage"
	syncdomain "github.com/nuxencs/seigo/internal/sync"
	"github.com/nuxencs/seigo/internal/webui"
	"github.com/rs/zerolog"
)

const sessionCookieName = "seigo_session"

type Server struct {
	auth         *auth.Service
	connections  *connections.Service
	people       *people.Service
	inventory    *inventory.Service
	sync         *syncdomain.Service
	automation   *automation.Service
	store        *storage.Store
	logger       zerolog.Logger
	cookieSecure bool
	startedAt    time.Time
}

type sessionContextKey struct{}

type Dependencies struct {
	Auth        *auth.Service
	Connections *connections.Service
	People      *people.Service
	Inventory   *inventory.Service
	Sync        *syncdomain.Service
	Automation  *automation.Service
	Store       *storage.Store
}

func NewServer(dependencies Dependencies, logger zerolog.Logger, cookieSecure bool) http.Handler {
	logger = logger.With().Str("component", "http").Logger()
	server := &Server{
		auth:         dependencies.Auth,
		connections:  dependencies.Connections,
		people:       dependencies.People,
		inventory:    dependencies.Inventory,
		sync:         dependencies.Sync,
		automation:   dependencies.Automation,
		store:        dependencies.Store,
		logger:       logger,
		cookieSecure: cookieSecure,
		startedAt:    time.Now().UTC(),
	}

	router := chi.NewRouter()
	router.Use(middleware.Compress(5))
	router.Get("/api/v1/health", server.readiness)
	router.Get("/api/v1/health/live", server.liveness)
	router.Get("/api/v1/health/ready", server.readiness)
	router.Get("/api/v1/bootstrap", server.bootstrap)
	router.Post("/api/v1/setup", server.setup)
	router.Post("/api/v1/session", server.login)
	router.Get("/api/v1/oidc/start", server.beginOIDC)
	router.Get(auth.OIDCCallbackPath, server.completeOIDC)
	router.Post("/api/v1/webhooks/{connectionID}/{secret}", server.receiveWebhook)
	router.Group(func(protected chi.Router) {
		protected.Use(server.requireSession)
		protected.Get("/api/v1/session", server.currentSession)
		protected.Delete("/api/v1/session", server.logout)
		protected.Get("/api/v1/authentication", server.authenticationSettings)
		protected.Post("/api/v1/authentication/oidc", server.linkOIDC)
		protected.Put("/api/v1/authentication/password", server.setPasswordLogin)
		protected.Get("/api/v1/overview", server.overview)
		protected.Get("/api/v1/events", server.activity)
		protected.Get("/api/v1/connections", server.listConnections)
		protected.Post("/api/v1/connections", server.createConnection)
		protected.Put("/api/v1/connections/{id}", server.updateConnection)
		protected.Put("/api/v1/connections/{id}/sync-direction", server.updateConnectionSyncDirection)
		protected.Put("/api/v1/connections/{id}/libraries/{libraryID}", server.updateLibrary)
		protected.Post("/api/v1/connections/{id}/refresh", server.refreshConnection)
		protected.Delete("/api/v1/connections/{id}", server.deleteConnection)
		protected.Post("/api/v1/remote-accounts/{id}/credential", server.provisionRemoteAccountCredential)
		protected.Put("/api/v1/remote-accounts/{id}/sync-direction", server.updateRemoteAccountSyncDirection)
		protected.Get("/api/v1/remote-accounts", server.listRemoteAccounts)
		protected.Get("/api/v1/people", server.listPeople)
		protected.Post("/api/v1/people", server.createPerson)
		protected.Get("/api/v1/account-link-suggestions", server.listAccountLinkSuggestions)
		protected.Post("/api/v1/account-link-suggestions/{fingerprint}/approve", server.approveAccountLinkSuggestion)
		protected.Put("/api/v1/account-link-suggestions/{fingerprint}/dismissal", server.setAccountLinkSuggestionDismissal)
		protected.Delete("/api/v1/people/{id}", server.deletePerson)
		protected.Post("/api/v1/people/{id}/mappings", server.createMapping)
		protected.Delete("/api/v1/people/{id}/mappings/{mappingID}", server.deleteMapping)
		protected.Get("/api/v1/inventory", server.inventoryView)
		protected.Get("/api/v1/inventory/summary", server.inventorySummary)
		protected.Post("/api/v1/inventory/scan", server.scanInventory)
		protected.Post("/api/v1/match-candidates/{id}/approve", server.approveMatchCandidate)
		protected.Post("/api/v1/match-candidates/{id}/dismiss", server.dismissMatchCandidate)
		protected.Post("/api/v1/match-candidates/{id}/restore", server.restoreMatchCandidate)
		protected.Get("/api/v1/sync", server.syncView)
		protected.Get("/api/v1/sync-plans/{id}", server.getSyncPlan)
		protected.Get("/api/v1/sync-plans/{id}/mutations", server.getSyncPlanMutations)
		protected.Post("/api/v1/people/{id}/sync-preview", server.previewInitialSync)
		protected.Post("/api/v1/sync-plans/{id}/apply", server.applySyncPlan)
		protected.Post("/api/v1/sync/reconcile", server.reconcilePlayback)
		protected.Post("/api/v1/playback-conflicts/{id}/resolve", server.resolvePlaybackConflict)
		protected.Get("/api/v1/automation", server.automationView)
		protected.Put("/api/v1/automation/settings", server.updateAutomationSettings)
		protected.Put("/api/v1/automation/notifications", server.updateNotificationSettings)
		protected.Post("/api/v1/connections/{id}/webhook", server.ensureWebhook)
	})
	router.Handle("/*", webui.Handler())

	handler := server.recoverPanic(server.securityHeaders(server.sameOrigin(router)))
	return middleware.RequestID(server.logRequests(handler))
}

func (server *Server) liveness(writer http.ResponseWriter, request *http.Request) {
	status := http.StatusOK
	state := "ok"
	if err := server.store.Ping(request.Context()); err != nil {
		status = http.StatusServiceUnavailable
		state = "unavailable"
	}
	writeJSON(writer, status, map[string]any{
		"status":       state,
		"database":     server.store.Dialect(),
		"started_at":   server.startedAt,
		"current_time": time.Now().UTC(),
	})
}

func (server *Server) readiness(writer http.ResponseWriter, request *http.Request) {
	if err := server.store.Ping(request.Context()); err != nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"status": "unavailable", "message": "The database is unavailable."})
		return
	}
	if server.automation == nil {
		server.liveness(writer, request)
		return
	}
	status, err := server.automation.Status(request.Context())
	if err != nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"status": "unavailable", "message": "Sync status is unavailable."})
		return
	}
	code := http.StatusOK
	if status.State == "degraded" {
		code = http.StatusServiceUnavailable
	}
	writeJSON(writer, code, status)
}

func (server *Server) bootstrap(writer http.ResponseWriter, request *http.Request) {
	configured, err := server.auth.IsConfigured(request.Context())
	if err != nil {
		server.internalError(writer, request, err)
		return
	}

	authenticated := false
	username := ""
	if cookie, err := request.Cookie(sessionCookieName); err == nil {
		if session, sessionErr := server.auth.Authenticate(request.Context(), cookie.Value); sessionErr == nil {
			authenticated = true
			username = session.Username
		}
	}

	writeJSON(writer, http.StatusOK, map[string]any{
		"setup_required": !configured,
		"authenticated":  authenticated,
		"username":       username,
		"login_methods":  server.auth.LoginMethods(),
	})
}

func (server *Server) setup(writer http.ResponseWriter, request *http.Request) {
	var input credentialsInput
	if err := readJSON(request, &input); err != nil {
		writeProblem(writer, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}

	token, session, err := server.auth.Setup(request.Context(), input.Username, input.Password)
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrAlreadyConfigured):
			writeProblem(writer, http.StatusConflict, "already_configured", "The Operator account is already configured.")
		default:
			writeProblem(writer, http.StatusUnprocessableEntity, "invalid_credentials", err.Error())
		}
		return
	}

	server.setSessionCookie(writer, token, session.ExpiresAt)
	server.actionEvent(request).Msg("operator configured")
	writeJSON(writer, http.StatusCreated, sessionResponse{Username: session.Username, ExpiresAt: session.ExpiresAt})
}

func (server *Server) login(writer http.ResponseWriter, request *http.Request) {
	var input credentialsInput
	if err := readJSON(request, &input); err != nil {
		writeProblem(writer, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}

	token, session, err := server.auth.Login(request.Context(), input.Username, input.Password)
	if err != nil {
		writeProblem(writer, http.StatusUnauthorized, "invalid_credentials", "The username or password is incorrect.")
		return
	}

	server.setSessionCookie(writer, token, session.ExpiresAt)
	server.actionEvent(request).Msg("operator signed in")
	writeJSON(writer, http.StatusOK, sessionResponse{Username: session.Username, ExpiresAt: session.ExpiresAt})
}

func (server *Server) currentSession(writer http.ResponseWriter, request *http.Request) {
	session := sessionFromContext(request.Context())
	writeJSON(writer, http.StatusOK, sessionResponse{Username: session.Username, ExpiresAt: session.ExpiresAt})
}

func (server *Server) logout(writer http.ResponseWriter, request *http.Request) {
	if cookie, err := request.Cookie(sessionCookieName); err == nil {
		if err := server.auth.Logout(request.Context(), cookie.Value); err != nil {
			server.internalError(writer, request, err)
			return
		}
	}
	http.SetCookie(writer, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   server.cookieSecure || server.auth.RequiresSecureCookie(),
		SameSite: http.SameSiteStrictMode,
	})
	server.actionEvent(request).Msg("operator signed out")
	writer.WriteHeader(http.StatusNoContent)
}

func (server *Server) overview(writer http.ResponseWriter, request *http.Request) {
	connectionsCount := 0
	peopleCount := 0
	matchReviewCount := 0
	attentionCount := 0
	configuredConnections := []connections.Connection{}
	configuredPeople := []people.Person{}
	if server.connections != nil {
		if items, err := server.connections.List(request.Context()); err == nil {
			configuredConnections = items
			connectionsCount = len(configuredConnections)
		}
	}
	if server.people != nil {
		if items, err := server.people.List(request.Context()); err == nil {
			configuredPeople = items
			peopleCount = len(configuredPeople)
		}
	}
	if server.inventory != nil {
		if summary, err := server.inventory.Summary(request.Context()); err == nil {
			matchReviewCount = summary.Conflicts + summary.Suggested
			attentionCount = matchReviewCount
		}
	}
	if server.sync != nil {
		if count, err := server.sync.OpenConflictCount(request.Context()); err == nil {
			attentionCount += count
		}
	}
	automationStatus := automation.Status{State: "starting", Message: "Waiting for the first check."}
	if server.automation != nil {
		if status, err := server.automation.Status(request.Context()); err == nil {
			automationStatus = status
		}
	}
	state := "healthy"
	label := "All servers are synced"
	detail := automationStatus.Message
	switch {
	case connectionsCount == 0:
		state, label, detail = "setup", "Add your first server", "Connect Plex, Jellyfin, or Emby to start."
	case peopleCount == 0:
		state, label, detail = "setup", "Link your first person", "Choose which server users belong to the same person."
	case automationStatus.State == "degraded":
		state, label, detail = "degraded", "Some servers could not be synced", automationStatus.Message
	case attentionCount > 0:
		noun := "items"
		if attentionCount == 1 {
			noun = "item"
		}
		verb := "need"
		if attentionCount == 1 {
			verb = "needs"
		}
		state, label, detail = "attention", fmt.Sprintf("%d %s %s attention", attentionCount, noun, verb), "Automatic sync continues for other items."
	case automationStatus.State == "checking" || automationStatus.State == "starting":
		state, label, detail = automationStatus.State, "Checking servers", automationStatus.Message
	}
	activity, _ := server.activityFeed(request, activityQuery{Kind: "all", Limit: 8, SkipCount: true})
	writeJSON(writer, http.StatusOK, map[string]any{
		"status": map[string]any{
			"state":      state,
			"label":      label,
			"detail":     detail,
			"sync":       automationStatus,
			"database":   server.store.Dialect(),
			"started_at": server.startedAt,
		},
		"counts": map[string]int{
			"connections": connectionsCount,
			"people":      peopleCount,
			"blocked":     matchReviewCount,
		},
		"connections": configuredConnections,
		"people":      configuredPeople,
		"activity":    activity.Items,
	})
}

func (server *Server) requireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		cookie, err := request.Cookie(sessionCookieName)
		if err != nil {
			writeProblem(writer, http.StatusUnauthorized, "authentication_required", "Sign in to continue.")
			return
		}
		session, err := server.auth.Authenticate(request.Context(), cookie.Value)
		if err != nil {
			writeProblem(writer, http.StatusUnauthorized, "authentication_required", "The session is missing or expired.")
			return
		}
		ctx := context.WithValue(request.Context(), sessionContextKey{}, session)
		next.ServeHTTP(writer, request.WithContext(ctx))
	})
}

func (server *Server) sameOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method == http.MethodGet || request.Method == http.MethodHead || request.Method == http.MethodOptions {
			next.ServeHTTP(writer, request)
			return
		}
		if strings.EqualFold(request.Header.Get("Sec-Fetch-Site"), "cross-site") {
			writeProblem(writer, http.StatusForbidden, "cross_site_request", "Cross-site requests are not allowed.")
			return
		}
		if rawOrigin := request.Header.Get("Origin"); rawOrigin != "" {
			origin, err := url.Parse(rawOrigin)
			if err != nil || !strings.EqualFold(origin.Host, request.Host) {
				writeProblem(writer, http.StatusForbidden, "origin_mismatch", "The request origin does not match this server.")
				return
			}
		}
		next.ServeHTTP(writer, request)
	})
}

func (server *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self'; script-src 'self'; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
		writer.Header().Set("Referrer-Policy", "no-referrer")
		writer.Header().Set("X-Content-Type-Options", "nosniff")
		writer.Header().Set("X-Frame-Options", "DENY")
		next.ServeHTTP(writer, request)
	})
}

func (server *Server) recoverPanic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		response := &responseWriter{ResponseWriter: writer}
		defer func() {
			if recovered := recover(); recovered != nil {
				server.logger.Error().
					Interface("panic", recovered).
					Str("method", request.Method).
					Str("path", logPath(request.URL.Path)).
					Str("request_id", middleware.GetReqID(request.Context())).
					Str("stack", string(debug.Stack())).
					Msg("HTTP handler panic")
				if request.Context().Err() == nil && !response.wroteHeader {
					writeProblem(response, http.StatusInternalServerError, "internal_error", "The server could not complete the request.")
				}
			}
		}()
		next.ServeHTTP(response, request)
	})
}

type responseWriter struct {
	http.ResponseWriter
	wroteHeader bool
	status      int
	bytes       int
}

func (writer *responseWriter) Unwrap() http.ResponseWriter {
	return writer.ResponseWriter
}

func (writer *responseWriter) WriteHeader(status int) {
	if writer.wroteHeader {
		return
	}
	writer.wroteHeader = true
	writer.status = status
	writer.ResponseWriter.WriteHeader(status)
}

func (writer *responseWriter) Write(payload []byte) (int, error) {
	if !writer.wroteHeader {
		writer.WriteHeader(http.StatusOK)
	}
	written, err := writer.ResponseWriter.Write(payload)
	writer.bytes += written
	return written, err
}

func (server *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		startedAt := time.Now()
		response := &responseWriter{ResponseWriter: writer}
		next.ServeHTTP(response, request)
		status := response.status
		if status == 0 {
			status = http.StatusOK
		}
		event := server.logger.Debug()
		if status >= http.StatusInternalServerError {
			event = server.logger.Error()
		} else if status >= http.StatusBadRequest {
			event = server.logger.Warn()
		}
		event.
			Str("method", request.Method).
			Str("path", logPath(request.URL.Path)).
			Str("request_id", middleware.GetReqID(request.Context())).
			Int("status", status).
			Int("response_bytes", response.bytes).
			Int64("duration_ms", time.Since(startedAt).Milliseconds()).
			Msg("HTTP request completed")
	})
}

func (server *Server) actionEvent(request *http.Request) *zerolog.Event {
	return server.logger.Info().Str("request_id", middleware.GetReqID(request.Context()))
}

func (server *Server) setSessionCookie(writer http.ResponseWriter, token string, expiresAt time.Time) {
	http.SetCookie(writer, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		Expires:  expiresAt,
		HttpOnly: true,
		Secure:   server.cookieSecure || server.auth.RequiresSecureCookie(),
		SameSite: http.SameSiteStrictMode,
	})
}

func (server *Server) internalError(writer http.ResponseWriter, request *http.Request, err error) {
	if request.Context().Err() != nil || errors.Is(err, context.Canceled) {
		return
	}
	server.logger.Error().
		Err(err).
		Str("method", request.Method).
		Str("path", logPath(request.URL.Path)).
		Str("request_id", middleware.GetReqID(request.Context())).
		Msg("HTTP request failed")
	writeProblem(writer, http.StatusInternalServerError, "internal_error", "The server could not complete the request.")
}

func logPath(path string) string {
	const webhookPrefix = "/api/v1/webhooks/"
	if !strings.HasPrefix(path, webhookPrefix) {
		return path
	}
	parts := strings.Split(strings.TrimPrefix(path, webhookPrefix), "/")
	if len(parts) < 2 {
		return path
	}
	return webhookPrefix + parts[0] + "/[redacted]"
}

type credentialsInput struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type sessionResponse struct {
	Username  string    `json:"username"`
	ExpiresAt time.Time `json:"expires_at"`
}

type problemResponse struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func sessionFromContext(ctx context.Context) auth.Session {
	session, _ := ctx.Value(sessionContextKey{}).(auth.Session)
	return session
}

func readJSON(request *http.Request, target any) error {
	request.Body = http.MaxBytesReader(nil, request.Body, 1<<20)
	if err := json.UnmarshalRead(request.Body, target, json.RejectUnknownMembers(true)); err != nil {
		return fmt.Errorf("decode JSON: %w", err)
	}
	return nil
}

func writeProblem(writer http.ResponseWriter, status int, code, message string) {
	writeJSON(writer, status, problemResponse{Code: code, Message: message})
}

func writeJSON(writer http.ResponseWriter, status int, value any) {
	payload, err := json.Marshal(value)
	if err != nil {
		panic(fmt.Errorf("encode response: %w", err))
	}
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	_, _ = writer.Write(payload)
}
