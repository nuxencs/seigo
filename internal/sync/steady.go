package sync

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/nuxencs/seigo/internal/id"
	"github.com/nuxencs/seigo/internal/inventory"
	"github.com/nuxencs/seigo/internal/logging"
	"github.com/nuxencs/seigo/internal/providers"
)

const (
	clockSkewWindow = 2 * time.Minute
)

var ErrConflictNotFound = errors.New("playback conflict not found")

func (service *Service) Reconcile(ctx context.Context) (ReconcileReport, error) {
	service.operationMu.Lock()
	defer service.operationMu.Unlock()
	return service.reconcile(ctx)
}

// ReconcilePoll performs a lightweight active-playback poll and reconciles only
// changed or pending groups, falling back to a full reconciliation when any
// library required a full scan.
func (service *Service) ReconcilePoll(ctx context.Context) (ReconcileReport, error) {
	service.operationMu.Lock()
	defer service.operationMu.Unlock()
	poll, err := service.inventory.PollPlayback(ctx)
	if err != nil {
		return ReconcileReport{ScanMode: "poll"}, err
	}
	if poll.FullReconcile {
		previous, err := service.repository.LatestObservedBySource(ctx)
		if err != nil {
			return ReconcileReport{ScanMode: "full", FallbackReason: poll.FallbackReason}, err
		}
		view, err := service.inventory.PlaybackView(ctx, "")
		if err != nil {
			return ReconcileReport{ScanMode: "full", FallbackReason: poll.FallbackReason}, err
		}
		view.Issues = poll.Issues
		report, err := service.reconcileView(ctx, previous, view)
		report.ScanMode = "full"
		report.FallbackReason = poll.FallbackReason
		return report, err
	}
	groupSet := make(map[inventory.PlaybackGroupKey]struct{}, len(poll.ChangedGroups))
	for _, group := range poll.ChangedGroups {
		if group.PersonID != "" && group.CanonicalID != "" {
			groupSet[group] = struct{}{}
		}
	}
	pendingGroups, err := service.repository.PendingPropagationGroups(ctx)
	if err != nil {
		return ReconcileReport{ScanMode: "poll"}, err
	}
	for _, group := range pendingGroups {
		if group.PersonID != "" && group.CanonicalID != "" {
			groupSet[group] = struct{}{}
		}
	}
	if len(groupSet) == 0 {
		return ReconcileReport{
			ScanMode:     "poll",
			CheckedItems: poll.CheckedItems,
			Failed:       len(poll.Issues),
			Issues:       append([]inventory.ScanIssue(nil), poll.Issues...),
		}, nil
	}
	groups := make([]inventory.PlaybackGroupKey, 0, len(groupSet))
	for group := range groupSet {
		groups = append(groups, group)
	}
	view, err := service.inventory.PlaybackViewForGroups(ctx, groups)
	if err != nil {
		return ReconcileReport{ScanMode: "poll"}, err
	}
	view.Issues = poll.Issues
	sourceIDs := make([]string, 0, len(view.Items))
	for _, item := range view.Items {
		sourceIDs = append(sourceIDs, item.ID)
	}
	previous, err := service.repository.LatestObservedForSources(ctx, sourceIDs)
	if err != nil {
		return ReconcileReport{ScanMode: "poll"}, err
	}
	report, err := service.reconcileView(ctx, previous, view)
	report.ScanMode = "poll"
	if poll.CheckedItems > report.CheckedItems {
		report.CheckedItems = poll.CheckedItems
	}
	return report, err
}

func (service *Service) reconcile(ctx context.Context) (ReconcileReport, error) {
	previous, err := service.repository.LatestObservedBySource(ctx)
	if err != nil {
		return ReconcileReport{}, err
	}
	view, err := service.inventory.ScanPlayback(ctx)
	if err != nil {
		return ReconcileReport{}, err
	}
	report, err := service.reconcileView(ctx, previous, view)
	report.ScanMode = "full"
	return report, err
}

