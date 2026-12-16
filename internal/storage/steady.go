package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	sq "github.com/Masterminds/squirrel"

	"github.com/nuxencs/seigo/internal/inventory"
	"github.com/nuxencs/seigo/internal/providers"
	syncdomain "github.com/nuxencs/seigo/internal/sync"
)

func (store *Store) LatestObservedBySource(ctx context.Context) (map[string]syncdomain.Observation, error) {
	query, args, err := store.observationSelect().Where(sq.Eq{"event_kind": "observed"}).
		Where("account_item_id IS NOT NULL").OrderBy("recorded_at_unix_nano DESC").ToSql()
	if err != nil {
		return nil, fmt.Errorf("build latest observations query: %w", err)
	}
	rows, err := store.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query latest observations: %w", err)
	}
	defer rows.Close()
	result := make(map[string]syncdomain.Observation)
	for rows.Next() {
		observation, err := scanObservation(rows)
		if err != nil {
			return nil, fmt.Errorf("scan latest observation: %w", err)
		}
		if observation.AccountItemID != "" {
			if _, exists := result[observation.AccountItemID]; !exists {
				result[observation.AccountItemID] = observation
			}
		}
	}
	return result, rows.Err()
}

// LatestObservedForSources returns the newest observed playback record for only
// the requested account items, avoiding a full scan of playback_observations.
func (store *Store) LatestObservedForSources(ctx context.Context, accountItemIDs []string) (map[string]syncdomain.Observation, error) {
	result := make(map[string]syncdomain.Observation, len(accountItemIDs))
	unique := uniqueStrings(accountItemIDs)
	if len(unique) == 0 {
		return result, nil
	}
	for start := 0; start < len(unique); start += 500 {
		end := min(start+500, len(unique))
		query, args, err := store.observationSelect().
			Where(sq.Eq{"account_item_id": unique[start:end], "event_kind": "observed"}).
			OrderBy("recorded_at_unix_nano DESC").ToSql()
		if err != nil {
			return nil, fmt.Errorf("build scoped observations query: %w", err)
		}
		rows, err := store.db.QueryContext(ctx, query, args...)
		if err != nil {
			return nil, fmt.Errorf("query scoped observations: %w", err)
		}
		for rows.Next() {
			observation, err := scanObservation(rows)
			if err != nil {
				_ = rows.Close()
				return nil, fmt.Errorf("scan scoped observation: %w", err)
			}
			if observation.AccountItemID != "" {
				if _, exists := result[observation.AccountItemID]; !exists {
					result[observation.AccountItemID] = observation
				}
			}
		}
		if err := rows.Close(); err != nil {
			return nil, fmt.Errorf("close scoped observations: %w", err)
		}
	}
	return result, nil
}

// PendingPropagationGroups returns (person_id, canonical_id) groups that still
// have failed or active-deferred propagation writes or open playback conflicts.
func (store *Store) PendingPropagationGroups(ctx context.Context) ([]inventory.PlaybackGroupKey, error) {
	seen := make(map[inventory.PlaybackGroupKey]struct{})
	result := make([]inventory.PlaybackGroupKey, 0)
	add := func(query string, args ...any) error {
		rows, err := store.db.QueryContext(ctx, query, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var key inventory.PlaybackGroupKey
			if err := rows.Scan(&key.PersonID, &key.CanonicalID); err != nil {
				return err
			}
			if _, exists := seen[key]; !exists {
				seen[key] = struct{}{}
				result = append(result, key)
			}
		}
		return rows.Err()
	}
	propQuery, propArgs, err := store.builder.Select("DISTINCT playback_observations.person_id", "playback_observations.canonical_id").
		From("propagation_writes").
		Join("playback_observations ON playback_observations.id = propagation_writes.source_observation_id").
		Where(sq.Eq{"propagation_writes.state": []string{"failed", "active"}}).ToSql()
	if err != nil {
		return nil, fmt.Errorf("build pending propagation groups query: %w", err)
	}
	if err := add(propQuery, propArgs...); err != nil {
		return nil, fmt.Errorf("query pending propagation groups: %w", err)
	}
	conflictQuery, conflictArgs, err := store.builder.Select("DISTINCT person_id", "canonical_id").
		From("playback_conflicts").
		Where(sq.Eq{"status": "open"}).ToSql()
	if err != nil {
		return nil, fmt.Errorf("build open conflict groups query: %w", err)
	}
	if err := add(conflictQuery, conflictArgs...); err != nil {
		return nil, fmt.Errorf("query open conflict groups: %w", err)
	}
	return result, nil
}

