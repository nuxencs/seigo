CREATE TABLE match_dismissals (
    left_server_item_id TEXT NOT NULL REFERENCES server_items(id) ON DELETE CASCADE,
    right_server_item_id TEXT NOT NULL REFERENCES server_items(id) ON DELETE CASCADE,
    created_at_unix BIGINT NOT NULL,
    PRIMARY KEY (left_server_item_id, right_server_item_id),
    CHECK (left_server_item_id < right_server_item_id)
);

ALTER TABLE sync_runs ADD COLUMN context_json TEXT NOT NULL DEFAULT '{}';
