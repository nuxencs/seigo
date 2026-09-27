package httpapi

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/nuxencs/seigo/internal/inventory"
)

func (server *Server) dismissMatchCandidate(writer http.ResponseWriter, request *http.Request) {
	server.setMatchDismissed(writer, request, true)
}

func (server *Server) restoreMatchCandidate(writer http.ResponseWriter, request *http.Request) {
	server.setMatchDismissed(writer, request, false)
}

func (server *Server) setMatchDismissed(writer http.ResponseWriter, request *http.Request, dismissed bool) {
	id := chi.URLParam(request, "id")
	if err := server.inventory.SetDismissed(request.Context(), id, dismissed); err != nil {
		if errors.Is(err, inventory.ErrCandidateNotFound) {
			writeProblem(writer, http.StatusNotFound, "candidate_not_found", "The match candidate does not exist.")
		} else {
			server.internalError(writer, request, err)
		}
		return
	}
	server.actionEvent(request).Str("candidate_id", id).Bool("dismissed", dismissed).Msg("match review decision saved")
	writer.WriteHeader(http.StatusNoContent)
}
