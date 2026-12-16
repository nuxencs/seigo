package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	sq "github.com/Masterminds/squirrel"

	"github.com/nuxencs/seigo/internal/inventory"
	"github.com/nuxencs/seigo/internal/providers"
	syncdomain "github.com/nuxencs/seigo/internal/sync"
)

func (store *Store) SaveSyncPreview(ctx context.Context, personID, baselineAccountID string, plan syncdomain.Plan, observations []syncdomain.Observation) error {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin sync preview: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	updateQuery, updateArgs, err := store.builder.Update("people").Set("baseline_account_id", baselineAccountID).
		Set("updated_at_unix", plan.CreatedAt.Unix()).Where(sq.Eq{"id": personID}).ToSql()
	if err != nil {
		return fmt.Errorf("build baseline update: %w", err)
	}
	result, err := tx.ExecContext(ctx, updateQuery, updateArgs...)
	if err != nil {
		return fmt.Errorf("set baseline: %w", err)
	}
	if affected, affectedErr := result.RowsAffected(); affectedErr == nil && affected == 0 {
		return syncdomain.ErrPersonNotFound
	}
	planQuery, planArgs, err := store.builder.Insert("sync_plans").
		Columns("id", "person_id", "baseline_account_id", "status", "created_at_unix").
		Values(plan.ID, plan.PersonID, plan.BaselineAccountID, plan.Status, plan.CreatedAt.Unix()).ToSql()
	if err != nil {
		return fmt.Errorf("build sync plan insert: %w", err)
	}
	if _, err := tx.ExecContext(ctx, planQuery, planArgs...); err != nil {
		return fmt.Errorf("insert sync plan: %w", err)
	}
	if len(plan.Mutations) > 0 {
		var fullBatchStmt *sql.Stmt
		for batch := range slices.Chunk(plan.Mutations, 50) {
			args := make([]any, 0, len(batch)*13)
			for _, mutation := range batch {
				args = append(args,
					mutation.ID, plan.ID, mutation.IdempotencyKey, mutation.CanonicalID, mutation.Destination.ID,
					mutation.From.Status, mutation.From.PositionMS, mutation.To.Status, mutation.To.PositionMS,
					mutation.To.DurationMS, nullableTimeUnix(mutation.To.LastPlayedAt), mutation.State, "",
				)
			}
			if len(batch) == 50 {
				if fullBatchStmt == nil {
					query, err := store.syncMutationInsertSQL(50)
					if err != nil {
						return fmt.Errorf("build sync mutation batch: %w", err)
					}
					fullBatchStmt, err = tx.PrepareContext(ctx, query)
					if err != nil {
						return fmt.Errorf("prepare sync mutation batch: %w", err)
					}
					defer fullBatchStmt.Close()
				}
				if _, err := fullBatchStmt.ExecContext(ctx, args...); err != nil {
					return fmt.Errorf("insert sync mutation batch: %w", err)
				}
				continue
			}
			query, err := store.syncMutationInsertSQL(len(batch))
			if err != nil {
				return fmt.Errorf("build sync mutation batch: %w", err)
			}
			if _, err := tx.ExecContext(ctx, query, args...); err != nil {
				return fmt.Errorf("insert sync mutation batch: %w", err)
			}
		}
	}
	if len(observations) > 0 {
		existingQuery, existingArgs, err := store.builder.Select("fingerprint").
			From("playback_observations").Where(sq.Eq{"person_id": personID}).ToSql()
		if err != nil {
			return fmt.Errorf("build existing observation fingerprints query: %w", err)
		}
		existingFingerprints, err := queryStringSet(ctx, tx, existingQuery, existingArgs...)
		if err != nil {
			return fmt.Errorf("query existing observation fingerprints: %w", err)
		}
		newObservations := make([]syncdomain.Observation, 0)
		for _, observation := range observations {
			if _, exists := existingFingerprints[observation.Fingerprint]; exists {
				continue
			}
			existingFingerprints[observation.Fingerprint] = struct{}{}
			newObservations = append(newObservations, observation)
		}
		var fullObsStmt *sql.Stmt
		for batch := range slices.Chunk(newObservations, 50) {
			args := observationInsertArgs(batch)
			if len(batch) == 50 {
				if fullObsStmt == nil {
					query, err := store.observationInsertSQL(50)
					if err != nil {
						return fmt.Errorf("build observation batch: %w", err)
					}
					fullObsStmt, err = tx.PrepareContext(ctx, query)
					if err != nil {
						return fmt.Errorf("prepare observation batch: %w", err)
					}
					defer fullObsStmt.Close()
				}
				if _, err := fullObsStmt.ExecContext(ctx, args...); err != nil {
					return fmt.Errorf("insert observation batch: %w", err)
				}
				continue
			}
			query, err := store.observationInsertSQL(len(batch))
			if err != nil {
				return fmt.Errorf("build observation batch: %w", err)
			}
			if _, err := tx.ExecContext(ctx, query, args...); err != nil {
				return fmt.Errorf("insert observation batch: %w", err)
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit sync preview: %w", err)
	}
	return nil
}

func (store *Store) SyncPlan(ctx context.Context, planID string) (syncdomain.Plan, error) {
	plan, err := store.SyncPlanSummary(ctx, planID)
	if err != nil {
		return syncdomain.Plan{}, err
	}
	// Applying a plan needs every mutation, independent of the preview page.
	plan.Mutations, err = store.syncMutations(ctx, planID, nil)
	if err != nil {
		return syncdomain.Plan{}, err
	}
	return plan, nil
}

// SyncPlanForApply loads all mutations with only the destination fields needed
// to execute provider writes, skipping media metadata and provider ID lookups.
func (store *Store) SyncPlanForApply(ctx context.Context, planID string) (syncdomain.Plan, error) {
	plan, err := store.SyncPlanSummary(ctx, planID)
	if err != nil {
		return syncdomain.Plan{}, err
	}
	query, args, err := store.builder.Select(
		"sync_mutations.id", "sync_mutations.plan_id", "sync_mutations.idempotency_key",
		"sync_mutations.canonical_id", "sync_mutations.destination_account_item_id",
		"sync_mutations.from_status", "sync_mutations.from_position_ms",
		"sync_mutations.to_status", "sync_mutations.to_position_ms", "sync_mutations.to_duration_ms",
		"sync_mutations.to_last_played_at_unix", "sync_mutations.state",
		"sync_mutations.error_message", "sync_mutations.applied_at_unix",
		"COALESCE(account_items.remote_account_id, '')",
		"COALESCE(server_items.remote_id, '')",
		"COALESCE(server_items.provider_kind, '')",
	).From("sync_mutations").
		LeftJoin("account_items ON account_items.id = sync_mutations.destination_account_item_id").
		LeftJoin("server_items ON server_items.id = account_items.server_item_id").
		Where(sq.Eq{"sync_mutations.plan_id": planID}).
		OrderBy("sync_mutations.id").ToSql()
	if err != nil {
		return syncdomain.Plan{}, fmt.Errorf("build apply sync mutations query: %w", err)
	}
	rows, err := store.db.QueryContext(ctx, query, args...)
	if err != nil {
		return syncdomain.Plan{}, fmt.Errorf("query apply sync mutations: %w", err)
	}
	defer rows.Close()
	mutations := make([]syncdomain.Mutation, 0, plan.MutationCount)
	for rows.Next() {
		var mutation syncdomain.Mutation
		var fromStatus, toStatus, state, itemID, remoteAccountID, remoteID, providerKind string
		var toLastPlayedAt, appliedAt sql.NullInt64
		if err := rows.Scan(
			&mutation.ID, &mutation.PlanID, &mutation.IdempotencyKey, &mutation.CanonicalID, &itemID,
			&fromStatus, &mutation.From.PositionMS, &toStatus, &mutation.To.PositionMS, &mutation.To.DurationMS,
			&toLastPlayedAt, &state, &mutation.ErrorMessage, &appliedAt,
			&remoteAccountID, &remoteID, &providerKind,
		); err != nil {
			return syncdomain.Plan{}, fmt.Errorf("scan apply sync mutation: %w", err)
		}
		mutation.From.Status = providers.PlaybackStatus(fromStatus)
		mutation.To.Status = providers.PlaybackStatus(toStatus)
		if toLastPlayedAt.Valid {
			mutation.To.LastPlayedAt = time.Unix(toLastPlayedAt.Int64, 0).UTC()
		}
		mutation.State = syncdomain.MutationState(state)
		if appliedAt.Valid {
			mutation.AppliedAt = new(time.Unix(appliedAt.Int64, 0).UTC())
		}
		mutation.Destination = inventory.AccountItem{
			ID:              itemID,
			RemoteAccountID: remoteAccountID,
			RemoteID:        remoteID,
			ProviderKind:    providers.Kind(providerKind),
		}
		mutations = append(mutations, mutation)
	}
	if err := rows.Err(); err != nil {
		return syncdomain.Plan{}, fmt.Errorf("iterate apply sync mutations: %w", err)
	}
	plan.Mutations = mutations
	return plan, nil
}

func (store *Store) syncMutationInsertSQL(rowCount int) (string, error) {
	builder := store.builder.Insert("sync_mutations").Columns(
		"id", "plan_id", "idempotency_key", "canonical_id", "destination_account_item_id",
		"from_status", "from_position_ms", "to_status", "to_position_ms", "to_duration_ms",
		"to_last_played_at_unix", "state", "error_message",
	)
	placeholders := make([]any, 13)
	for range rowCount {
		builder = builder.Values(placeholders...)
	}
	query, _, err := builder.ToSql()
	return query, err
}

func (store *Store) observationInsertSQL(rowCount int) (string, error) {
	builder := store.builder.Insert("playback_observations").Columns(
		"id", "person_id", "canonical_id", "account_item_id", "remote_account_id", "provider_kind",
		"event_kind", "playback_status", "position_ms", "duration_ms", "last_played_at_unix",
		"observed_at_unix", "recorded_at_unix_nano", "action_at_unix", "time_quality", "explicit_action", "provenance", "fingerprint",
	)
	placeholders := make([]any, 18)
	for range rowCount {
		builder = builder.Values(placeholders...)
	}
	query, _, err := builder.Suffix("ON CONFLICT (fingerprint) DO NOTHING").ToSql()
	return query, err
}

func observationInsertArgs(observations []syncdomain.Observation) []any {
	args := make([]any, 0, len(observations)*18)
	for _, observation := range observations {
		actionAt := observation.ActionAt
		if actionAt.IsZero() {
			actionAt = observation.ObservedAt
		}
		timeQuality := observation.TimeQuality
		if timeQuality == "" {
			timeQuality = "observed"
		}
		args = append(args,
			observation.ID, observation.PersonID, observation.CanonicalID, nullableString(observation.AccountItemID),
			observation.RemoteAccountID, observation.ProviderKind, observation.EventKind, observation.Playback.Status,
			observation.Playback.PositionMS, observation.Playback.DurationMS, nullableTimeUnix(observation.Playback.LastPlayedAt),
			observation.ObservedAt.Unix(), observation.ObservedAt.UnixNano(), actionAt.Unix(), timeQuality,
			observation.ExplicitAction, observation.Provenance, observation.Fingerprint,
		)
	}
	return args
}

// SyncPlanSummary returns plan metadata and its mutation count without loading mutations.
func (store *Store) SyncPlanSummary(ctx context.Context, planID string) (syncdomain.Plan, error) {
	query, args, err := store.builder.Select(
		"sync_plans.id", "sync_plans.person_id", "people.name", "sync_plans.baseline_account_id", "remote_accounts.name",
		"sync_plans.status", "sync_plans.created_at_unix", "sync_plans.applied_at_unix",
		"(SELECT COUNT(*) FROM sync_mutations WHERE sync_mutations.plan_id = sync_plans.id)",
	).From("sync_plans").Join("people ON people.id = sync_plans.person_id").
		Join("remote_accounts ON remote_accounts.id = sync_plans.baseline_account_id").Where(sq.Eq{"sync_plans.id": planID}).ToSql()
	if err != nil {
		return syncdomain.Plan{}, fmt.Errorf("build sync plan query: %w", err)
	}
	plan, err := scanSyncPlan(store.db.QueryRowContext(ctx, query, args...))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return syncdomain.Plan{}, syncdomain.ErrPlanNotFound
		}
		return syncdomain.Plan{}, fmt.Errorf("query sync plan: %w", err)
	}
	return plan, nil
}

