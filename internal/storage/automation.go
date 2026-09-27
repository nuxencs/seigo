package storage

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"fmt"
	"time"

	sq "github.com/Masterminds/squirrel"

	"github.com/nuxencs/seigo/internal/automation"
)

func (store *Store) AutomationSettings(ctx context.Context) (automation.Settings, error) {
	query, args, err := store.builder.Select(
		"poll_interval_seconds", "reconcile_interval_seconds", "updated_at_unix",
	).From("automation_settings").Where(sq.Eq{"id": 1}).ToSql()
	if err != nil {
		return automation.Settings{}, fmt.Errorf("build automation settings query: %w", err)
	}
	var pollSeconds, reconcileSeconds, updatedAt int64
	if err := store.db.QueryRowContext(ctx, query, args...).Scan(&pollSeconds, &reconcileSeconds, &updatedAt); err != nil {
		return automation.Settings{}, fmt.Errorf("query automation settings: %w", err)
	}
	settings := automation.Settings{
		PollInterval:      time.Duration(pollSeconds) * time.Second,
		ReconcileInterval: time.Duration(reconcileSeconds) * time.Second,
	}
	if updatedAt > 0 {
		settings.UpdatedAt = time.Unix(updatedAt, 0).UTC()
	}
	return settings, nil
}

func (store *Store) SaveAutomationSettings(ctx context.Context, settings automation.Settings) error {
	query, args, err := store.builder.Update("automation_settings").
		Set("poll_interval_seconds", int64(settings.PollInterval/time.Second)).
		Set("reconcile_interval_seconds", int64(settings.ReconcileInterval/time.Second)).
		Set("updated_at_unix", settings.UpdatedAt.Unix()).
		Where(sq.Eq{"id": 1}).ToSql()
	if err != nil {
		return fmt.Errorf("build automation settings update: %w", err)
	}
	if _, err := store.db.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("update automation settings: %w", err)
	}
	return nil
}

func (store *Store) CreateAutomationRun(ctx context.Context, run automation.Run) error {
	data, err := json.Marshal(run.Context)
	if err != nil {
		return err
	}
	query, args, err := store.builder.Insert("sync_runs").Columns(
		"id", "trigger_kind", "state", "started_at_unix", "context_json",
	).Values(run.ID, run.Trigger, run.State, run.StartedAt.Unix(), string(data)).ToSql()
	if err != nil {
		return fmt.Errorf("build automation run insert: %w", err)
	}
	if _, err := store.db.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("insert automation run: %w", err)
	}
	return nil
}

func (store *Store) CompleteAutomationRun(ctx context.Context, run automation.Run) error {
	data, err := json.Marshal(run.Context)
	if err != nil {
		return err
	}
	queryBuilder := store.builder.Update("sync_runs").
		Set("state", run.State).
		Set("context_json", string(data)).
		Set("observed_count", run.Observed).
		Set("write_count", run.Writes).
		Set("active_count", run.Active).
		Set("failed_count", run.Failed).
		Set("conflict_count", run.Conflicts).
		Set("error_message", run.ErrorMessage).
		Where(sq.Eq{"id": run.ID})
	if run.CompletedAt != nil {
		queryBuilder = queryBuilder.Set("completed_at_unix", run.CompletedAt.Unix())
	}
	query, args, err := queryBuilder.ToSql()
	if err != nil {
		return fmt.Errorf("build automation run update: %w", err)
	}
	if _, err := store.db.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("update automation run: %w", err)
	}
	return nil
}

func (store *Store) ListAutomationRuns(ctx context.Context, limit int) ([]automation.Run, error) {
	builder := store.automationRunSelect().OrderBy("started_at_unix DESC", "id DESC").Limit(uint64(limit))
	return store.listAutomationRuns(ctx, builder)
}

func (store *Store) ListAutomationRunsByState(ctx context.Context, states []string, limit int) ([]automation.Run, error) {
	if len(states) == 0 || limit <= 0 {
		return []automation.Run{}, nil
	}
	builder := store.automationRunSelect().Where(sq.Eq{"state": states}).
		OrderBy("started_at_unix DESC", "id DESC").Limit(uint64(limit))
	return store.listAutomationRuns(ctx, builder)
}

func (store *Store) automationRunSelect() sq.SelectBuilder {
	return store.builder.Select(
		"id", "trigger_kind", "state", "started_at_unix", "completed_at_unix",
		"observed_count", "write_count", "active_count", "failed_count", "conflict_count", "error_message", "context_json",
	).From("sync_runs")
}

func (store *Store) listAutomationRuns(ctx context.Context, builder sq.SelectBuilder) ([]automation.Run, error) {
	query, args, err := builder.ToSql()
	if err != nil {
		return nil, fmt.Errorf("build automation runs query: %w", err)
	}
	rows, err := store.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query automation runs: %w", err)
	}
	defer rows.Close()
	runs := make([]automation.Run, 0)
	for rows.Next() {
		var run automation.Run
		var trigger, contextJSON string
		var startedAt int64
		var completedAt sql.NullInt64
		if err := rows.Scan(
			&run.ID, &trigger, &run.State, &startedAt, &completedAt,
			&run.Observed, &run.Writes, &run.Active, &run.Failed, &run.Conflicts, &run.ErrorMessage, &contextJSON,
		); err != nil {
			return nil, fmt.Errorf("scan automation run: %w", err)
		}
		if err := json.Unmarshal([]byte(contextJSON), &run.Context); err != nil {
			return nil, fmt.Errorf("decode run context: %w", err)
		}
		run.Trigger = automation.Trigger(trigger)
		run.StartedAt = time.Unix(startedAt, 0).UTC()
		if completedAt.Valid {
			value := time.Unix(completedAt.Int64, 0).UTC()
			run.CompletedAt = &value
		}
		runs = append(runs, run)
	}
	return runs, rows.Err()
}

