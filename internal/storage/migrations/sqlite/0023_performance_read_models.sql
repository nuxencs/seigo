CREATE TABLE media_groups (
    canonical_id TEXT PRIMARY KEY,
    status TEXT NOT NULL CHECK (status IN ('automatic', 'manual', 'suggested', 'conflict', 'unmatched')),
    matched INTEGER NOT NULL CHECK (matched IN (0, 1)),
    media_type TEXT NOT NULL CHECK (media_type IN ('movie', 'episode')),
    title TEXT NOT NULL,
    release_year INTEGER NOT NULL,
    copy_count INTEGER NOT NULL
);

CREATE INDEX media_groups_order_idx
    ON media_groups (title, release_year, canonical_id);
CREATE INDEX media_groups_matched_order_idx
    ON media_groups (matched, title, release_year, canonical_id);
CREATE INDEX media_groups_media_order_idx
    ON media_groups (media_type, title, release_year, canonical_id);
CREATE INDEX media_groups_media_matched_order_idx
    ON media_groups (media_type, matched, title, release_year, canonical_id);

CREATE INDEX account_items_scanned_at_idx
    ON account_items (scanned_at_unix DESC);

CREATE INDEX account_items_active_playback_idx
    ON account_items (remote_account_id, server_item_id, id, playback_status, playback_position_ms, last_played_at_unix)
    WHERE playback_status <> 'unwatched';

CREATE INDEX propagation_writes_pending_idx
    ON propagation_writes (state)
    WHERE state IN ('failed', 'active');

CREATE INDEX sync_runs_activity_idx
    ON sync_runs (started_at_unix DESC, id DESC);

ALTER TABLE libraries ADD COLUMN last_scanned_at_unix BIGINT NOT NULL DEFAULT 0;

UPDATE libraries
SET last_scanned_at_unix = COALESCE((
    SELECT MAX(account_items.scanned_at_unix)
    FROM account_items
    JOIN server_items ON server_items.id = account_items.server_item_id
    WHERE server_items.library_id = libraries.id
), 0);

INSERT INTO media_groups (canonical_id, status, matched, media_type, title, release_year, copy_count)
SELECT
    source_matches.canonical_id,
    MIN(source_matches.status),
    CASE WHEN MIN(source_matches.status) IN ('automatic', 'manual') THEN 1 ELSE 0 END,
    MIN(server_items.media_type),
    MIN(server_items.title),
    MIN(server_items.release_year),
    COUNT(source_matches.server_item_id)
FROM source_matches
JOIN server_items ON server_items.id = source_matches.server_item_id
GROUP BY source_matches.canonical_id;