func (store *Store) SyncPlanMutations(ctx context.Context, planID string, request syncdomain.MutationPageRequest) (syncdomain.MutationPage, error) {
	request = request.Normalize()
	plan, err := store.SyncPlanSummary(ctx, planID)
	if err != nil {
		return syncdomain.MutationPage{}, err
	}
	page := syncdomain.MutationPage{
		Mutations:  []syncdomain.Mutation{},
		Pagination: inventory.Pagination{Offset: request.Offset, Limit: request.Limit, Total: plan.MutationCount},
	}
	if request.Offset >= plan.MutationCount {
		return page, nil
	}
	page.Mutations, err = store.syncMutations(ctx, planID, &request)
	if err != nil {
		return syncdomain.MutationPage{}, err
	}
	return page, nil
}

func (store *Store) SetPlanStatus(ctx context.Context, planID string, status syncdomain.PlanStatus, at time.Time) error {
	query := store.builder.Update("sync_plans").Set("status", status).Where(sq.Eq{"id": planID})
	if status == syncdomain.PlanApplied || status == syncdomain.PlanFailed {
		query = query.Set("applied_at_unix", at.Unix())
	}
	sqlText, args, err := query.ToSql()
	if err != nil {
		return fmt.Errorf("build plan status update: %w", err)
	}
	if _, err := store.db.ExecContext(ctx, sqlText, args...); err != nil {
		return fmt.Errorf("update plan status: %w", err)
	}
	return nil
}

