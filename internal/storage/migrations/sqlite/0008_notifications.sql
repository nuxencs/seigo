CREATE TABLE notification_settings (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    enabled INTEGER NOT NULL DEFAULT 0,
    encrypted_webhook_url BLOB,
    failure_threshold INTEGER NOT NULL DEFAULT 3,
    updated_at_unix INTEGER NOT NULL DEFAULT 0
);

INSERT INTO notification_settings (id, enabled, failure_threshold, updated_at_unix)
VALUES (1, 0, 3, 0);