func (store *Store) RecordObservation(ctx context.Context, observation syncdomain.Observation) (bool, error) {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("begin observation: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	query, args, err := store.observationInsert(observation).Suffix("ON CONFLICT (fingerprint) DO NOTHING").ToSql()
	if err != nil {
		return false, fmt.Errorf("build observation insert: %w", err)
	}
	result, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return false, fmt.Errorf("insert observation: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("commit observation: %w", err)
	}
	affected, _ := result.RowsAffected()
	return affected > 0, nil
}

func (store *Store) RecentOutboundMatch(ctx context.Context, accountItemID string, playback providers.Playback, since time.Time) (bool, error) {
	query, args, err := store.builder.Select("COUNT(*)").From("playback_observations").Where(sq.Eq{
		"account_item_id": accountItemID, "event_kind": "outbound", "playback_status": playback.Status,
	}).Where(sq.Gt{"recorded_at_unix_nano": since.UnixNano()}).
		Where("ABS(position_ms - ?) <= ?", playback.PositionMS, 1_000).ToSql()
	if err != nil {
		return false, fmt.Errorf("build outbound echo query: %w", err)
	}
	var count int
	if err := store.db.QueryRowContext(ctx, query, args...).Scan(&count); err != nil {
		return false, fmt.Errorf("query outbound echo: %w", err)
	}
	return count > 0, nil
}

func (store *Store) LatestExplicitObservations(ctx context.Context, personID, canonicalID string, limit int) ([]syncdomain.Observation, error) {
	// A later observed or outbound state supersedes the account's older action.
	query, args, err := store.observationSelect().Where(sq.Eq{
		"person_id": personID, "canonical_id": canonicalID, "explicit_action": true,
	}).Where(`NOT EXISTS (SELECT 1 FROM playback_observations newer
		WHERE newer.person_id = playback_observations.person_id
		AND newer.canonical_id = playback_observations.canonical_id
		AND newer.remote_account_id = playback_observations.remote_account_id
		AND newer.recorded_at_unix_nano > playback_observations.recorded_at_unix_nano)`).
		OrderBy("action_at_unix DESC", "observed_at_unix DESC", "id DESC").Limit(uint64(limit)).ToSql()
	if err != nil {
		return nil, fmt.Errorf("build explicit observations query: %w", err)
	}
	rows, err := store.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query explicit observations: %w", err)
	}
	defer rows.Close()
	result := make([]syncdomain.Observation, 0)
	for rows.Next() {
		observation, err := scanObservation(rows)
		if err != nil {
			return nil, fmt.Errorf("scan explicit observation: %w", err)
		}
		result = append(result, observation)
	}
	return result, rows.Err()
}

func (store *Store) SavePlaybackProjection(ctx context.Context, observation syncdomain.Observation, updatedAt time.Time) error {
	query, args, err := store.builder.Insert("playback_projections").Columns(
		"person_id", "canonical_id", "source_observation_id", "playback_status", "position_ms", "duration_ms",
		"last_played_at_unix", "updated_at_unix",
	).Values(
		observation.PersonID, observation.CanonicalID, observation.ID, observation.Playback.Status,
		observation.Playback.PositionMS, observation.Playback.DurationMS, nullableTimeUnix(observation.Playback.LastPlayedAt), updatedAt.Unix(),
	).Suffix(`ON CONFLICT (person_id, canonical_id) DO UPDATE SET
		source_observation_id = excluded.source_observation_id, playback_status = excluded.playback_status,
		position_ms = excluded.position_ms, duration_ms = excluded.duration_ms,
		last_played_at_unix = excluded.last_played_at_unix, updated_at_unix = excluded.updated_at_unix`).ToSql()
	if err != nil {
		return fmt.Errorf("build playback projection upsert: %w", err)
	}
	if _, err := store.db.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("upsert playback projection: %w", err)
	}
	return nil
}