func (store *Store) SetMutationResult(ctx context.Context, mutationID string, state syncdomain.MutationState, errorMessage string, at time.Time, observation *syncdomain.Observation) error {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin mutation result: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	query, args, err := store.builder.Update("sync_mutations").Set("state", state).
		Set("error_message", errorMessage).Set("applied_at_unix", at.Unix()).Where(sq.Eq{"id": mutationID}).ToSql()
	if err != nil {
		return fmt.Errorf("build mutation result update: %w", err)
	}
	if _, err := tx.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("update mutation result: %w", err)
	}
	if observation != nil {
		if err := store.insertObservation(ctx, tx, *observation); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit mutation result: %w", err)
	}
	return nil
}

func (store *Store) MarkPersonInitialized(ctx context.Context, personID string, at time.Time) error {
	query, args, err := store.builder.Update("people").Set("initialized_at_unix", at.Unix()).
		Set("updated_at_unix", at.Unix()).Where(sq.Eq{"id": personID}).ToSql()
	if err != nil {
		return fmt.Errorf("build Person initialization update: %w", err)
	}
	if _, err := store.db.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("mark Person initialized: %w", err)
	}
	return nil
}

func (store *Store) SyncView(ctx context.Context) (syncdomain.View, error) {
	query, args, err := store.builder.Select(
		"sync_plans.id", "sync_plans.person_id", "people.name", "sync_plans.baseline_account_id", "remote_accounts.name",
		"sync_plans.status", "sync_plans.created_at_unix", "sync_plans.applied_at_unix",
		"(SELECT COUNT(*) FROM sync_mutations WHERE sync_mutations.plan_id = sync_plans.id)",
	).From("sync_plans").Join("people ON people.id = sync_plans.person_id").
		Join("remote_accounts ON remote_accounts.id = sync_plans.baseline_account_id").
		OrderBy("sync_plans.created_at_unix DESC", "sync_plans.id DESC").Limit(20).ToSql()
	if err != nil {
		return syncdomain.View{}, fmt.Errorf("build sync plans query: %w", err)
	}
	rows, err := store.db.QueryContext(ctx, query, args...)
	if err != nil {
		return syncdomain.View{}, fmt.Errorf("query sync plans: %w", err)
	}
	plans := make([]syncdomain.Plan, 0)
	for rows.Next() {
		plan, err := scanSyncPlan(rows)
		if err != nil {
			_ = rows.Close()
			return syncdomain.View{}, fmt.Errorf("scan sync plan: %w", err)
		}
		plans = append(plans, plan)
	}
	if err := rows.Close(); err != nil {
		return syncdomain.View{}, fmt.Errorf("close sync plans: %w", err)
	}
	observations, err := store.listObservations(ctx, 100)
	if err != nil {
		return syncdomain.View{}, err
	}
	conflicts, err := store.listPlaybackConflicts(ctx, sq.Eq{"playback_conflicts.status": "open"}, 100)
	if err != nil {
		return syncdomain.View{}, err
	}
	return syncdomain.View{Plans: plans, Observations: observations, Conflicts: conflicts}, nil
}

