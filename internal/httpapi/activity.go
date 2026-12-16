package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/nuxencs/seigo/internal/automation"
	"github.com/nuxencs/seigo/internal/inventory"
	"github.com/nuxencs/seigo/internal/people"
	"github.com/nuxencs/seigo/internal/storage"
	syncdomain "github.com/nuxencs/seigo/internal/sync"
)

type activityItem struct {
	Facts       []activityFact `json:"facts,omitempty"`
	ID          string         `json:"id"`
	Kind        string         `json:"kind"`
	State       string         `json:"state"`
	Title       string         `json:"title"`
	Detail      string         `json:"detail"`
	Diagnostic  string         `json:"diagnostic,omitempty"`
	At          time.Time      `json:"at"`
	PersonID    string         `json:"person_id,omitempty"`
	sourceID    string
	canonicalID string
	titleSuffix string
}

const (
	defaultActivityPageSize = 50
	maximumActivityPageSize = 200
)

type activityQuery struct {
	Kind      string
	Offset    int
	Limit     int
	SkipCount bool
}

type activityPagination struct {
	Offset  int  `json:"offset"`
	Limit   int  `json:"limit"`
	Total   int  `json:"total"`
	HasMore bool `json:"has_more"`
}

type activityPage struct {
	Items      []activityItem     `json:"activity"`
	Pagination activityPagination `json:"pagination"`
}

func (server *Server) activity(writer http.ResponseWriter, request *http.Request) {
	offset, err := nonNegativeQueryInt(request, "offset", 0)
	if err != nil {
		writeProblem(writer, http.StatusBadRequest, "invalid_pagination", "offset must be a non-negative integer")
		return
	}
	limit, err := nonNegativeQueryInt(request, "limit", defaultActivityPageSize)
	if err != nil {
		writeProblem(writer, http.StatusBadRequest, "invalid_pagination", err.Error())
		return
	}
	if limit <= 0 {
		limit = defaultActivityPageSize
	}
	if limit > maximumActivityPageSize {
		limit = maximumActivityPageSize
	}
	kind := request.URL.Query().Get("kind")
	if kind == "" {
		kind = "all"
	}
	if kind != "all" && kind != "playback" && kind != "conflict" && kind != "run" {
		writeProblem(writer, http.StatusBadRequest, "invalid_activity_filter", "kind must be all, playback, conflict, or run")
		return
	}
	page, err := server.activityFeed(request, activityQuery{Kind: kind, Offset: offset, Limit: limit})
	if err != nil {
		server.internalError(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusOK, page)
}

func (server *Server) activityFeed(request *http.Request, query activityQuery) (activityPage, error) {
	if server.store != nil {
		return server.storedActivityFeed(request.Context(), query)
	}
	ctx := request.Context()
	fetchLimit := query.Offset + query.Limit + 1
	includePlayback := query.Kind == "all" || query.Kind == "playback"
	includeConflicts := query.Kind == "all" || query.Kind == "conflict"
	includeRuns := query.Kind == "all" || query.Kind == "run" || query.Kind == "conflict"
	inventoryConflicts := []inventory.Candidate{}
	if includeConflicts && server.inventory != nil {
		items, err := server.inventory.RecentConflicts(ctx, fetchLimit)
		if err != nil {
			return activityPage{}, err
		}
		inventoryConflicts = items
	}
	peopleList := []people.Person{}
	if (includePlayback || includeConflicts) && server.people != nil {
		items, err := server.people.List(ctx)
		if err != nil {
			return activityPage{}, err
		}
		peopleList = items
	}
	syncView := syncdomain.View{}
	if (includePlayback || includeConflicts) && server.sync != nil {
		view, err := server.sync.RecentActivity(ctx, fetchLimit)
		if err != nil {
			return activityPage{}, err
		}
		syncView = view
	}
	automationRuns := []automation.Run{}
	if includeRuns && server.automation != nil {
		var runs []automation.Run
		var err error
		if query.Kind == "conflict" {
			runs, err = server.automation.RecentProblemRuns(ctx, fetchLimit)
		} else {
			runs, err = server.automation.RecentRuns(ctx, fetchLimit)
		}
		if err != nil {
			return activityPage{}, err
		}
		automationRuns = runs
	}

	personByID := make(map[string]string, len(peopleList))
	for _, person := range peopleList {
		personByID[person.ID] = person.Name
	}

	items := make([]activityItem, 0, len(syncView.Observations)+len(syncView.Conflicts)+len(inventoryConflicts)+len(automationRuns))
	for _, candidate := range inventoryConflicts {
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
			ID: candidate.ID, Kind: "conflict", State: "blocked", Title: title + " needs a match",
			Detail: candidate.Reason,
			At:     at,
		})
	}
	if includePlayback {
		for _, observation := range syncView.Observations {
			verb := "is"
			state := "observation"
			if observation.EventKind == "outbound" {
				verb = "was synced as"
				state = "write"
			}
			detail := strings.Join(nonEmptyStrings(personByID[observation.PersonID], string(observation.ProviderKind), playbackReason(observation.Provenance)), " · ")
			items = append(items, activityItem{
				ID: observation.ID, Kind: "playback", State: state, Facts: playbackFacts(observation), Diagnostic: observation.Provenance,
				Title:  "Matched media " + verb + " " + strings.ReplaceAll(string(observation.Playback.Status), "_", " "),
				Detail: detail, At: observation.ObservedAt, PersonID: observation.PersonID,
				sourceID: observation.AccountItemID, canonicalID: observation.CanonicalID,
				titleSuffix: " " + verb + " " + strings.ReplaceAll(string(observation.Playback.Status), "_", " "),
			})
		}
	}
	if includeConflicts {
		for _, conflict := range syncView.Conflicts {
			if conflict.Status != "open" {
				continue
			}
			items = append(items, activityItem{
				ID: conflict.ID, Kind: "conflict", State: "blocked", Title: "Matched media needs a decision",
				Detail: strings.Join(nonEmptyStrings(personByID[conflict.PersonID], conflict.Reason), " · "),
				At:     conflict.CreatedAt, PersonID: conflict.PersonID, canonicalID: conflict.CanonicalID,
				titleSuffix: " needs a decision",
			})
		}
	}
	if includeRuns {
		for _, run := range automationRuns {
			if query.Kind == "conflict" && run.State != "degraded" && run.State != "failed" {
				continue
			}
			items = append(items, runActivity(run))
		}
	}
	sort.Slice(items, func(left, right int) bool {
		if items[left].At.Equal(items[right].At) {
			return items[left].Kind+items[left].ID > items[right].Kind+items[right].ID
		}
		return items[left].At.After(items[right].At)
	})
	total := len(items)
	page := paginateActivity(items, query, total)
	if err := server.enrichActivityTitles(ctx, &page); err != nil {
		return activityPage{}, err
	}
	return page, nil
}

