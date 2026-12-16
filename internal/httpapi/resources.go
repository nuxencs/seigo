package httpapi

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/nuxencs/seigo/internal/automation"
	"github.com/nuxencs/seigo/internal/connections"
	"github.com/nuxencs/seigo/internal/inventory"
	"github.com/nuxencs/seigo/internal/people"
	"github.com/nuxencs/seigo/internal/providers"
	"github.com/nuxencs/seigo/internal/storage"
	syncdomain "github.com/nuxencs/seigo/internal/sync"
)

func (server *Server) listConnections(writer http.ResponseWriter, request *http.Request) {
	items, err := server.connections.List(request.Context())
	if err != nil {
		server.internalError(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"connections": items})
}

func (server *Server) inventoryView(writer http.ResponseWriter, request *http.Request) {
	offset, err := nonNegativeQueryInt(request, "offset", 0)
	if err != nil {
		writeProblem(writer, http.StatusBadRequest, "invalid_pagination", err.Error())
		return
	}
	limit, err := nonNegativeQueryInt(request, "limit", inventory.DefaultPageSize)
	if err != nil {
		writeProblem(writer, http.StatusBadRequest, "invalid_pagination", err.Error())
		return
	}
	pageView := inventory.PageView(request.URL.Query().Get("view"))
	if !pageView.Valid() {
		writeProblem(writer, http.StatusBadRequest, "invalid_inventory_filter", "view must be all, review, conflict, suggested, dismissed, unmatched, or matched")
		return
	}
	mediaType := providers.MediaType(request.URL.Query().Get("media_type"))
	if !inventory.ValidMediaType(mediaType) {
		writeProblem(writer, http.StatusBadRequest, "invalid_inventory_filter", "media_type must be movie or episode")
		return
	}
	query := strings.TrimSpace(request.URL.Query().Get("q"))
	if utf8.RuneCountInString(query) > 100 {
		writeProblem(writer, http.StatusBadRequest, "invalid_inventory_filter", "q must be 100 characters or fewer")
		return
	}
	includeSummary := request.URL.Query().Get("include_summary")
	if includeSummary != "" && includeSummary != "true" && includeSummary != "false" {
		writeProblem(writer, http.StatusBadRequest, "invalid_inventory_filter", "include_summary must be true or false")
		return
	}
	view, err := server.inventory.Page(request.Context(), inventory.PageRequest{
		Offset: offset, Limit: limit, View: pageView, MediaType: mediaType, Query: query, SkipSummary: includeSummary == "false",
	})
	if err != nil {
		server.internalError(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusOK, view)
}

func (server *Server) inventorySummary(writer http.ResponseWriter, request *http.Request) {
	mediaType := providers.MediaType(request.URL.Query().Get("media_type"))
	if !inventory.ValidMediaType(mediaType) {
		writeProblem(writer, http.StatusBadRequest, "invalid_inventory_filter", "media_type must be movie or episode")
		return
	}
	view, err := server.inventory.SummaryView(request.Context(), mediaType)
	if err != nil {
		server.internalError(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusOK, view)
}

func (server *Server) scanInventory(writer http.ResponseWriter, request *http.Request) {
	status, err := server.inventory.StartScan(context.WithoutCancel(request.Context()))
	if err != nil {
		writeProblem(writer, http.StatusUnprocessableEntity, "inventory_scan_failed", err.Error())
		return
	}
	writeJSON(writer, http.StatusAccepted, status)
}

func (server *Server) approveMatchCandidate(writer http.ResponseWriter, request *http.Request) {
	candidateID := chi.URLParam(request, "id")
	if err := server.inventory.ApproveMatch(request.Context(), candidateID); err != nil {
		if errors.Is(err, inventory.ErrCandidateNotFound) {
			writeProblem(writer, http.StatusNotFound, "candidate_not_found", "The match candidate does not exist.")
			return
		}
		server.internalError(writer, request, err)
		return
	}
	server.actionEvent(request).Str("candidate_id", candidateID).Msg("inventory match approved")
	writer.WriteHeader(http.StatusNoContent)
}

func nonNegativeQueryInt(request *http.Request, name string, fallback int) (int, error) {
	value := request.URL.Query().Get(name)
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 0 {
		return 0, errors.New(name + " must be a non-negative integer")
	}
	return parsed, nil
}

func (server *Server) syncView(writer http.ResponseWriter, request *http.Request) {
	view, err := server.sync.View(request.Context())
	if err != nil {
		server.internalError(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusOK, view)
}

func (server *Server) getSyncPlan(writer http.ResponseWriter, request *http.Request) {
	plan, err := server.sync.Plan(request.Context(), chi.URLParam(request, "id"))
	if err != nil {
		if errors.Is(err, syncdomain.ErrPlanNotFound) {
			writeProblem(writer, http.StatusNotFound, "plan_not_found", "The synchronization plan does not exist.")
			return
		}
		server.internalError(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusOK, plan)
}

func (server *Server) previewInitialSync(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		BaselineAccountID string `json:"baseline_account_id"`
	}
	if err := readJSON(request, &input); err != nil {
		writeProblem(writer, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	plan, err := server.sync.PreviewSummary(request.Context(), chi.URLParam(request, "id"), input.BaselineAccountID)
	if err != nil {
		switch {
		case errors.Is(err, syncdomain.ErrPersonNotFound):
			writeProblem(writer, http.StatusNotFound, "person_not_found", "The Person does not exist.")
		case errors.Is(err, syncdomain.ErrBaselineInvalid):
			writeProblem(writer, http.StatusUnprocessableEntity, "baseline_invalid", "Select an account that is mapped to this Person.")
		default:
			writeProblem(writer, http.StatusUnprocessableEntity, "preview_failed", err.Error())
		}
		return
	}
	plan.Mutations = nil
	writeJSON(writer, http.StatusCreated, plan)
}

func (server *Server) applySyncPlan(writer http.ResponseWriter, request *http.Request) {
	plan, err := server.sync.ApplySummary(request.Context(), chi.URLParam(request, "id"))
	if err != nil {
		if errors.Is(err, syncdomain.ErrPlanNotFound) {
			writeProblem(writer, http.StatusNotFound, "plan_not_found", "The synchronization plan does not exist.")
			return
		}
		server.internalError(writer, request, err)
		return
	}
	plan.Mutations = nil
	writeJSON(writer, http.StatusOK, plan)
}

func (server *Server) getSyncPlanMutations(writer http.ResponseWriter, request *http.Request) {
	offset, err := nonNegativeQueryInt(request, "offset", 0)
	if err != nil {
		writeProblem(writer, http.StatusBadRequest, "invalid_pagination", err.Error())
		return
	}
	limit, err := nonNegativeQueryInt(request, "limit", syncdomain.DefaultMutationPageSize)
	if err != nil {
		writeProblem(writer, http.StatusBadRequest, "invalid_pagination", err.Error())
		return
	}
	page, err := server.sync.PlanMutations(request.Context(), chi.URLParam(request, "id"), syncdomain.MutationPageRequest{Offset: offset, Limit: limit})
	if err != nil {
		if errors.Is(err, syncdomain.ErrPlanNotFound) {
			writeProblem(writer, http.StatusNotFound, "plan_not_found", "The synchronization plan does not exist.")
			return
		}
		server.internalError(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusOK, page)
}

func (server *Server) reconcilePlayback(writer http.ResponseWriter, request *http.Request) {
	if server.automation != nil {
		run, err := server.automation.Run(request.Context(), automation.TriggerManual)
		if err != nil {
			if errors.Is(err, automation.ErrRunInProgress) {
				writeProblem(writer, http.StatusConflict, "sync_in_progress", "A synchronization run is already in progress.")
				return
			}
			writeProblem(writer, http.StatusUnprocessableEntity, "reconciliation_failed", err.Error())
			return
		}
		writeJSON(writer, http.StatusOK, run)
		return
	}
	report, err := server.sync.Reconcile(request.Context())
	if err != nil {
		writeProblem(writer, http.StatusUnprocessableEntity, "reconciliation_failed", err.Error())
		return
	}
	writeJSON(writer, http.StatusOK, report)
}

func (server *Server) resolvePlaybackConflict(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		ObservationID string `json:"observation_id"`
	}
	if err := readJSON(request, &input); err != nil {
		writeProblem(writer, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	report, err := server.sync.ResolveConflict(request.Context(), chi.URLParam(request, "id"), input.ObservationID)
	if err != nil {
		if errors.Is(err, syncdomain.ErrConflictNotFound) {
			writeProblem(writer, http.StatusNotFound, "conflict_not_found", "The playback conflict does not exist.")
			return
		}
		writeProblem(writer, http.StatusUnprocessableEntity, "conflict_resolution_failed", err.Error())
		return
	}
	writeJSON(writer, http.StatusOK, report)
}

func (server *Server) createConnection(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		Kind          providers.Kind `json:"kind"`
		Name          string         `json:"name"`
		BaseURL       string         `json:"base_url"`
		Token         string         `json:"token"`
		StorageGroup  string         `json:"storage_group"`
		SyncDirection jsontext.Value `json:"sync_direction"`
	}
	if err := readJSON(request, &input); err != nil {
		writeProblem(writer, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	direction := connections.SendAndReceive
	if len(input.SyncDirection) > 0 {
		if err := json.Unmarshal(input.SyncDirection, &direction); err != nil || !direction.Valid() {
			writeProblem(writer, http.StatusBadRequest, "invalid_sync_direction", connections.ErrSyncDirectionInvalid.Error())
			return
		}
	}
	connection, err := server.connections.Create(request.Context(), connections.CreateInput{
		Kind: input.Kind, Name: input.Name, BaseURL: input.BaseURL, Token: input.Token, StorageGroup: input.StorageGroup, SyncDirection: direction,
	})
	if err != nil {
		server.writeConnectionError(writer, request, err)
		return
	}
	server.actionEvent(request).
		Str("connection_id", connection.ID).
		Str("provider", string(connection.Kind)).
		Int("accounts", len(connection.Accounts)).
		Int("libraries", len(connection.Libraries)).
		Msg("connection created")
	writeJSON(writer, http.StatusCreated, connection)
}

func (server *Server) refreshConnection(writer http.ResponseWriter, request *http.Request) {
	connection, err := server.connections.Refresh(request.Context(), chi.URLParam(request, "id"))
	if err != nil {
		server.writeConnectionError(writer, request, err)
		return
	}
	server.actionEvent(request).
		Str("connection_id", connection.ID).
		Str("provider", string(connection.Kind)).
		Str("status", connection.Status).
		Int("accounts", len(connection.Accounts)).
		Int("libraries", len(connection.Libraries)).
		Msg("connection refreshed")
	writeJSON(writer, http.StatusOK, connection)
}

func (server *Server) updateConnection(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		Name         string `json:"name"`
		BaseURL      string `json:"base_url"`
		Token        string `json:"token"`
		StorageGroup string `json:"storage_group"`
	}
	if err := readJSON(request, &input); err != nil {
		writeProblem(writer, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	connection, err := server.connections.Update(request.Context(), chi.URLParam(request, "id"), connections.UpdateInput{
		Name: input.Name, BaseURL: input.BaseURL, Token: input.Token, StorageGroup: input.StorageGroup,
	})
	if err != nil {
		server.writeConnectionError(writer, request, err)
		return
	}
	if server.inventory != nil {
		if err := server.inventory.RebuildMatches(request.Context()); err != nil {
			server.internalError(writer, request, err)
			return
		}
	}
	server.actionEvent(request).
		Str("connection_id", connection.ID).
		Str("provider", string(connection.Kind)).
		Msg("connection updated")
	writeJSON(writer, http.StatusOK, connection)
}

func (server *Server) updateLibrary(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		Enabled bool `json:"enabled"`
	}
	if err := readJSON(request, &input); err != nil {
		writeProblem(writer, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	connection, err := server.connections.SetLibraryEnabled(
		request.Context(), chi.URLParam(request, "id"), chi.URLParam(request, "libraryID"), input.Enabled,
	)
	if err != nil {
		switch {
		case errors.Is(err, connections.ErrNotFound):
			writeProblem(writer, http.StatusNotFound, "connection_not_found", "The connection does not exist.")
		case errors.Is(err, connections.ErrLibraryNotFound), errors.Is(err, storage.ErrNotFound):
			writeProblem(writer, http.StatusNotFound, "library_not_found", "The library does not exist on this connection.")
		case errors.Is(err, connections.ErrLibraryUnsupported):
			writeProblem(writer, http.StatusUnprocessableEntity, "library_not_supported", "This library type is not supported.")
		default:
			server.internalError(writer, request, err)
		}
		return
	}
	server.actionEvent(request).
		Str("connection_id", connection.ID).
		Str("library_id", chi.URLParam(request, "libraryID")).
		Bool("enabled", input.Enabled).
		Msg("connection library updated")
	writeJSON(writer, http.StatusOK, connection)
}

func (server *Server) deleteConnection(writer http.ResponseWriter, request *http.Request) {
	connectionID := chi.URLParam(request, "id")
	if err := server.connections.Delete(request.Context(), connectionID); err != nil {
		if errors.Is(err, connections.ErrNotFound) {
			writeProblem(writer, http.StatusNotFound, "connection_not_found", "The connection does not exist.")
			return
		}
		server.internalError(writer, request, err)
		return
	}
	server.actionEvent(request).Str("connection_id", connectionID).Msg("connection deleted")
	writer.WriteHeader(http.StatusNoContent)
}

func (server *Server) provisionRemoteAccountCredential(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		PIN string `json:"pin"`
	}
	if err := readJSON(request, &input); err != nil {
		writeProblem(writer, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	account, err := server.connections.ProvisionAccountCredential(request.Context(), chi.URLParam(request, "id"), input.PIN)
	if err != nil {
		switch {
		case errors.Is(err, storage.ErrNotFound):
			writeProblem(writer, http.StatusNotFound, "remote_account_not_found", "The remote account does not exist.")
		case errors.Is(err, connections.ErrCredentialAlreadyProvisioned):
			writeProblem(writer, http.StatusConflict, "credential_already_ready", "This remote account credential is already ready.")
		case errors.Is(err, connections.ErrCredentialProvisioning):
			writeProblem(writer, http.StatusUnprocessableEntity, "credential_not_supported", "This provider does not support account credential provisioning.")
		case errors.Is(err, providers.ErrUnauthorized):
			writeProblem(writer, http.StatusUnprocessableEntity, "plex_pin_rejected", "Plex rejected this account PIN.")
		default:
			writeProblem(writer, http.StatusUnprocessableEntity, "credential_failed", err.Error())
		}
		return
	}
	server.actionEvent(request).
		Str("account_id", account.ID).
		Str("connection_id", account.ConnectionID).
		Msg("remote account credential provisioned")
	writeJSON(writer, http.StatusOK, account)
}

func (server *Server) writeConnectionError(writer http.ResponseWriter, request *http.Request, err error) {
	switch {
	case errors.Is(err, connections.ErrNotFound):
		writeProblem(writer, http.StatusNotFound, "connection_not_found", "The connection does not exist.")
	case errors.Is(err, providers.ErrUnauthorized):
		writeProblem(writer, http.StatusUnprocessableEntity, "provider_auth_failed", "The media server rejected this access token.")
	default:
		writeProblem(writer, http.StatusUnprocessableEntity, "connection_failed", err.Error())
	}
}

func (server *Server) listRemoteAccounts(writer http.ResponseWriter, request *http.Request) {
	accounts, err := server.people.AvailableAccounts(request.Context())
	if err != nil {
		server.internalError(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"accounts": accounts})
}

func (server *Server) updateRemoteAccountSyncDirection(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		SyncDirection jsontext.Value `json:"sync_direction"`
	}
	if err := readJSON(request, &input); err != nil {
		writeProblem(writer, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	// Require the field so only explicit JSON null clears the override.
	if len(input.SyncDirection) == 0 {
		writeProblem(writer, http.StatusBadRequest, "invalid_sync_direction", "sync_direction is required; use null to follow the server default")
		return
	}
	var direction *connections.SyncDirection
	if err := json.Unmarshal(input.SyncDirection, &direction); err != nil {
		writeProblem(writer, http.StatusBadRequest, "invalid_sync_direction", err.Error())
		return
	}
	account, err := server.connections.SetAccountSyncDirection(request.Context(), chi.URLParam(request, "id"), direction)
	if err != nil {
		switch {
		case errors.Is(err, connections.ErrSyncDirectionInvalid):
			writeProblem(writer, http.StatusBadRequest, "invalid_sync_direction", err.Error())
		case errors.Is(err, storage.ErrNotFound):
			writeProblem(writer, http.StatusNotFound, "remote_account_not_found", "The remote account does not exist.")
		default:
			server.internalError(writer, request, err)
		}
		return
	}
	server.actionEvent(request).Str("account_id", account.ID).Str("sync_direction", string(account.SyncDirection)).Msg("remote account sync direction updated")
	writeJSON(writer, http.StatusOK, account)
}

func (server *Server) updateConnectionSyncDirection(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		SyncDirection connections.SyncDirection `json:"sync_direction"`
	}
	if err := readJSON(request, &input); err != nil {
		writeProblem(writer, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	connection, err := server.connections.SetConnectionSyncDirection(request.Context(), chi.URLParam(request, "id"), input.SyncDirection)
	if err != nil {
		switch {
		case errors.Is(err, connections.ErrSyncDirectionInvalid):
			writeProblem(writer, http.StatusBadRequest, "invalid_sync_direction", err.Error())
		case errors.Is(err, connections.ErrNotFound):
			writeProblem(writer, http.StatusNotFound, "connection_not_found", "The connection does not exist.")
		default:
			server.internalError(writer, request, err)
		}
		return
	}
	server.actionEvent(request).Str("connection_id", connection.ID).Str("sync_direction", string(connection.SyncDirection)).Msg("server sync direction updated")
	writeJSON(writer, http.StatusOK, connection)
}

func (server *Server) listPeople(writer http.ResponseWriter, request *http.Request) {
	items, err := server.people.List(request.Context())
	if err != nil {
		server.internalError(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"people": items})
}

func (server *Server) listAccountLinkSuggestions(writer http.ResponseWriter, request *http.Request) {
	includeDismissed := request.URL.Query().Get("include_dismissed") == "true"
	suggestions, err := server.people.AccountLinkSuggestions(request.Context(), includeDismissed)
	if err != nil {
		server.internalError(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"suggestions": suggestions})
}

func (server *Server) approveAccountLinkSuggestion(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		Name string `json:"name"`
	}
	if err := readJSON(request, &input); err != nil {
		writeProblem(writer, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	person, err := server.people.ApproveAccountLinkSuggestion(request.Context(), chi.URLParam(request, "fingerprint"), input.Name)
	if err != nil {
		if errors.Is(err, people.ErrSuggestionNotFound) {
			writeProblem(writer, http.StatusNotFound, "suggestion_not_found", "The account link suggestion is no longer available.")
			return
		}
		writeProblem(writer, http.StatusUnprocessableEntity, "suggestion_approval_failed", err.Error())
		return
	}
	server.actionEvent(request).
		Str("person_id", person.ID).
		Int("mappings", len(person.Mappings)).
		Msg("account link suggestion approved")
	writeJSON(writer, http.StatusCreated, person)
}

func (server *Server) setAccountLinkSuggestionDismissal(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		Dismissed bool `json:"dismissed"`
	}
	if err := readJSON(request, &input); err != nil {
		writeProblem(writer, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	if err := server.people.DismissAccountLinkSuggestion(request.Context(), chi.URLParam(request, "fingerprint"), input.Dismissed); err != nil {
		server.internalError(writer, request, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func (server *Server) createPerson(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		Name string `json:"name"`
	}
	if err := readJSON(request, &input); err != nil {
		writeProblem(writer, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	person, err := server.people.Create(request.Context(), input.Name)
	if err != nil {
		writeProblem(writer, http.StatusUnprocessableEntity, "person_invalid", err.Error())
		return
	}
	server.actionEvent(request).Str("person_id", person.ID).Msg("person created")
	writeJSON(writer, http.StatusCreated, person)
}

func (server *Server) deletePerson(writer http.ResponseWriter, request *http.Request) {
	personID := chi.URLParam(request, "id")
	startedAt := time.Now()
	server.actionEvent(request).Str("person_id", personID).Msg("person removal started")
	remove := func() error { return server.people.Delete(request.Context(), personID) }
	if server.inventory != nil {
		removeData := remove
		remove = func() error { return server.inventory.RunIfIdle(removeData) }
	}
	if server.sync != nil {
		// Sync operations take their lock before the inventory scan lock; keep that order to avoid deadlocks.
		removeIfInventoryIdle := remove
		remove = func() error { return server.sync.RunIfIdle(removeIfInventoryIdle) }
	}
	if err := remove(); err != nil {
		if errors.Is(err, syncdomain.ErrBusy) {
			server.actionEvent(request).Str("person_id", personID).Msg("person removal blocked by synchronization")
			writeProblem(writer, http.StatusConflict, "sync_in_progress", "Wait for the synchronization to finish, then remove this Person.")
			return
		}
		if errors.Is(err, inventory.ErrScanInProgress) {
			server.actionEvent(request).Str("person_id", personID).Msg("person removal blocked by inventory scan")
			writeProblem(writer, http.StatusConflict, "inventory_scan_in_progress", "Wait for the inventory scan to finish, then remove this Person.")
			return
		}
		if errors.Is(err, people.ErrNotFound) {
			writeProblem(writer, http.StatusNotFound, "person_not_found", "The Person does not exist.")
			return
		}
		server.internalError(writer, request, err)
		return
	}
	server.actionEvent(request).Str("person_id", personID).Int64("duration_ms", time.Since(startedAt).Milliseconds()).Msg("person removed")
	writer.WriteHeader(http.StatusNoContent)
}

func (server *Server) createMapping(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		RemoteAccountID string `json:"remote_account_id"`
	}
	if err := readJSON(request, &input); err != nil {
		writeProblem(writer, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	mapping, err := server.people.MapAccount(request.Context(), chi.URLParam(request, "id"), input.RemoteAccountID)
	if err != nil {
		switch {
		case errors.Is(err, people.ErrAccountMapped):
			writeProblem(writer, http.StatusConflict, "account_already_mapped", "This remote account already belongs to a Person.")
		case errors.Is(err, people.ErrDuplicateProvider):
			writeProblem(writer, http.StatusConflict, "connection_already_mapped", "This Person already has an account from that connection.")
		default:
			writeProblem(writer, http.StatusUnprocessableEntity, "mapping_failed", err.Error())
		}
		return
	}
	server.actionEvent(request).
		Str("person_id", mapping.PersonID).
		Str("mapping_id", mapping.ID).
		Str("account_id", mapping.Account.ID).
		Msg("person account mapped")
	writeJSON(writer, http.StatusCreated, mapping)
}

func (server *Server) deleteMapping(writer http.ResponseWriter, request *http.Request) {
	personID := chi.URLParam(request, "id")
	mappingID := chi.URLParam(request, "mappingID")
	if err := server.people.UnmapAccount(request.Context(), personID, mappingID); err != nil {
		if errors.Is(err, people.ErrNotFound) {
			writeProblem(writer, http.StatusNotFound, "mapping_not_found", "The account mapping does not exist.")
			return
		}
		server.internalError(writer, request, err)
		return
	}
	server.actionEvent(request).Str("person_id", personID).Str("mapping_id", mappingID).Msg("person account unmapped")
	writer.WriteHeader(http.StatusNoContent)
}
