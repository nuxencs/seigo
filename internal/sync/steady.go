package sync

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/nuxencs/seigo/internal/id"
	"github.com/nuxencs/seigo/internal/inventory"
	"github.com/nuxencs/seigo/internal/providers"
)

const (
	clockSkewWindow = 2 * time.Minute
	echoWindow      = 10 * time.Minute
)

var ErrConflictNotFound = errors.New("playback conflict not found")

func (service *Service) Reconcile(ctx context.Context) (ReconcileReport, error) {
	previous, err := service.repository.LatestObservedBySource(ctx)
	if err != nil {
		return ReconcileReport{}, err
	}
	view, err := service.inventory.ScanPlayback(ctx)
	if err != nil {
		return ReconcileReport{}, err
	}
	return service.reconcileView(ctx, previous, view)
}

func (service *Service) ReconcileWebhook(ctx context.Context, hint PlaybackRefreshHint) (ReconcileReport, error) {
	updated, err := service.inventory.RefreshPlayback(ctx, inventory.PlaybackRefreshRequest{
		ConnectionID: hint.ConnectionID, AccountRemoteID: hint.AccountRemoteID,
		AccountName: hint.AccountName, RemoteItemID: hint.RemoteItemID,
	})
	if err != nil {
		return ReconcileReport{}, err
	}
	if !updated {
		return service.Reconcile(ctx)
	}
	previous, err := service.repository.LatestObservedBySource(ctx)
	if err != nil {
		return ReconcileReport{}, err
	}
	view, err := service.inventory.PlaybackView(ctx)
	if err != nil {
		return ReconcileReport{}, err
	}
	return service.reconcileView(ctx, previous, view)
}

func (service *Service) reconcileView(ctx context.Context, previous map[string]Observation, view inventory.PlaybackView) (ReconcileReport, error) {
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
		if changed && !prior.ExplicitAction {
			echoSince := now.Add(-echoWindow)
			if hasPrior && prior.ObservedAt.After(echoSince) {
				echoSince = prior.ObservedAt
			}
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
			affected[groupKey] = item
		}
	}
	for groupKey, item := range pending {
		if playbackStatesDiffer(destinations[groupKey]) {
			affected[groupKey] = item
		}
	}

	for groupKey, item := range affected {
		open, err := service.repository.OpenConflictForCanonical(ctx, item.PersonID, item.CanonicalID)
		if err != nil {
			return report, err
		}
		if open {
			report.Conflicts++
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
			continue
		}
		if err := service.repository.SavePlaybackProjection(ctx, winner, now); err != nil {
			return report, err
		}
		partial, err := service.propagateItems(ctx, winner, destinations[groupKey])
		if err != nil {
			return report, err
		}
		report.Writes += partial.Writes
		report.Active += partial.Active
		report.Failed += partial.Failed
		report.Issues = append(report.Issues, partial.Issues...)
	}
	return report, nil
}

