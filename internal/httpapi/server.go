package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/nuxencs/seigo/internal/auth"
	"github.com/nuxencs/seigo/internal/automation"
	"github.com/nuxencs/seigo/internal/connections"
	"github.com/nuxencs/seigo/internal/inventory"
	"github.com/nuxencs/seigo/internal/people"
	"github.com/nuxencs/seigo/internal/storage"
	syncdomain "github.com/nuxencs/seigo/internal/sync"
	"github.com/nuxencs/seigo/internal/webui"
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
	logger       *slog.Logger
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

func NewServer(dependencies Dependencies, logger *slog.Logger, cookieSecure bool) http.Handler {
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

	router := http.NewServeMux()
	router.HandleFunc("GET /api/v1/health", server.health)
	router.HandleFunc("GET /api/v1/bootstrap", server.bootstrap)
	router.HandleFunc("POST /api/v1/setup", server.setup)
	router.HandleFunc("POST /api/v1/session", server.login)
	router.Handle("GET /api/v1/session", server.requireSession(http.HandlerFunc(server.currentSession)))
	router.Handle("DELETE /api/v1/session", server.requireSession(http.HandlerFunc(server.logout)))
	router.Handle("GET /api/v1/overview", server.requireSession(http.HandlerFunc(server.overview)))
	router.Handle("GET /api/v1/activity", server.requireSession(http.HandlerFunc(server.activity)))
	router.Handle("GET /api/v1/connections", server.requireSession(http.HandlerFunc(server.listConnections)))
	router.Handle("POST /api/v1/connections", server.requireSession(http.HandlerFunc(server.createConnection)))
	router.Handle("POST /api/v1/connections/{id}/refresh", server.requireSession(http.HandlerFunc(server.refreshConnection)))
	router.Handle("DELETE /api/v1/connections/{id}", server.requireSession(http.HandlerFunc(server.deleteConnection)))
	router.Handle("POST /api/v1/remote-accounts/{id}/credential", server.requireSession(http.HandlerFunc(server.provisionRemoteAccountCredential)))
	router.Handle("GET /api/v1/remote-accounts", server.requireSession(http.HandlerFunc(server.listRemoteAccounts)))
	router.Handle("GET /api/v1/people", server.requireSession(http.HandlerFunc(server.listPeople)))
	router.Handle("POST /api/v1/people", server.requireSession(http.HandlerFunc(server.createPerson)))
	router.Handle("DELETE /api/v1/people/{id}", server.requireSession(http.HandlerFunc(server.deletePerson)))
	router.Handle("POST /api/v1/people/{id}/mappings", server.requireSession(http.HandlerFunc(server.createMapping)))
	router.Handle("DELETE /api/v1/people/{id}/mappings/{mappingID}", server.requireSession(http.HandlerFunc(server.deleteMapping)))
	router.Handle("GET /api/v1/inventory", server.requireSession(http.HandlerFunc(server.inventoryView)))
	router.Handle("POST /api/v1/inventory/scan", server.requireSession(http.HandlerFunc(server.scanInventory)))
	router.Handle("POST /api/v1/match-candidates/{id}/approve", server.requireSession(http.HandlerFunc(server.approveMatchCandidate)))
	router.Handle("GET /api/v1/sync", server.requireSession(http.HandlerFunc(server.syncView)))
	router.Handle("POST /api/v1/people/{id}/sync-preview", server.requireSession(http.HandlerFunc(server.previewInitialSync)))
	router.Handle("POST /api/v1/sync-plans/{id}/apply", server.requireSession(http.HandlerFunc(server.applySyncPlan)))
	router.Handle("POST /api/v1/sync/reconcile", server.requireSession(http.HandlerFunc(server.reconcilePlayback)))
	router.Handle("POST /api/v1/playback-conflicts/{id}/resolve", server.requireSession(http.HandlerFunc(server.resolvePlaybackConflict)))
	router.Handle("GET /api/v1/automation", server.requireSession(http.HandlerFunc(server.automationView)))
	router.Handle("PUT /api/v1/automation/settings", server.requireSession(http.HandlerFunc(server.updateAutomationSettings)))
	router.Handle("POST /api/v1/connections/{id}/webhook", server.requireSession(http.HandlerFunc(server.ensureWebhook)))
	router.HandleFunc("POST /api/v1/webhooks/{connectionID}/{secret}", server.receiveWebhook)
	router.Handle("/", webui.Handler())

	return server.recoverPanic(server.securityHeaders(server.sameOrigin(router)))
}

