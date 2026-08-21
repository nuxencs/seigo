package httpapi

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/nuxencs/seigo/internal/automation"
	"github.com/nuxencs/seigo/internal/inventory"
	"github.com/nuxencs/seigo/internal/people"
	syncdomain "github.com/nuxencs/seigo/internal/sync"
)

type activityItem struct {
	ID       string    `json:"id"`
	Kind     string    `json:"kind"`
	State    string    `json:"state"`
	Title    string    `json:"title"`
	Detail   string    `json:"detail"`
	At       time.Time `json:"at"`
	PersonID string    `json:"person_id,omitempty"`
}

func (server *Server) activity(writer http.ResponseWriter, request *http.Request) {
	items, err := server.activityFeed(request, 200)
	if err != nil {
		server.internalError(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"activity": items})
}

func (server *Server) activityFeed(request *http.Request, limit int) ([]activityItem, error) {
	ctx := request.Context()
	inventoryView := inventory.View{}
	if server.inventory != nil {
		view, err := server.inventory.View(ctx)
		if err != nil {
			return nil, err
		}
		inventoryView = view
	}
	peopleList := []people.Person{}
	if server.people != nil {
		items, err := server.people.List(ctx)
		if err != nil {
			return nil, err
		}
		peopleList = items
	}
	syncView := syncdomain.View{}
	if server.sync != nil {
		view, err := server.sync.View(ctx)
		if err != nil {
			return nil, err
		}
		syncView = view
	}
	automationView := automation.View{}
	if server.automation != nil {
		view, err := server.automation.View(ctx)
		if err != nil {
			return nil, err
		}
		automationView = view
	}

	titleBySource := make(map[string]string, len(inventoryView.Items))
	titleByCanonical := make(map[string]string, len(inventoryView.Items))
	for _, item := range inventoryView.Items {
		title := item.Title
		if item.MediaType == "episode" && item.SeriesTitle != "" {
			title = fmt.Sprintf("%s S%02dE%02d", item.SeriesTitle, item.SeasonNumber, item.EpisodeNumber)
		}
		titleBySource[item.ID] = title
		if item.CanonicalID != "" {
			titleByCanonical[item.CanonicalID] = title
		}
	}
	personByID := make(map[string]string, len(peopleList))
	for _, person := range peopleList {
		personByID[person.ID] = person.Name
	}

	items := make([]activityItem, 0, len(syncView.Observations)+len(syncView.Conflicts)+len(inventoryView.Candidates)+len(automationView.Runs))
	for _, candidate := range inventoryView.Candidates {
		if candidate.Status != inventory.MatchConflict || candidate.Left == nil || candidate.Right == nil {
			continue
		}
		at := candidate.Left.ScannedAt
		if candidate.Right.ScannedAt.After(at) {
			at = candidate.Right.ScannedAt
		}
		title := candidate.Left.Title
		if candidate.Left.MediaType == "episode" && candidate.Left.SeriesTitle != "" {
			title = fmt.Sprintf("%s S%02dE%02d", candidate.Left.SeriesTitle, candidate.Left.SeasonNumber, candidate.Left.EpisodeNumber)
		}
		items = append(items, activityItem{
			ID: candidate.ID, Kind: "conflict", State: "blocked", Title: title + " identity is blocked",
			Detail: strings.Join(nonEmptyStrings(personByID[candidate.PersonID], candidate.Reason), " · "),
			At:     at, PersonID: candidate.PersonID,
		})
	}
	for _, observation := range syncView.Observations {
		title := firstActivityLabel(titleBySource[observation.SourceItemID], titleByCanonical[observation.CanonicalID], "Matched media")
		verb := "observed as"
		state := "observation"
		if observation.EventKind == "outbound" {
			verb = "written as"
			state = "write"
		}
		detail := strings.Join(nonEmptyStrings(personByID[observation.PersonID], string(observation.ProviderKind), observation.Provenance), " · ")
		items = append(items, activityItem{
			ID: observation.ID, Kind: "playback", State: state,
			Title:  title + " " + verb + " " + strings.ReplaceAll(string(observation.Playback.Status), "_", " "),
			Detail: detail, At: observation.ObservedAt, PersonID: observation.PersonID,
		})
	}
	for _, conflict := range syncView.Conflicts {
		if conflict.Status != "open" {
			continue
		}
		title := firstActivityLabel(titleByCanonical[conflict.CanonicalID], "Matched media")
		items = append(items, activityItem{
			ID: conflict.ID, Kind: "conflict", State: "blocked", Title: title + " needs a decision",
			Detail: strings.Join(nonEmptyStrings(personByID[conflict.PersonID], conflict.Reason), " · "),
			At:     conflict.CreatedAt, PersonID: conflict.PersonID,
		})
	}
	for _, run := range automationView.Runs {
		detail := fmt.Sprintf("%d writes · %d conflicts", run.Writes, run.Conflicts)
		if run.ErrorMessage != "" {
			detail = run.ErrorMessage
		}
		items = append(items, activityItem{
			ID: run.ID, Kind: "run", State: run.State,
			Title:  strings.ReplaceAll(string(run.Trigger), "_", " ") + " synchronization " + run.State,
			Detail: detail, At: run.StartedAt,
		})
	}
	sort.Slice(items, func(left, right int) bool { return items[left].At.After(items[right].At) })
	if len(items) > limit {
		items = items[:limit]
	}
	return items, nil
}

func firstActivityLabel(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return "Activity"
}

func nonEmptyStrings(values ...string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value != "" {
			result = append(result, value)
		}
	}
	return result
}