func (store *Store) SyncActivity(ctx context.Context, limit int) (syncdomain.View, error) {
	if limit <= 0 {
		return syncdomain.View{Observations: []syncdomain.Observation{}, Conflicts: []syncdomain.Conflict{}}, nil
	}
	observations, err := store.listObservations(ctx, uint64(limit))
	if err != nil {
		return syncdomain.View{}, err
	}
	conflicts, err := store.listPlaybackConflicts(ctx, sq.Eq{"playback_conflicts.status": "open"}, uint64(limit))
	if err != nil {
		return syncdomain.View{}, err
	}
	return syncdomain.View{Observations: observations, Conflicts: conflicts}, nil
}

func (store *Store) syncMutations(ctx context.Context, planID string, page *syncdomain.MutationPageRequest) ([]syncdomain.Mutation, error) {
	query := store.builder.Select(
		"id", "plan_id", "idempotency_key", "canonical_id", "destination_account_item_id",
		"from_status", "from_position_ms", "to_status", "to_position_ms", "to_duration_ms",
		"to_last_played_at_unix", "state", "error_message", "applied_at_unix",
	).From("sync_mutations").Where(sq.Eq{"plan_id": planID}).OrderBy("id")
	if page != nil {
		query = query.Limit(uint64(page.Limit)).Offset(uint64(page.Offset))
	}
	sqlText, args, err := query.ToSql()
	if err != nil {
		return nil, fmt.Errorf("build sync mutations query: %w", err)
	}
	rows, err := store.db.QueryContext(ctx, sqlText, args...)
	if err != nil {
		return nil, fmt.Errorf("query sync mutations: %w", err)
	}
	defer rows.Close()
	type pendingMutation struct {
		value  syncdomain.Mutation
		itemID string
	}
	pending := make([]pendingMutation, 0)
	for rows.Next() {
		var mutation syncdomain.Mutation
		var fromStatus, toStatus, state, itemID string
		var toLastPlayedAt, appliedAt sql.NullInt64
		if err := rows.Scan(
			&mutation.ID, &mutation.PlanID, &mutation.IdempotencyKey, &mutation.CanonicalID, &itemID,
			&fromStatus, &mutation.From.PositionMS, &toStatus, &mutation.To.PositionMS, &mutation.To.DurationMS,
			&toLastPlayedAt, &state, &mutation.ErrorMessage, &appliedAt,
		); err != nil {
			return nil, fmt.Errorf("scan sync mutation: %w", err)
		}
		mutation.From.Status = providers.PlaybackStatus(fromStatus)
		mutation.To.Status = providers.PlaybackStatus(toStatus)
		if toLastPlayedAt.Valid {
			mutation.To.LastPlayedAt = time.Unix(toLastPlayedAt.Int64, 0).UTC()
		}
		mutation.State = syncdomain.MutationState(state)
		if appliedAt.Valid {
			mutation.AppliedAt = new(time.Unix(appliedAt.Int64, 0).UTC())
		}
		pending = append(pending, pendingMutation{value: mutation, itemID: itemID})
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, fmt.Errorf("iterate sync mutations: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("close sync mutations: %w", err)
	}
	itemIDs := make([]string, 0, len(pending))
	for _, entry := range pending {
		itemIDs = append(itemIDs, entry.itemID)
	}
	items, err := store.LookupAccountItems(ctx, inventory.LookupRequest{SourceIDs: itemIDs})
	if err != nil {
		return nil, err
	}
	itemByID := make(map[string]inventory.AccountItem, len(items))
	for _, item := range items {
		itemByID[item.ID] = item
	}
	mutations := make([]syncdomain.Mutation, 0, len(pending))
	for _, entry := range pending {
		entry.value.Destination = itemByID[entry.itemID]
		mutations = append(mutations, entry.value)
	}
	return mutations, nil
}

func scanSyncPlan(row scanner) (syncdomain.Plan, error) {
	var plan syncdomain.Plan
	var status string
	var createdAt int64
	var appliedAt sql.NullInt64
	if err := row.Scan(
		&plan.ID, &plan.PersonID, &plan.PersonName, &plan.BaselineAccountID, &plan.BaselineName,
		&status, &createdAt, &appliedAt, &plan.MutationCount,
	); err != nil {
		return syncdomain.Plan{}, err
	}
	plan.Status = syncdomain.PlanStatus(status)
	plan.CreatedAt = time.Unix(createdAt, 0).UTC()
	if appliedAt.Valid {
		value := time.Unix(appliedAt.Int64, 0).UTC()
		plan.AppliedAt = &value
	}
	plan.Mutations = []syncdomain.Mutation{}
	return plan, nil
}

func (store *Store) insertObservation(ctx context.Context, tx *sql.Tx, observation syncdomain.Observation) error {
	query, args, err := store.observationInsert(observation).Suffix("ON CONFLICT (fingerprint) DO NOTHING").ToSql()
	if err != nil {
		return fmt.Errorf("build observation insert: %w", err)
	}
	if _, err := tx.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("insert observation: %w", err)
	}
	return nil
}

