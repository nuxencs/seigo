CREATE TABLE notification_settings (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    enabled BOOLEAN NOT NULL DEFAULT FALSE,
    encrypted_webhook_url BYTEA,
    failure_threshold INTEGER NOT NULL DEFAULT 3,
    updated_at_unix BIGINT NOT NULL DEFAULT 0
);

INSERT INTO notification_settings (id, enabled, failure_threshold, updated_at_unix)
VALUES (1, FALSE, 3, 0);