func (service *Service) ReconcileWebhook(ctx context.Context, hint PlaybackRefreshHint) (ReconcileReport, error) {
	return service.ReconcileWebhooks(ctx, []PlaybackRefreshHint{hint})
}

func (service *Service) ReconcileWebhooks(ctx context.Context, hints []PlaybackRefreshHint) (ReconcileReport, error) {
	service.operationMu.Lock()
	defer service.operationMu.Unlock()
	logger := logging.FromContext(ctx, service.logger)
	groupSet := make(map[inventory.PlaybackGroupKey]struct{}, len(hints))
	for _, hint := range hints {
		result, err := service.inventory.RefreshPlayback(ctx, inventory.PlaybackRefreshRequest{
			ConnectionID: hint.ConnectionID, AccountRemoteID: hint.AccountRemoteID,
			AccountName: hint.AccountName, RemoteItemID: hint.RemoteItemID,
		})
		if err != nil {
			return ReconcileReport{ScanMode: "targeted"}, err
		}
		if !result.Updated {
			logger.Info().Str("scan_mode", "full").Str("fallback_reason", result.Reason).
				Str("connection_id", hint.ConnectionID).Str("provider", string(result.ProviderKind)).Msg("webhook refresh fell back to inventory scan")
			report, err := service.reconcile(ctx)
			report.FallbackReason = result.Reason
			return report, err
		}
		if result.PersonID != "" && result.CanonicalID != "" {
			groupSet[inventory.PlaybackGroupKey{PersonID: result.PersonID, CanonicalID: result.CanonicalID}] = struct{}{}
		}
	}
	pendingGroups, err := service.repository.PendingPropagationGroups(ctx)
	if err != nil {
		return ReconcileReport{ScanMode: "targeted"}, err
	}
	for _, group := range pendingGroups {
		if group.PersonID != "" && group.CanonicalID != "" {
			groupSet[group] = struct{}{}
		}
	}
	if len(groupSet) == 0 {
		return ReconcileReport{ScanMode: "targeted"}, nil
	}
	groups := make([]inventory.PlaybackGroupKey, 0, len(groupSet))
	for group := range groupSet {
		groups = append(groups, group)
	}
	view, err := service.inventory.PlaybackViewForGroups(ctx, groups)
	if err != nil {
		return ReconcileReport{ScanMode: "targeted"}, err
	}
	sourceIDs := make([]string, 0, len(view.Items))
	for _, item := range view.Items {
		sourceIDs = append(sourceIDs, item.ID)
	}
	previous, err := service.repository.LatestObservedForSources(ctx, sourceIDs)
	if err != nil {
		return ReconcileReport{ScanMode: "targeted"}, err
	}
	report, err := service.reconcileView(ctx, previous, view)
	report.ScanMode = "targeted"
	return report, err
}