func (store *Store) listObservations(ctx context.Context, limit uint64) ([]syncdomain.Observation, error) {
	query, args, err := store.builder.Select(
		"id", "person_id", "canonical_id", "account_item_id", "remote_account_id", "provider_kind",
		"event_kind", "playback_status", "position_ms", "duration_ms", "last_played_at_unix",
		"observed_at_unix", "action_at_unix", "time_quality", "explicit_action", "provenance", "fingerprint",
	).From("playback_observations").OrderBy("recorded_at_unix_nano DESC").Limit(limit).ToSql()
	if err != nil {
		return nil, fmt.Errorf("build observations query: %w", err)
	}
	rows, err := store.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query observations: %w", err)
	}
	defer rows.Close()
	result := make([]syncdomain.Observation, 0)
	for rows.Next() {
		var observation syncdomain.Observation
		var accountItemID sql.NullString
		var providerKind, playbackStatus string
		var lastPlayedAt sql.NullInt64
		var observedAt, actionAt int64
		if err := rows.Scan(
			&observation.ID, &observation.PersonID, &observation.CanonicalID, &accountItemID,
			&observation.RemoteAccountID, &providerKind, &observation.EventKind, &playbackStatus,
			&observation.Playback.PositionMS, &observation.Playback.DurationMS, &lastPlayedAt,
			&observedAt, &actionAt, &observation.TimeQuality, &observation.ExplicitAction,
			&observation.Provenance, &observation.Fingerprint,
		); err != nil {
			return nil, fmt.Errorf("scan observation: %w", err)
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
		observation.ActionAt = time.Unix(actionAt, 0).UTC()
		result = append(result, observation)
	}
	return result, rows.Err()
}

func nullableString(value string) any {
	if value == "" {
		return nil
	}
	return value
}