func (store *Store) CreatePlaybackConflict(ctx context.Context, conflict syncdomain.Conflict) error {
	query, args, err := store.builder.Insert("playback_conflicts").Columns(
		"id", "person_id", "canonical_id", "left_observation_id", "right_observation_id", "reason", "status", "created_at_unix",
	).Values(
		conflict.ID, conflict.PersonID, conflict.CanonicalID, conflict.Left.ID, conflict.Right.ID,
		conflict.Reason, "open", conflict.CreatedAt.Unix(),
	).Suffix("ON CONFLICT DO NOTHING").ToSql()
	if err != nil {
		return fmt.Errorf("build playback conflict insert: %w", err)
	}
	if _, err := store.db.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("insert playback conflict: %w", err)
	}
	return nil
}

func (store *Store) OpenConflictForCanonical(ctx context.Context, personID, canonicalID string) (bool, error) {
	query, args, err := store.builder.Select("COUNT(*)").From("playback_conflicts").Where(sq.Eq{
		"person_id": personID, "canonical_id": canonicalID, "status": "open",
	}).ToSql()
	if err != nil {
		return false, fmt.Errorf("build open conflict query: %w", err)
	}
	var count int
	if err := store.db.QueryRowContext(ctx, query, args...).Scan(&count); err != nil {
		return false, fmt.Errorf("query open conflict: %w", err)
	}
	return count > 0, nil
}

func (store *Store) OpenPlaybackConflictCount(ctx context.Context) (int, error) {
	query, args, err := store.builder.Select("COUNT(*)").From("playback_conflicts").Where(sq.Eq{"status": "open"}).ToSql()
	if err != nil {
		return 0, fmt.Errorf("build open playback conflict count: %w", err)
	}
	var count int
	if err := store.db.QueryRowContext(ctx, query, args...).Scan(&count); err != nil {
		return 0, fmt.Errorf("count open playback conflicts: %w", err)
	}
	return count, nil
}

func (store *Store) OpenPlaybackConflict(ctx context.Context, personID, canonicalID string) (syncdomain.Conflict, error) {
	conflicts, err := store.listPlaybackConflicts(ctx, sq.Eq{"person_id": personID, "canonical_id": canonicalID, "status": "open"}, 1)
	if err != nil {
		return syncdomain.Conflict{}, err
	}
	if len(conflicts) == 0 {
		return syncdomain.Conflict{}, syncdomain.ErrConflictNotFound
	}
	return conflicts[0], nil
}

func (store *Store) PlaybackConflict(ctx context.Context, conflictID string) (syncdomain.Conflict, error) {
	conflicts, err := store.listPlaybackConflicts(ctx, sq.Eq{"playback_conflicts.id": conflictID}, 1)
	if err != nil {
		return syncdomain.Conflict{}, err
	}
	if len(conflicts) == 0 {
		return syncdomain.Conflict{}, syncdomain.ErrConflictNotFound
	}
	return conflicts[0], nil
}

func (store *Store) ResolvePlaybackConflict(ctx context.Context, conflictID, selectedObservationID string, at time.Time) error {
	query, args, err := store.builder.Update("playback_conflicts").Set("status", "resolved").
		Set("resolved_at_unix", at.Unix()).Set("selected_observation_id", selectedObservationID).
		Where(sq.Eq{"id": conflictID, "status": "open"}).ToSql()
	if err != nil {
		return fmt.Errorf("build conflict resolution update: %w", err)
	}
	result, err := store.db.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("resolve playback conflict: %w", err)
	}
	if affected, affectedErr := result.RowsAffected(); affectedErr == nil && affected == 0 {
		return syncdomain.ErrConflictNotFound
	}
	return nil
}