func (server *Server) storedActivityFeed(ctx context.Context, query activityQuery) (activityPage, error) {
	var references []storage.ActivityReference
	var total int
	var err error
	if query.SkipCount {
		references, err = server.store.ActivityRecent(ctx, query.Kind, query.Offset, query.Limit)
		total = len(references)
	} else {
		references, total, err = server.store.ActivityPage(ctx, query.Kind, query.Offset, query.Limit)
	}
	if err != nil {
		return activityPage{}, err
	}
	page := activityPage{
		Items: []activityItem{},
		Pagination: activityPagination{
			Offset: query.Offset, Limit: query.Limit, Total: total,
			HasMore: query.Offset+len(references) < total,
		},
	}
	if len(references) == 0 {
		return page, nil
	}

	candidateIDs := make([]string, 0)
	observationIDs := make([]string, 0)
	conflictIDs := make([]string, 0)
	runIDs := make([]string, 0)
	for _, reference := range references {
		switch reference.Source {
		case "match_conflict":
			candidateIDs = append(candidateIDs, reference.ID)
		case "observation":
			observationIDs = append(observationIDs, reference.ID)
		case "playback_conflict":
			conflictIDs = append(conflictIDs, reference.ID)
		case "run":
			runIDs = append(runIDs, reference.ID)
		}
	}
	candidates, err := server.store.ActivityMatchCandidates(ctx, candidateIDs)
	if err != nil {
		return activityPage{}, err
	}
	observations, err := server.store.ActivityObservations(ctx, observationIDs)
	if err != nil {
		return activityPage{}, err
	}
	conflicts, err := server.store.ActivityPlaybackConflicts(ctx, conflictIDs)
	if err != nil {
		return activityPage{}, err
	}
	runs, err := server.store.ActivityRuns(ctx, runIDs)
	if err != nil {
		return activityPage{}, err
	}

	personByID := map[string]string{}
	if (len(observations) > 0 || len(conflicts) > 0) && server.people != nil {
		peopleList, err := server.people.List(ctx)
		if err != nil {
			return activityPage{}, err
		}
		personByID = make(map[string]string, len(peopleList))
		for _, person := range peopleList {
			personByID[person.ID] = person.Name
		}
	}
	candidateByID := make(map[string]inventory.Candidate, len(candidates))
	for _, candidate := range candidates {
		candidateByID[candidate.ID] = candidate
	}
	conflictByID := make(map[string]syncdomain.Conflict, len(conflicts))
	for _, conflict := range conflicts {
		conflictByID[conflict.ID] = conflict
	}
	runByID := make(map[string]automation.Run, len(runs))
	for _, run := range runs {
		runByID[run.ID] = run
	}

	page.Items = make([]activityItem, 0, len(references))
	for _, reference := range references {
		switch reference.Source {
		case "match_conflict":
			candidate, ok := candidateByID[reference.ID]
			if !ok || candidate.Left == nil || candidate.Right == nil {
				continue
			}
			title := candidate.Left.Title
			if candidate.Left.MediaType == "episode" && candidate.Left.SeriesTitle != "" {
				title = fmt.Sprintf("%s S%02dE%02d", candidate.Left.SeriesTitle, candidate.Left.SeasonNumber, candidate.Left.EpisodeNumber)
			}
			page.Items = append(page.Items, activityItem{
				ID: candidate.ID, Kind: "conflict", State: "blocked", Title: title + " needs a match",
				Detail: candidate.Reason, At: reference.At,
			})
		case "observation":
			observation, ok := observations[reference.ID]
			if !ok {
				continue
			}
			verb := "is"
			state := "observation"
			if observation.EventKind == "outbound" {
				verb = "was synced as"
				state = "write"
			}
			suffix := " " + verb + " " + strings.ReplaceAll(string(observation.Playback.Status), "_", " ")
			page.Items = append(page.Items, activityItem{
				ID: observation.ID, Kind: "playback", State: state, Facts: playbackFacts(observation), Diagnostic: observation.Provenance, Title: "Matched media" + suffix,
				Detail: strings.Join(nonEmptyStrings(personByID[observation.PersonID], string(observation.ProviderKind), playbackReason(observation.Provenance)), " · "),
				At:     reference.At, PersonID: observation.PersonID, sourceID: observation.AccountItemID,
				canonicalID: observation.CanonicalID, titleSuffix: suffix,
			})
		case "playback_conflict":
			conflict, ok := conflictByID[reference.ID]
			if !ok {
				continue
			}
			page.Items = append(page.Items, activityItem{
				ID: conflict.ID, Kind: "conflict", State: "blocked", Title: "Matched media needs a decision",
				Detail: strings.Join(nonEmptyStrings(personByID[conflict.PersonID], conflict.Reason), " · "),
				At:     reference.At, PersonID: conflict.PersonID, canonicalID: conflict.CanonicalID,
				titleSuffix: " needs a decision",
			})
		case "run":
			run, ok := runByID[reference.ID]
			if !ok {
				continue
			}
			page.Items = append(page.Items, runActivity(run))
		}
	}
	if err := server.enrichActivityTitles(ctx, &page); err != nil {
		return activityPage{}, err
	}
	return page, nil
}