func (service *Service) reconcileView(ctx context.Context, previous map[string]Observation, view inventory.PlaybackView) (ReconcileReport, error) {
	propagation := newPropagationRun(ctx, service, "reconciliation")
	defer propagation.finish()
	peopleList, err := service.people.List(ctx)
	if err != nil {
		return ReconcileReport{}, err
	}
	initialized := make(map[string]bool, len(peopleList))
	for _, person := range peopleList {
		initialized[person.ID] = person.InitializedAt != nil
	}
	now := service.now().UTC()
	report := ReconcileReport{Failed: len(view.Issues), Issues: append([]inventory.ScanIssue(nil), view.Issues...)}
	affected := make(map[string]inventory.PlaybackItem)
	destinations := make(map[string][]inventory.PlaybackItem)
	pending := make(map[string]inventory.PlaybackItem)
	for _, item := range view.Items {
		if !view.Available(item) || !initialized[item.PersonID] || item.CanonicalID == "" ||
			(item.MatchStatus != inventory.MatchAutomatic && item.MatchStatus != inventory.MatchManual) {
			continue
		}
		report.CheckedItems++
		groupKey := playbackGroupKey(item.PersonID, item.CanonicalID)
		destinations[groupKey] = append(destinations[groupKey], item)
		prior, hasPrior := previous[item.ID]
		changed := hasPrior && !playbackEqual(prior.Playback, item.Playback)
		if hasPrior && !changed {
			if prior.ExplicitAction {
				pending[groupKey] = item
			}
			continue
		}
		explicit := changed
		provenance := "inventory reconciliation"
		if changed {
			// A provider can report our write after the next scheduled poll.
			echoSince := prior.ObservedAt
			echo, echoErr := service.repository.RecentOutboundMatch(ctx, item.ID, item.Playback, echoSince)
			if echoErr != nil {
				return report, echoErr
			}
			if echo {
				explicit = false
				provenance = "confirmed outbound echo"
			}
		}
		actionAt := now
		quality := "observed"
		if explicit && !item.Playback.LastPlayedAt.IsZero() {
			actionAt = item.Playback.LastPlayedAt
			quality = "provider"
		}
		fingerprint := id.Derive("playback-observation", item.ID, string(item.Playback.Status),
			strconv.FormatInt(item.Playback.PositionMS, 10), strconv.FormatInt(item.Playback.DurationMS, 10),
			strconv.FormatInt(item.Playback.LastPlayedAt.Unix(), 10))
		if changed {
			fingerprint = id.Derive("playback-transition", prior.ID, fingerprint)
		}
		observation := Observation{
			ID: id.Derive("observation", fingerprint), PersonID: item.PersonID, CanonicalID: item.CanonicalID,
			AccountItemID: item.ID, RemoteAccountID: item.RemoteAccountID, ProviderKind: item.ProviderKind,
			EventKind: "observed", Playback: item.Playback, ObservedAt: now, ActionAt: actionAt,
			TimeQuality: quality, ExplicitAction: explicit, Provenance: provenance, Fingerprint: fingerprint,
		}
		inserted, err := service.repository.RecordObservation(ctx, observation)
		if err != nil {
			return report, err
		}
		if inserted {
			report.Observed++
			previous[item.ID] = observation
			affected[groupKey] = item
		}
	}
	for groupKey, item := range pending {
		if playbackStatesDiffer(destinations[groupKey]) {
			affected[groupKey] = item
		}
	}

	propagationBatches := make([]propagationBatch, 0, len(affected))
	for groupKey, item := range affected {
		open, err := service.repository.OpenConflictForCanonical(ctx, item.PersonID, item.CanonicalID)
		if err != nil {
			return report, err
		}
		if open {
			conflict, err := service.repository.OpenPlaybackConflict(ctx, item.PersonID, item.CanonicalID)
			if err != nil {
				return report, err
			}
			winner, advance := forwardConflictAdvance(conflict, previous)
			if advance && conflictAccountsAvailable(conflict, view) {
				unchanged, err := service.conflictPeerUnchanged(ctx, conflict, winner, previous, view)
				if err != nil {
					return report, err
				}
				advance = unchanged
			} else {
				advance = false
			}
			if advance {
				partial, err := propagation.propagateItems(ctx, winner, destinations[groupKey])
				if err != nil {
					return report, err
				}
				report.Writes += partial.Writes
				report.Active += partial.Active
				report.Failed += partial.Failed
				report.Issues = append(report.Issues, partial.Issues...)
				if partial.Failed == 0 && partial.Active == 0 {
					if err := service.repository.SavePlaybackProjection(ctx, winner, now); err != nil {
						return report, err
					}
					if err := service.repository.ResolvePlaybackConflict(ctx, conflict.ID, winner.ID, now); err != nil {
						return report, err
					}
					report.ResolvedConflicts++
					logger := logging.FromContext(ctx, service.logger)
					logger.Info().Str("conflict_id", conflict.ID).Str("observation_id", winner.ID).
						Str("reason", "forward_advance").Msg("playback conflict superseded")
					continue
				}
			}
			report.Conflicts++
			report.ExistingConflicts++
			continue
		}
		observations, err := service.repository.LatestExplicitObservations(ctx, item.PersonID, item.CanonicalID, 12)
		if err != nil {
			return report, err
		}
		latestByAccount := make([]Observation, 0, 2)
		seenAccounts := make(map[string]bool)
		for _, observation := range observations {
			if seenAccounts[observation.RemoteAccountID] {
				continue
			}
			seenAccounts[observation.RemoteAccountID] = true
			latestByAccount = append(latestByAccount, observation)
			if len(latestByAccount) == 2 {
				break
			}
		}
		if len(latestByAccount) == 0 {
			continue
		}
		winner := latestByAccount[0]
		if len(latestByAccount) > 1 && playbackCompetes(winner.Playback, latestByAccount[1].Playback) &&
			absoluteDuration(winner.ActionAt.Sub(latestByAccount[1].ActionAt)) <= clockSkewWindow {
			left, right := latestByAccount[0], latestByAccount[1]
			if left.ID > right.ID {
				left, right = right, left
			}
			conflict := Conflict{
				ID:       id.Derive("playback-conflict", item.PersonID, item.CanonicalID, left.ID, right.ID),
				PersonID: item.PersonID, CanonicalID: item.CanonicalID, Left: left, Right: right,
				Reason: "Contradictory actions fall within the clock-skew window", Status: "open", CreatedAt: now,
			}
			if err := service.repository.CreatePlaybackConflict(ctx, conflict); err != nil {
				return report, err
			}
			report.Conflicts++
			report.NewConflicts++
			logger := logging.FromContext(ctx, service.logger)
			logger.Warn().Str("conflict_id", conflict.ID).Str("person_id", conflict.PersonID).
				Str("canonical_id", conflict.CanonicalID).Str("reason", conflict.Reason).Msg("playback conflict created")
			continue
		}
		if err := service.repository.SavePlaybackProjection(ctx, winner, now); err != nil {
			return report, err
		}
		propagation.prefetchSessions(ctx, winner, destinations[groupKey])
		propagationBatches = append(propagationBatches, propagationBatch{winner: winner, items: destinations[groupKey]})
	}
	partial, err := propagation.propagateBatches(ctx, propagationBatches)
	if err != nil {
		return report, err
	}
	report.Writes += partial.Writes
	report.Active += partial.Active
	report.Failed += partial.Failed
	report.Issues = append(report.Issues, partial.Issues...)
	return report, nil
}

