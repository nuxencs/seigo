package httpapi

import (
	"errors"
	"net/http"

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
	view, err := server.inventory.View(request.Context())
	if err != nil {
		server.internalError(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusOK, view)
}

func (server *Server) scanInventory(writer http.ResponseWriter, request *http.Request) {
	view, err := server.inventory.Scan(request.Context())
	if err != nil {
		writeProblem(writer, http.StatusUnprocessableEntity, "inventory_scan_failed", err.Error())
		return
	}
	writeJSON(writer, http.StatusOK, view)
}

func (server *Server) approveMatchCandidate(writer http.ResponseWriter, request *http.Request) {
	view, err := server.inventory.Approve(request.Context(), request.PathValue("id"))
	if err != nil {
		if errors.Is(err, inventory.ErrCandidateNotFound) {
			writeProblem(writer, http.StatusNotFound, "candidate_not_found", "The match candidate does not exist.")
			return
		}
		server.internalError(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusOK, view)
}

func (server *Server) syncView(writer http.ResponseWriter, request *http.Request) {
	view, err := server.sync.View(request.Context())
	if err != nil {
		server.internalError(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusOK, view)
}

func (server *Server) previewInitialSync(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		BaselineAccountID string `json:"baseline_account_id"`
	}
	if err := readJSON(request, &input); err != nil {
		writeProblem(writer, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	plan, err := server.sync.Preview(request.Context(), request.PathValue("id"), input.BaselineAccountID)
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
	writeJSON(writer, http.StatusCreated, plan)
}

func (server *Server) applySyncPlan(writer http.ResponseWriter, request *http.Request) {
	plan, err := server.sync.Apply(request.Context(), request.PathValue("id"))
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
	report, err := server.sync.ResolveConflict(request.Context(), request.PathValue("id"), input.ObservationID)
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
		Kind    providers.Kind `json:"kind"`
		Name    string         `json:"name"`
		BaseURL string         `json:"base_url"`
		Token   string         `json:"token"`
	}
	if err := readJSON(request, &input); err != nil {
		writeProblem(writer, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	connection, err := server.connections.Create(request.Context(), connections.CreateInput{
		Kind: input.Kind, Name: input.Name, BaseURL: input.BaseURL, Token: input.Token,
	})
	if err != nil {
		server.writeConnectionError(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusCreated, connection)
}

func (server *Server) refreshConnection(writer http.ResponseWriter, request *http.Request) {
	connection, err := server.connections.Refresh(request.Context(), request.PathValue("id"))
	if err != nil {
		server.writeConnectionError(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusOK, connection)
}

func (server *Server) deleteConnection(writer http.ResponseWriter, request *http.Request) {
	if err := server.connections.Delete(request.Context(), request.PathValue("id")); err != nil {
		if errors.Is(err, connections.ErrNotFound) {
			writeProblem(writer, http.StatusNotFound, "connection_not_found", "The connection does not exist.")
			return
		}
		server.internalError(writer, request, err)
		return
	}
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
	account, err := server.connections.ProvisionAccountCredential(request.Context(), request.PathValue("id"), input.PIN)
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

func (server *Server) listPeople(writer http.ResponseWriter, request *http.Request) {
	items, err := server.people.List(request.Context())
	if err != nil {
		server.internalError(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"people": items})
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
	writeJSON(writer, http.StatusCreated, person)
}

func (server *Server) deletePerson(writer http.ResponseWriter, request *http.Request) {
	if err := server.people.Delete(request.Context(), request.PathValue("id")); err != nil {
		if errors.Is(err, people.ErrNotFound) {
			writeProblem(writer, http.StatusNotFound, "person_not_found", "The Person does not exist.")
			return
		}
		server.internalError(writer, request, err)
		return
	}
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
	mapping, err := server.people.MapAccount(request.Context(), request.PathValue("id"), input.RemoteAccountID)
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
	writeJSON(writer, http.StatusCreated, mapping)
}

func (server *Server) deleteMapping(writer http.ResponseWriter, request *http.Request) {
	if err := server.people.UnmapAccount(request.Context(), request.PathValue("id"), request.PathValue("mappingID")); err != nil {
		if errors.Is(err, people.ErrNotFound) {
			writeProblem(writer, http.StatusNotFound, "mapping_not_found", "The account mapping does not exist.")
			return
		}
		server.internalError(writer, request, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}
