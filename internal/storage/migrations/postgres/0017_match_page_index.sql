CREATE INDEX IF NOT EXISTS source_matches_status_canonical_idx
    ON source_matches (status, canonical_id, server_item_id);
