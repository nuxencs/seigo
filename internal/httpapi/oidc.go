package httpapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/nuxencs/seigo/internal/auth"
)

const oidcCookiePrefix = "seigo_oidc_"

func (server *Server) beginOIDC(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Cache-Control", "no-store")
	authorization, err := server.auth.BeginOIDC(request.Context())
	if err != nil {
		http.Redirect(writer, request, "/settings?oidc_error=unavailable", http.StatusSeeOther)
		return
	}
	setOIDCCookie(writer, authorization)
	http.Redirect(writer, request, authorization.URL, http.StatusSeeOther)
}

func setOIDCCookie(writer http.ResponseWriter, authorization auth.Authorization) {
	http.SetCookie(writer, &http.Cookie{Name: oidcCookiePrefix + authorization.State, Value: authorization.BrowserToken, Path: auth.OIDCCallbackPath, MaxAge: int(auth.OIDCTransactionTTL / time.Second), HttpOnly: true, Secure: authorization.Secure, SameSite: http.SameSiteLaxMode})
}

func (server *Server) completeOIDC(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Cache-Control", "no-store")
	state := request.URL.Query().Get("state")
	if len(state) < 20 || len(state) > 128 {
		http.Redirect(writer, request, "/settings?oidc_error=expired", http.StatusSeeOther)
		return
	}
	cookie, err := request.Cookie(oidcCookiePrefix + state)
	if err != nil {
		http.Redirect(writer, request, "/settings?oidc_error=expired", http.StatusSeeOther)
		return
	}
	http.SetCookie(writer, &http.Cookie{Name: cookie.Name, Path: auth.OIDCCallbackPath, MaxAge: -1, HttpOnly: true, Secure: server.cookieSecure || server.auth.RequiresSecureCookie(), SameSite: http.SameSiteLaxMode})
	code := request.URL.Query().Get("code")
	providerError := request.URL.Query().Get("error")
	if providerError != "" {
		code = ""
	}
	result, err := server.auth.CompleteOIDC(request.Context(), state, cookie.Value, code)
	if err != nil {
		reason := "unavailable"
		if errors.Is(err, auth.ErrOIDCTransaction) {
			reason = "expired"
		}
		if errors.Is(err, auth.ErrOIDCIdentity) {
			reason = "denied"
		}
		if providerError != "" {
			reason = "provider"
		}
		if providerError == "access_denied" {
			reason = "canceled"
		}
		http.Redirect(writer, request, "/settings?oidc_error="+reason, http.StatusSeeOther)
		return
	}
	server.setSessionCookie(writer, result.Token, result.Session.ExpiresAt)
	server.actionEvent(request).Msg("administrator signed in with OIDC")
	if result.Linked {
		http.Redirect(writer, request, "/settings?oidc=linked", http.StatusSeeOther)
		return
	}
	http.Redirect(writer, request, "/", http.StatusSeeOther)
}

func (server *Server) authenticationSettings(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Cache-Control", "no-store")
	view, err := server.auth.Settings(request.Context(), sessionFromContext(request.Context()))
	if err != nil {
		server.internalError(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusOK, view)
}

func (server *Server) linkOIDC(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Cache-Control", "no-store")
	var input auth.OIDCConfig
	if err := readJSON(request, &input); err != nil {
		writeProblem(writer, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	cookie, _ := request.Cookie(sessionCookieName)
	authorization, err := server.auth.BeginOIDCLink(request.Context(), cookie.Value, input)
	if err != nil {
		writeProblem(writer, http.StatusUnprocessableEntity, "oidc_configuration", err.Error())
		return
	}
	setOIDCCookie(writer, authorization)
	writeJSON(writer, http.StatusOK, map[string]string{"authorization_url": authorization.URL})
}

func (server *Server) setPasswordLogin(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		Enabled bool `json:"enabled"`
	}
	if err := readJSON(request, &input); err != nil {
		writeProblem(writer, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	cookie, _ := request.Cookie(sessionCookieName)
	if err := server.auth.SetPasswordLogin(request.Context(), cookie.Value, input.Enabled); err != nil {
		writeProblem(writer, http.StatusUnprocessableEntity, "login_policy", err.Error())
		return
	}
	server.authenticationSettings(writer, request)
}