func (service *Service) ResolveConflict(ctx context.Context, conflictID, observationID string) (ReconcileReport, error) {
	conflict, err := service.repository.PlaybackConflict(ctx, conflictID)
	if err != nil {
		return ReconcileReport{}, err
	}
	selected := conflict.Left
	if observationID == conflict.Right.ID {
		selected = conflict.Right
	} else if observationID != conflict.Left.ID {
		return ReconcileReport{}, errors.New("selected observation is not part of this conflict")
	}
	now := service.now().UTC()
	if err := service.repository.ResolvePlaybackConflict(ctx, conflict.ID, selected.ID, now); err != nil {
		return ReconcileReport{}, err
	}
	if err := service.repository.SavePlaybackProjection(ctx, selected, now); err != nil {
		return ReconcileReport{}, err
	}
	view, err := service.inventory.PlaybackView(ctx)
	if err != nil {
		return ReconcileReport{}, err
	}
	return service.propagate(ctx, selected, view)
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
	report := ReconcileReport{}
	activeByAccount := make(map[string]map[string]bool)
	failedAccounts := make(map[string]bool)
	for _, destination := range items {
		if failedAccounts[destination.RemoteAccountID] ||
			destination.RemoteAccountID == winner.RemoteAccountID ||
			(destination.MatchStatus != inventory.MatchAutomatic && destination.MatchStatus != inventory.MatchManual) ||
			playbackEqual(destination.Playback, winner.Playback) {
			continue
		}
		key := id.Derive("propagation", winner.ID, destination.ID)
		state, err := service.repository.PropagationState(ctx, key)
		if err != nil {
			return report, err
		}
		if state == "succeeded" {
			continue
		}
		connection, account, endpoint, err := service.connections.InventoryAccess(ctx, destination.RemoteAccountID)
		if err != nil {
			failedAccounts[destination.RemoteAccountID] = true
			report.Failed++
			report.Issues = append(report.Issues, inventory.ScanIssue{
				ConnectionID: destination.ConnectionID, ConnectionName: destination.ConnectionName,
				AccountID: destination.RemoteAccountID, AccountName: destination.AccountName,
				LibraryID: destination.LibraryID, Message: err.Error(),
			})
			continue
		}
		active, cached := activeByAccount[destination.RemoteAccountID]
		if !cached {
			reader, readerErr := service.providers.ActiveSessionReader(connection.Kind)
			if readerErr != nil {
				failedAccounts[destination.RemoteAccountID] = true
				report.Failed++
				report.Issues = append(report.Issues, inventory.ScanIssue{
					ConnectionID: connection.ID, ConnectionName: connection.Name,
					AccountID: account.ID, AccountName: account.Name,
					LibraryID: destination.LibraryID, Message: readerErr.Error(),
				})
				continue
			}
			active, err = reader.ActiveItemIDs(ctx, providers.ActiveSessionRequest{Endpoint: endpoint, AccountRemoteID: account.RemoteID, AccountName: account.Name})
			if err != nil {
				failedAccounts[destination.RemoteAccountID] = true
				report.Failed++
				report.Issues = append(report.Issues, inventory.ScanIssue{
					ConnectionID: connection.ID, ConnectionName: connection.Name,
					AccountID: account.ID, AccountName: account.Name,
					LibraryID: destination.LibraryID,
					Message:   fmt.Sprintf("read active %s sessions: %v", connection.Kind, err),
				})
				continue
			}
			activeByAccount[destination.RemoteAccountID] = active
		}
		now := service.now().UTC()
		if active[destination.RemoteID] {
			if err := service.repository.SavePropagation(ctx, key, winner, destination.ID, "active", "Destination item is in an active session", now, nil); err != nil {
				return report, err
			}
			report.Active++
			continue
		}
		writer, err := service.providers.StateWriter(connection.Kind)
		if err == nil {
			err = writer.WritePlaybackState(ctx, providers.StateWriteRequest{
				Endpoint: endpoint, AccountRemoteID: account.RemoteID, RemoteItemID: destination.RemoteID,
				PreviousStatus: destination.Playback.Status, Playback: winner.Playback,
			})
		}
		if err != nil {
			if saveErr := service.repository.SavePropagation(ctx, key, winner, destination.ID, "failed", err.Error(), now, nil); saveErr != nil {
				return report, saveErr
			}
			report.Failed++
			report.Issues = append(report.Issues, inventory.ScanIssue{
				ConnectionID: connection.ID, ConnectionName: connection.Name,
				AccountID: account.ID, AccountName: account.Name,
				LibraryID: destination.LibraryID, Message: err.Error(),
			})
			continue
		}
		outboundFingerprint := id.Derive("outbound-observation", key)
		outbound := Observation{
			ID: id.Derive("observation", outboundFingerprint), PersonID: winner.PersonID, CanonicalID: winner.CanonicalID,
			AccountItemID: destination.ID, RemoteAccountID: destination.RemoteAccountID, ProviderKind: destination.ProviderKind,
			EventKind: "outbound", Playback: winner.Playback, ObservedAt: now, ActionAt: now,
			TimeQuality: "outbound", ExplicitAction: false, Provenance: "propagated from observation " + winner.ID,
			Fingerprint: outboundFingerprint,
		}
		if err := service.repository.SavePropagation(ctx, key, winner, destination.ID, "succeeded", "", now, &outbound); err != nil {
			return report, err
		}
		report.Writes++
	}
	return report, nil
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
