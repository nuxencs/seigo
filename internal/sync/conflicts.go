package sync

import (
	"context"
	"errors"
	"fmt"

	"github.com/nuxencs/seigo/internal/id"
	"github.com/nuxencs/seigo/internal/inventory"
	"github.com/nuxencs/seigo/internal/logging"
	"github.com/nuxencs/seigo/internal/providers"
)

func forwardConflictAdvance(conflict Conflict, latest map[string]Observation) (Observation, bool) {
	for _, pair := range [][2]Observation{{conflict.Left, conflict.Right}, {conflict.Right, conflict.Left}} {
		before, other := pair[0], pair[1]
		current, exists := latest[before.AccountItemID]
		peer, peerExists := latest[other.AccountItemID]
		if !exists || !peerExists || current.ID == before.ID || !current.ExplicitAction ||
			!current.ObservedAt.After(conflict.CreatedAt) || current.ActionAt.Before(before.ActionAt) {
			continue
		}
		// A newer competing action still needs an operator decision.
		if !playbackEqual(peer.Playback, other.Playback) && !playbackEqual(peer.Playback, current.Playback) {
			continue
		}
		forward := before.Playback.Status != providers.PlaybackWatched && current.Playback.Status == providers.PlaybackWatched ||
			before.Playback.Status == providers.PlaybackInProgress && current.Playback.Status == providers.PlaybackInProgress &&
				current.Playback.PositionMS > before.Playback.PositionMS+1_000
		if forward {
			return current, true
		}
	}
	return Observation{}, false
}

func conflictAccountsAvailable(conflict Conflict, view inventory.PlaybackView) bool {
	found := 0
	for _, item := range view.Items {
		if item.ID == conflict.Left.AccountItemID || item.ID == conflict.Right.AccountItemID {
			if !view.Available(item) {
				return false
			}
			found++
		}
	}
	return found == 2
}

// A targeted webhook has not refreshed the other side of an open conflict.
func (service *Service) conflictPeerUnchanged(ctx context.Context, conflict Conflict, winner Observation, latest map[string]Observation, view inventory.PlaybackView) (bool, error) {
	peer := conflict.Left
	if peer.RemoteAccountID == winner.RemoteAccountID {
		peer = conflict.Right
	}
	for _, item := range view.Items {
		if item.ID != peer.AccountItemID {
			continue
		}
		_, account, _, err := service.connections.InventoryAccess(ctx, item.RemoteAccountID)
		if err != nil {
			return false, err
		}
		result, err := service.inventory.RefreshPlayback(ctx, inventory.PlaybackRefreshRequest{
			ConnectionID: item.ConnectionID, AccountRemoteID: account.RemoteID, RemoteItemID: item.RemoteID,
		})
		if err != nil || !result.Updated {
			return false, err
		}
		fresh, err := service.inventory.PlaybackViewForGroups(ctx, []inventory.PlaybackGroupKey{{PersonID: conflict.PersonID, CanonicalID: conflict.CanonicalID}})
		if err != nil {
			return false, err
		}
		for _, current := range fresh.Items {
			if current.ID == peer.AccountItemID {
				return playbackEqual(current.Playback, latest[peer.AccountItemID].Playback) || playbackEqual(current.Playback, winner.Playback), nil
			}
		}
	}
	return false, nil
}

func (service *Service) ResolveConflict(ctx context.Context, conflictID, observationID string) (ReconcileReport, error) {
	service.operationMu.Lock()
	defer service.operationMu.Unlock()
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
	if conflict.Status != "open" {
		return ReconcileReport{}, ErrConflictNotFound
	}
	groupKey := []inventory.PlaybackGroupKey{{PersonID: conflict.PersonID, CanonicalID: conflict.CanonicalID}}
	view, err := service.inventory.PlaybackViewForGroups(ctx, groupKey)
	if err != nil {
		return ReconcileReport{}, err
	}
	var source *inventory.PlaybackItem
	for index := range view.Items {
		item := &view.Items[index]
		if item.ID == selected.AccountItemID && item.RemoteAccountID == selected.RemoteAccountID && item.CanonicalID == conflict.CanonicalID {
			source = item
			break
		}
	}
	if source == nil {
		return ReconcileReport{}, errors.New("the selected account item is no longer available")
	}
	_, account, _, err := service.connections.InventoryAccess(ctx, source.RemoteAccountID)
	if err != nil {
		return ReconcileReport{}, err
	}
	refreshed, err := service.inventory.RefreshPlayback(ctx, inventory.PlaybackRefreshRequest{
		ConnectionID: source.ConnectionID, AccountRemoteID: account.RemoteID, RemoteItemID: source.RemoteID,
	})
	if err != nil {
		return ReconcileReport{}, fmt.Errorf("refresh selected account: %w", err)
	}
	if !refreshed.Updated {
		return ReconcileReport{}, fmt.Errorf("refresh selected account: %s", refreshed.Reason)
	}
	view, err = service.inventory.PlaybackViewForGroups(ctx, groupKey)
	if err != nil {
		return ReconcileReport{}, err
	}
	for _, item := range view.Items {
		if item.ID == selected.AccountItemID {
			selected.Playback = item.Playback
			break
		}
	}
	now := service.now().UTC()
	selected.ID, err = id.New()
	if err != nil {
		return ReconcileReport{}, err
	}
	selected.Fingerprint = selected.ID
	selected.ObservedAt, selected.ActionAt = now, now
	selected.ExplicitAction = true
	selected.TimeQuality, selected.Provenance = "observed", "conflict resolution"
	if _, err := service.repository.RecordObservation(ctx, selected); err != nil {
		return ReconcileReport{}, err
	}
	if err := service.repository.SavePlaybackProjection(ctx, selected, now); err != nil {
		return ReconcileReport{}, err
	}
	report, err := service.propagate(ctx, selected, view)
	if err != nil {
		return report, err
	}
	if report.Failed > 0 || report.Active > 0 {
		return report, errors.New("some accounts could not receive the current state; retry the conflict resolution")
	}
	if err := service.repository.ResolvePlaybackConflict(ctx, conflict.ID, selected.ID, now); err != nil {
		return report, err
	}
	logger := logging.FromContext(ctx, service.logger)
	logger.Info().
		Str("selected_observation_id", observationID).
		Str("conflict_id", conflict.ID).
		Str("observation_id", selected.ID).
		Int("writes", report.Writes).
		Int("active", report.Active).
		Int("failed", report.Failed).
		Msg("playback conflict resolved")
	return report, nil
}