func (store *Store) PropagationState(ctx context.Context, key string) (string, error) {
	query, args, err := store.builder.Select("state").From("propagation_writes").Where(sq.Eq{"idempotency_key": key}).ToSql()
	if err != nil {
		return "", fmt.Errorf("build propagation state query: %w", err)
	}
	var state string
	if err := store.db.QueryRowContext(ctx, query, args...).Scan(&state); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil
		}
		return "", fmt.Errorf("query propagation state: %w", err)
	}
	return state, nil
}

func (store *Store) SavePropagation(ctx context.Context, key string, source syncdomain.Observation, destinationID, state, errorMessage string, at time.Time, outbound *syncdomain.Observation) error {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin propagation result: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	query, args, err := store.builder.Insert("propagation_writes").Columns(
		"idempotency_key", "source_observation_id", "destination_account_item_id", "state", "error_message", "attempted_at_unix",
	).Values(key, source.ID, destinationID, state, errorMessage, at.Unix()).Suffix(`ON CONFLICT (idempotency_key) DO UPDATE SET
		state = excluded.state, error_message = excluded.error_message, attempted_at_unix = excluded.attempted_at_unix`).ToSql()
	if err != nil {
		return fmt.Errorf("build propagation upsert: %w", err)
	}
	if _, err := tx.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("upsert propagation: %w", err)
	}
	if outbound != nil {
		if err := store.insertObservation(ctx, tx, *outbound); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit propagation result: %w", err)
	}
	return nil
}

func (store *Store) listPlaybackConflicts(ctx context.Context, where sq.Sqlizer, limit uint64) ([]syncdomain.Conflict, error) {
	queryBuilder := store.builder.Select(
		"playback_conflicts.id", "playback_conflicts.person_id", "playback_conflicts.canonical_id",
		"playback_conflicts.left_observation_id", "playback_conflicts.right_observation_id", "playback_conflicts.reason",
		"playback_conflicts.status", "playback_conflicts.created_at_unix", "playback_conflicts.resolved_at_unix",
		"playback_conflicts.selected_observation_id",
	).From("playback_conflicts").Where(where).OrderBy("playback_conflicts.created_at_unix DESC").Limit(limit)
	query, args, err := queryBuilder.ToSql()
	if err != nil {
		return nil, fmt.Errorf("build playback conflicts query: %w", err)
	}
	rows, err := store.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query playback conflicts: %w", err)
	}
	defer rows.Close()
	type pendingConflict struct {
		value   syncdomain.Conflict
		leftID  string
		rightID string
	}
	pending := make([]pendingConflict, 0)
	observationIDs := make([]string, 0)
	for rows.Next() {
		var conflict syncdomain.Conflict
		var leftID, rightID string
		var resolvedAt sql.NullInt64
		var selectedID sql.NullString
		var createdAt int64
		if err := rows.Scan(
			&conflict.ID, &conflict.PersonID, &conflict.CanonicalID, &leftID, &rightID, &conflict.Reason,
			&conflict.Status, &createdAt, &resolvedAt, &selectedID,
		); err != nil {
			return nil, fmt.Errorf("scan playback conflict: %w", err)
		}
		conflict.CreatedAt = time.Unix(createdAt, 0).UTC()
		if resolvedAt.Valid {
			value := time.Unix(resolvedAt.Int64, 0).UTC()
			conflict.ResolvedAt = &value
		}
		if selectedID.Valid {
			conflict.SelectedObservationID = selectedID.String
		}
		pending = append(pending, pendingConflict{value: conflict, leftID: leftID, rightID: rightID})
		observationIDs = append(observationIDs, leftID, rightID)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("close playback conflicts: %w", err)
	}
	observations, err := store.observationsByIDs(ctx, observationIDs)
	if err != nil {
		return nil, err
	}
	result := make([]syncdomain.Conflict, 0, len(pending))
	for _, entry := range pending {
		entry.value.Left = observations[entry.leftID]
		entry.value.Right = observations[entry.rightID]
		result = append(result, entry.value)
	}
	return result, nil
}

