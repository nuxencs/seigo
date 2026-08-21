CREATE TABLE automation_settings (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    poll_interval_seconds BIGINT NOT NULL,
    reconcile_interval_seconds BIGINT NOT NULL,
    updated_at_unix BIGINT NOT NULL
);

INSERT INTO automation_settings (id, poll_interval_seconds, reconcile_interval_seconds, updated_at_unix)
VALUES (1, 300, 86400, 0);

CREATE TABLE sync_runs (
    id TEXT PRIMARY KEY,
    trigger_kind TEXT NOT NULL,
    state TEXT NOT NULL,
    started_at_unix BIGINT NOT NULL,
    completed_at_unix BIGINT,
    observed_count BIGINT NOT NULL DEFAULT 0,
    write_count BIGINT NOT NULL DEFAULT 0,
    active_count BIGINT NOT NULL DEFAULT 0,
    failed_count BIGINT NOT NULL DEFAULT 0,
    conflict_count BIGINT NOT NULL DEFAULT 0,
    error_message TEXT NOT NULL DEFAULT ''
);

CREATE INDEX sync_runs_started_idx ON sync_runs (started_at_unix DESC);

CREATE TABLE webhook_credentials (
    connection_id TEXT PRIMARY KEY REFERENCES connections(id) ON DELETE CASCADE,
    encrypted_secret BYTEA NOT NULL,
    created_at_unix BIGINT NOT NULL
);