func (server *Server) health(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, map[string]any{
		"status":       "ok",
		"database":     server.store.Dialect(),
		"started_at":   server.startedAt,
		"current_time": time.Now().UTC(),
	})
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
		Secure:   server.cookieSecure,
		SameSite: http.SameSiteStrictMode,
	})
	writer.WriteHeader(http.StatusNoContent)
}

func (server *Server) overview(writer http.ResponseWriter, request *http.Request) {
	connectionsCount := 0
	peopleCount := 0
	blockedCount := 0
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
		if view, err := server.inventory.View(request.Context()); err == nil {
			blockedCount = view.Summary.Conflicts
		}
	}
	if server.sync != nil {
		if view, err := server.sync.View(request.Context()); err == nil {
			for _, conflict := range view.Conflicts {
				if conflict.Status == "open" {
					blockedCount++
				}
			}
		}
	}
	state := "aligned"
	label := "Continuity operational"
	detail := "Provider state is ready to converge"
	switch {
	case connectionsCount == 0:
		state, label, detail = "ready", "Connect the first server", "No provider channel is configured"
	case peopleCount == 0:
		state, label, detail = "ready", "Map the first Person", "Connections are available"
	case blockedCount > 0:
		noun := "decisions"
		verb := "need"
		if blockedCount == 1 {
			noun = "decision"
			verb = "needs"
		}
		state, label, detail = "attention", "Review blocked decisions", fmt.Sprintf("%d %s %s Operator input", blockedCount, noun, verb)
	}
	activity, _ := server.activityFeed(request, 8)
	writeJSON(writer, http.StatusOK, map[string]any{
		"status": map[string]any{
			"state":      state,
			"label":      label,
			"detail":     detail,
			"database":   server.store.Dialect(),
			"started_at": server.startedAt,
		},
		"counts": map[string]int{
			"connections": connectionsCount,
			"people":      peopleCount,
			"blocked":     blockedCount,
		},
		"connections": configuredConnections,
		"people":      configuredPeople,
		"activity":    activity,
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
		defer func() {
			if recovered := recover(); recovered != nil {
				server.logger.Error("HTTP handler panic", "panic", recovered, "method", request.Method, "path", request.URL.Path)
				writeProblem(writer, http.StatusInternalServerError, "internal_error", "The server could not complete the request.")
			}
		}()
		next.ServeHTTP(writer, request)
	})
}

func (server *Server) setSessionCookie(writer http.ResponseWriter, token string, expiresAt time.Time) {
	http.SetCookie(writer, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		Expires:  expiresAt,
		HttpOnly: true,
		Secure:   server.cookieSecure,
		SameSite: http.SameSiteStrictMode,
	})
}

func (server *Server) internalError(writer http.ResponseWriter, request *http.Request, err error) {
	server.logger.Error("HTTP request failed", "error", err, "method", request.Method, "path", request.URL.Path)
	writeProblem(writer, http.StatusInternalServerError, "internal_error", "The server could not complete the request.")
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
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("decode JSON: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("request body must contain one JSON object")
	}
	return nil
}

func writeProblem(writer http.ResponseWriter, status int, code, message string) {
	writeJSON(writer, status, problemResponse{Code: code, Message: message})
}

func writeJSON(writer http.ResponseWriter, status int, value any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	if err := json.NewEncoder(writer).Encode(value); err != nil {
		panic(fmt.Errorf("encode response: %w", err))
	}
}