func (server *Server) enrichActivityTitles(ctx context.Context, page *activityPage) error {
	if server.inventory == nil || len(page.Items) == 0 {
		return nil
	}
	lookup := inventory.LookupRequest{}
	for _, item := range page.Items {
		if item.sourceID != "" {
			lookup.SourceIDs = append(lookup.SourceIDs, item.sourceID)
		}
		if item.canonicalID != "" {
			lookup.CanonicalIDs = append(lookup.CanonicalIDs, item.canonicalID)
		}
	}
	if len(lookup.SourceIDs) == 0 && len(lookup.CanonicalIDs) == 0 {
		return nil
	}
	inventoryItems, err := server.inventory.Lookup(ctx, lookup)
	if err != nil {
		return err
	}
	itemBySource := make(map[string]inventory.AccountItem, len(inventoryItems))
	titleBySource := make(map[string]string, len(inventoryItems))
	titleByCanonical := make(map[string]string, len(inventoryItems))
	for _, item := range inventoryItems {
		title := item.Title
		if item.MediaType == "episode" && item.SeriesTitle != "" {
			title = fmt.Sprintf("%s S%02dE%02d", item.SeriesTitle, item.SeasonNumber, item.EpisodeNumber)
		}
		itemBySource[item.ID] = item
		titleBySource[item.ID] = title
		if item.CanonicalID != "" {
			titleByCanonical[item.CanonicalID] = title
		}
	}
	for index := range page.Items {
		item := &page.Items[index]
		if item.titleSuffix == "" {
			continue
		}
		if source, ok := itemBySource[item.sourceID]; ok && item.Kind == "playback" {
			item.Facts = append([]activityFact{{"Person", source.PersonName}, {"Account", source.AccountName}, {"Server", source.ConnectionName}}, item.Facts...)
			item.Detail = strings.Join(nonEmptyStrings(source.PersonName, source.ConnectionName, source.AccountName, playbackReason(item.Diagnostic)), " · ")
		}
		item.Title = firstActivityLabel(titleBySource[item.sourceID], titleByCanonical[item.canonicalID], "Matched media") + item.titleSuffix
	}
	return nil
}

func activityCount(count int, singular string) string {
	label := singular
	if count != 1 {
		label += "s"
	}
	return fmt.Sprintf("%d %s", count, label)
}

func paginateActivity(items []activityItem, query activityQuery, total int) activityPage {
	page := activityPage{
		Items:      []activityItem{},
		Pagination: activityPagination{Offset: query.Offset, Limit: query.Limit, Total: total},
	}
	if query.Offset >= len(items) {
		return page
	}
	end := min(query.Offset+query.Limit, len(items))
	page.Items = items[query.Offset:end]
	page.Pagination.HasMore = query.Offset+len(page.Items) < total
	return page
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
