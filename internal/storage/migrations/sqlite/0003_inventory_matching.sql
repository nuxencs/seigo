CREATE TABLE source_items (
    id TEXT PRIMARY KEY,
    person_id TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
    remote_account_id TEXT NOT NULL REFERENCES remote_accounts(id) ON DELETE CASCADE,
    library_id TEXT NOT NULL REFERENCES libraries(id) ON DELETE CASCADE,
    connection_id TEXT NOT NULL REFERENCES connections(id) ON DELETE CASCADE,
    provider_kind TEXT NOT NULL,
    remote_id TEXT NOT NULL,
    media_type TEXT NOT NULL CHECK (media_type IN ('movie', 'episode')),
    title TEXT NOT NULL,
    normalized_title TEXT NOT NULL,
    release_year INTEGER NOT NULL,
    series_title TEXT NOT NULL,
    season_number INTEGER NOT NULL,
    episode_number INTEGER NOT NULL,
    duration_ms INTEGER NOT NULL,
    media_path TEXT NOT NULL,
    normalized_path TEXT NOT NULL,
    scanned_at_unix INTEGER NOT NULL,
    UNIQUE (remote_account_id, remote_id)
);

CREATE INDEX source_items_person_idx ON source_items (person_id);
CREATE INDEX source_items_library_idx ON source_items (remote_account_id, library_id);

CREATE TABLE source_provider_ids (
    source_item_id TEXT NOT NULL REFERENCES source_items(id) ON DELETE CASCADE,
    identity_scope TEXT NOT NULL CHECK (identity_scope IN ('direct', 'series')),
    namespace TEXT NOT NULL,
    value TEXT NOT NULL,
    PRIMARY KEY (source_item_id, identity_scope, namespace, value)
);

CREATE INDEX source_provider_identity_idx ON source_provider_ids (identity_scope, namespace, value);

CREATE TABLE manual_matches (
    left_source_item_id TEXT NOT NULL REFERENCES source_items(id) ON DELETE CASCADE,
    right_source_item_id TEXT NOT NULL REFERENCES source_items(id) ON DELETE CASCADE,
    created_at_unix INTEGER NOT NULL,
    PRIMARY KEY (left_source_item_id, right_source_item_id),
    CHECK (left_source_item_id < right_source_item_id)
);

CREATE TABLE source_matches (
    source_item_id TEXT PRIMARY KEY REFERENCES source_items(id) ON DELETE CASCADE,
    canonical_id TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('automatic', 'manual', 'suggested', 'conflict', 'unmatched')),
    reason TEXT NOT NULL
);

CREATE INDEX source_matches_canonical_idx ON source_matches (canonical_id);

CREATE TABLE match_candidates (
    id TEXT PRIMARY KEY,
    person_id TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
    left_source_item_id TEXT NOT NULL REFERENCES source_items(id) ON DELETE CASCADE,
    right_source_item_id TEXT NOT NULL REFERENCES source_items(id) ON DELETE CASCADE,
    status TEXT NOT NULL CHECK (status IN ('suggested', 'conflict')),
    reason TEXT NOT NULL,
    evidence TEXT NOT NULL,
    UNIQUE (left_source_item_id, right_source_item_id),
    CHECK (left_source_item_id < right_source_item_id)
);

CREATE INDEX match_candidates_person_status_idx ON match_candidates (person_id, status);