func (store *Store) observationsByIDs(ctx context.Context, ids []string) (map[string]syncdomain.Observation, error) {
	result := make(map[string]syncdomain.Observation)
	if len(ids) == 0 {
		return result, nil
	}
	query, args, err := store.observationSelect().Where(sq.Eq{"id": ids}).ToSql()
	if err != nil {
		return nil, fmt.Errorf("build observations by IDs query: %w", err)
	}
	rows, err := store.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query observations by IDs: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		observation, err := scanObservation(rows)
		if err != nil {
			return nil, fmt.Errorf("scan observation by ID: %w", err)
		}
		result[observation.ID] = observation
	}
	return result, rows.Err()
}

func (store *Store) observationSelect() sq.SelectBuilder {
	return store.builder.Select(
		"id", "person_id", "canonical_id", "account_item_id", "remote_account_id", "provider_kind",
		"event_kind", "playback_status", "position_ms", "duration_ms", "last_played_at_unix",
		"observed_at_unix", "action_at_unix", "time_quality", "explicit_action", "provenance", "fingerprint", "recorded_at_unix_nano",
	).From("playback_observations")
}

func (store *Store) observationInsert(observations ...syncdomain.Observation) sq.InsertBuilder {
	builder := store.builder.Insert("playback_observations").Columns(
		"id", "person_id", "canonical_id", "account_item_id", "remote_account_id", "provider_kind",
		"event_kind", "playback_status", "position_ms", "duration_ms", "last_played_at_unix",
		"observed_at_unix", "recorded_at_unix_nano", "action_at_unix", "time_quality", "explicit_action", "provenance", "fingerprint",
	)
	for _, observation := range observations {
		if observation.ActionAt.IsZero() {
			observation.ActionAt = observation.ObservedAt
		}
		if observation.TimeQuality == "" {
			observation.TimeQuality = "observed"
		}
		builder = builder.Values(
			observation.ID, observation.PersonID, observation.CanonicalID, nullableString(observation.AccountItemID),
			observation.RemoteAccountID, observation.ProviderKind, observation.EventKind, observation.Playback.Status,
			observation.Playback.PositionMS, observation.Playback.DurationMS, nullableTimeUnix(observation.Playback.LastPlayedAt),
			observation.ObservedAt.Unix(), observation.ObservedAt.UnixNano(), observation.ActionAt.Unix(), observation.TimeQuality,
			observation.ExplicitAction, observation.Provenance, observation.Fingerprint,
		)
	}
	return builder
}

func scanObservation(row scanner) (syncdomain.Observation, error) {
	var observation syncdomain.Observation
	var accountItemID sql.NullString
	var providerKind, playbackStatus string
	var lastPlayedAt sql.NullInt64
	var observedAt, actionAt, recordedAt int64
	if err := row.Scan(
		&observation.ID, &observation.PersonID, &observation.CanonicalID, &accountItemID,
		&observation.RemoteAccountID, &providerKind, &observation.EventKind, &playbackStatus,
		&observation.Playback.PositionMS, &observation.Playback.DurationMS, &lastPlayedAt,
		&observedAt, &actionAt, &observation.TimeQuality, &observation.ExplicitAction,
		&observation.Provenance, &observation.Fingerprint, &recordedAt,
	); err != nil {
		return syncdomain.Observation{}, err
	}
	if accountItemID.Valid {
		observation.AccountItemID = accountItemID.String
	}
	observation.ProviderKind = providers.Kind(providerKind)
	observation.Playback.Status = providers.PlaybackStatus(playbackStatus)
	if lastPlayedAt.Valid {
		observation.Playback.LastPlayedAt = time.Unix(lastPlayedAt.Int64, 0).UTC()
	}
	observation.ObservedAt = time.Unix(observedAt, 0).UTC()
	if recordedAt != 0 {
		observation.ObservedAt = time.Unix(0, recordedAt).UTC()
	}
	observation.ActionAt = time.Unix(actionAt, 0).UTC()
	return observation, nil
}