func (service *Service) propagate(ctx context.Context, winner Observation, view inventory.PlaybackView) (ReconcileReport, error) {
	items := make([]inventory.PlaybackItem, 0)
	for _, item := range view.Items {
		if view.Available(item) && item.PersonID == winner.PersonID && item.CanonicalID == winner.CanonicalID &&
			(item.MatchStatus == inventory.MatchAutomatic || item.MatchStatus == inventory.MatchManual) {
			items = append(items, item)
		}
	}
	return service.propagateItems(ctx, winner, items)
}

func (service *Service) propagateItems(ctx context.Context, winner Observation, items []inventory.PlaybackItem) (ReconcileReport, error) {
	propagation := newPropagationRun(ctx, service, "reconciliation")
	defer propagation.finish()
	return propagation.propagateItems(ctx, winner, items)
}

func playbackGroupKey(personID, canonicalID string) string {
	return personID + "\x00" + canonicalID
}

func playbackStatesDiffer(items []inventory.PlaybackItem) bool {
	if len(items) < 2 {
		return false
	}
	baseline := items[0].Playback
	for _, item := range items[1:] {
		if !playbackEqual(baseline, item.Playback) {
			return true
		}
	}
	return false
}

func playbackCompetes(left, right providers.Playback) bool {
	if left.Status != right.Status {
		return true
	}
	if left.Status != providers.PlaybackInProgress {
		return false
	}
	return absoluteDuration(time.Duration(left.PositionMS-right.PositionMS)*time.Millisecond) > 30*time.Second
}

func absoluteDuration(value time.Duration) time.Duration {
	if value < 0 {
		return -value
	}
	return value
}