func (store *Store) RecoverAutomationRuns(ctx context.Context, recoveredAt time.Time) error {
	query, args, err := store.builder.Update("sync_runs").
		Set("state", "failed").
		Set("completed_at_unix", recoveredAt.Unix()).
		Set("error_message", "interrupted by process restart").
		Where(sq.Eq{"state": "running"}).ToSql()
	if err != nil {
		return fmt.Errorf("build automation recovery: %w", err)
	}
	if _, err := store.db.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("recover automation runs: %w", err)
	}
	return nil
}

func (store *Store) WebhookCredential(ctx context.Context, connectionID string) (automation.WebhookCredential, error) {
	query, args, err := store.builder.Select(
		"connection_id", "encrypted_secret", "created_at_unix",
	).From("webhook_credentials").Where(sq.Eq{"connection_id": connectionID}).ToSql()
	if err != nil {
		return automation.WebhookCredential{}, fmt.Errorf("build webhook credential query: %w", err)
	}
	var credential automation.WebhookCredential
	var createdAt int64
	if err := store.db.QueryRowContext(ctx, query, args...).Scan(
		&credential.ConnectionID, &credential.EncryptedSecret, &createdAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return automation.WebhookCredential{}, ErrNotFound
		}
		return automation.WebhookCredential{}, fmt.Errorf("query webhook credential: %w", err)
	}
	credential.CreatedAt = time.Unix(createdAt, 0).UTC()
	return credential, nil
}

func (store *Store) SaveWebhookCredential(ctx context.Context, credential automation.WebhookCredential) error {
	query, args, err := store.builder.Insert("webhook_credentials").Columns(
		"connection_id", "encrypted_secret", "created_at_unix",
	).Values(
		credential.ConnectionID, credential.EncryptedSecret, credential.CreatedAt.Unix(),
	).Suffix(`ON CONFLICT (connection_id) DO UPDATE SET
		encrypted_secret = excluded.encrypted_secret,
		created_at_unix = excluded.created_at_unix`).ToSql()
	if err != nil {
		return fmt.Errorf("build webhook credential upsert: %w", err)
	}
	if _, err := store.db.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("upsert webhook credential: %w", err)
	}
	return nil
}

func (store *Store) ListWebhookCredentials(ctx context.Context) ([]automation.WebhookCredential, error) {
	query, args, err := store.builder.Select(
		"connection_id", "encrypted_secret", "created_at_unix",
	).From("webhook_credentials").OrderBy("connection_id ASC").ToSql()
	if err != nil {
		return nil, fmt.Errorf("build webhook credentials query: %w", err)
	}
	rows, err := store.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query webhook credentials: %w", err)
	}
	defer rows.Close()
	credentials := make([]automation.WebhookCredential, 0)
	for rows.Next() {
		var credential automation.WebhookCredential
		var createdAt int64
		if err := rows.Scan(&credential.ConnectionID, &credential.EncryptedSecret, &createdAt); err != nil {
			return nil, fmt.Errorf("scan webhook credential: %w", err)
		}
		credential.CreatedAt = time.Unix(createdAt, 0).UTC()
		credentials = append(credentials, credential)
	}
	return credentials, rows.Err()
}

func (store *Store) NotificationSettings(ctx context.Context) (automation.NotificationSettings, error) {
	query, args, err := store.builder.Select(
		"enabled", "encrypted_webhook_url", "failure_threshold", "updated_at_unix",
	).From("notification_settings").Where(sq.Eq{"id": 1}).ToSql()
	if err != nil {
		return automation.NotificationSettings{}, fmt.Errorf("build notification settings query: %w", err)
	}
	var settings automation.NotificationSettings
	var encryptedURL []byte
	var updatedAt int64
	if err := store.db.QueryRowContext(ctx, query, args...).Scan(
		&settings.Enabled, &encryptedURL, &settings.FailureThreshold, &updatedAt,
	); err != nil {
		return automation.NotificationSettings{}, fmt.Errorf("query notification settings: %w", err)
	}
	settings.EncryptedWebhookURL = encryptedURL
	if updatedAt > 0 {
		settings.UpdatedAt = time.Unix(updatedAt, 0).UTC()
	}
	return settings, nil
}

func (store *Store) SaveNotificationSettings(ctx context.Context, settings automation.NotificationSettings) error {
	query, args, err := store.builder.Update("notification_settings").
		Set("enabled", settings.Enabled).
		Set("encrypted_webhook_url", nullableBytes(settings.EncryptedWebhookURL)).
		Set("failure_threshold", settings.FailureThreshold).
		Set("updated_at_unix", settings.UpdatedAt.Unix()).
		Where(sq.Eq{"id": 1}).ToSql()
	if err != nil {
		return fmt.Errorf("build notification settings update: %w", err)
	}
	if _, err := store.db.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("update notification settings: %w", err)
	}
	return nil
}
