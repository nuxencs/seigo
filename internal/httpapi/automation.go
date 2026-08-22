package httpapi

import (
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/nuxencs/seigo/internal/automation"
	"github.com/nuxencs/seigo/internal/connections"
)

func (server *Server) automationView(writer http.ResponseWriter, request *http.Request) {
	view, err := server.automation.View(request.Context())
	if err != nil {
		server.internalError(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusOK, view)
}

func (server *Server) updateAutomationSettings(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		PollIntervalSeconds      int64 `json:"poll_interval_seconds"`
		ReconcileIntervalSeconds int64 `json:"reconcile_interval_seconds"`
	}
	if err := readJSON(request, &input); err != nil {
		writeProblem(writer, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	settings, err := server.automation.UpdateSettings(request.Context(), automation.Settings{
		PollInterval:      time.Duration(input.PollIntervalSeconds) * time.Second,
		ReconcileInterval: time.Duration(input.ReconcileIntervalSeconds) * time.Second,
	})
	if err != nil {
		writeProblem(writer, http.StatusUnprocessableEntity, "settings_invalid", err.Error())
		return
	}
	writeJSON(writer, http.StatusOK, settings)
}

func (server *Server) updateNotificationSettings(writer http.ResponseWriter, request *http.Request) {
	var input automation.NotificationSettingsInput
	if err := readJSON(request, &input); err != nil {
		writeProblem(writer, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	settings, err := server.automation.UpdateNotifications(request.Context(), input)
	if err != nil {
		writeProblem(writer, http.StatusUnprocessableEntity, "notification_settings_invalid", err.Error())
		return
	}
	writeJSON(writer, http.StatusOK, settings)
}

func (server *Server) ensureWebhook(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		Rotate bool `json:"rotate"`
	}
	if err := readJSON(request, &input); err != nil {
		writeProblem(writer, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	webhook, err := server.automation.EnsureWebhook(request.Context(), chi.URLParam(request, "id"), input.Rotate)
	if err != nil {
		if errors.Is(err, connections.ErrNotFound) {
			writeProblem(writer, http.StatusNotFound, "connection_not_found", "The connection does not exist.")
			return
		}
		server.internalError(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusOK, webhook)
}

func (server *Server) receiveWebhook(writer http.ResponseWriter, request *http.Request) {
	request.Body = http.MaxBytesReader(writer, request.Body, 1<<20)
	payload, err := io.ReadAll(request.Body)
	if err != nil {
		writeProblem(writer, http.StatusBadRequest, "webhook_too_large", "The webhook payload is invalid or too large.")
		return
	}
	if err := server.automation.AcceptWebhook(
		request.Context(), chi.URLParam(request, "connectionID"), chi.URLParam(request, "secret"), request.Header.Get("Content-Type"), payload,
	); err != nil {
		writeProblem(writer, http.StatusUnauthorized, "webhook_unauthorized", "The webhook credential is invalid.")
		return
	}
	writer.WriteHeader(http.StatusAccepted)
}
