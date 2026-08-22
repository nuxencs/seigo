CREATE INDEX source_items_migration_identity_idx
    ON source_items (connection_id, remote_id, id);

CREATE TABLE server_items (
    id TEXT PRIMARY KEY,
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
    UNIQUE (connection_id, remote_id)
);

CREATE INDEX server_items_library_idx ON server_items (library_id, id);
CREATE INDEX server_items_media_title_idx ON server_items (media_type, title, release_year, id);
CREATE INDEX server_items_title_idx ON server_items (title, release_year, id);

INSERT INTO server_items (
    id, library_id, connection_id, provider_kind, remote_id, media_type, title,
    normalized_title, release_year, series_title, season_number, episode_number,
    duration_ms, media_path, normalized_path, scanned_at_unix
)
SELECT
    item.id, item.library_id, item.connection_id, item.provider_kind, item.remote_id,
    item.media_type, item.title, item.normalized_title, item.release_year,
    item.series_title, item.season_number, item.episode_number, item.duration_ms,
    item.media_path, item.normalized_path, item.scanned_at_unix
FROM source_items AS item
WHERE item.id = (
    SELECT MIN(candidate.id)
    FROM source_items AS candidate
    WHERE candidate.connection_id = item.connection_id
      AND candidate.remote_id = item.remote_id
);

CREATE TABLE server_provider_ids (
    server_item_id TEXT NOT NULL REFERENCES server_items(id) ON DELETE CASCADE,
    identity_scope TEXT NOT NULL CHECK (identity_scope IN ('direct', 'series')),
    namespace TEXT NOT NULL,
    value TEXT NOT NULL,
    PRIMARY KEY (server_item_id, identity_scope, namespace, value)
);

CREATE INDEX server_provider_identity_idx ON server_provider_ids (identity_scope, namespace, value);

INSERT INTO server_provider_ids (server_item_id, identity_scope, namespace, value)
SELECT DISTINCT server.id, provider.identity_scope, provider.namespace, provider.value
FROM source_provider_ids AS provider
JOIN source_items AS source ON source.id = provider.source_item_id
JOIN server_items AS server
  ON server.connection_id = source.connection_id
 AND server.remote_id = source.remote_id;

CREATE TABLE account_items (
    id TEXT PRIMARY KEY,
    server_item_id TEXT NOT NULL REFERENCES server_items(id) ON DELETE CASCADE,
    remote_account_id TEXT NOT NULL REFERENCES remote_accounts(id) ON DELETE CASCADE,
    scanned_at_unix INTEGER NOT NULL,
    playback_status TEXT NOT NULL DEFAULT 'unwatched' CHECK (playback_status IN ('unwatched', 'in_progress', 'watched')),
    playback_position_ms INTEGER NOT NULL DEFAULT 0,
    last_played_at_unix INTEGER,
    UNIQUE (remote_account_id, server_item_id)
);

CREATE INDEX account_items_account_idx ON account_items (remote_account_id, id);
CREATE INDEX account_items_server_idx ON account_items (server_item_id, remote_account_id);

INSERT INTO account_items (
    id, server_item_id, remote_account_id, scanned_at_unix,
    playback_status, playback_position_ms, last_played_at_unix
)
SELECT
    source.id, server.id, source.remote_account_id, source.scanned_at_unix,
    source.playback_status, source.playback_position_ms, source.last_played_at_unix
FROM source_items AS source
JOIN server_items AS server
  ON server.connection_id = source.connection_id
 AND server.remote_id = source.remote_id;

CREATE TABLE manual_matches_next (
    left_server_item_id TEXT NOT NULL REFERENCES server_items(id) ON DELETE CASCADE,
    right_server_item_id TEXT NOT NULL REFERENCES server_items(id) ON DELETE CASCADE,
    created_at_unix INTEGER NOT NULL,
    PRIMARY KEY (left_server_item_id, right_server_item_id),
    CHECK (left_server_item_id < right_server_item_id)
);

INSERT INTO manual_matches_next (left_server_item_id, right_server_item_id, created_at_unix)
SELECT DISTINCT
    CASE WHEN left_server.id < right_server.id THEN left_server.id ELSE right_server.id END,
    CASE WHEN left_server.id < right_server.id THEN right_server.id ELSE left_server.id END,
    MIN(match.created_at_unix)
FROM manual_matches AS match
JOIN source_items AS left_source ON left_source.id = match.left_source_item_id
JOIN source_items AS right_source ON right_source.id = match.right_source_item_id
JOIN server_items AS left_server
  ON left_server.connection_id = left_source.connection_id
 AND left_server.remote_id = left_source.remote_id
JOIN server_items AS right_server
  ON right_server.connection_id = right_source.connection_id
 AND right_server.remote_id = right_source.remote_id
WHERE left_server.id <> right_server.id
GROUP BY 1, 2;

CREATE TABLE source_matches_next (
    server_item_id TEXT PRIMARY KEY REFERENCES server_items(id) ON DELETE CASCADE,
    canonical_id TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('automatic', 'manual', 'suggested', 'conflict', 'unmatched')),
    reason TEXT NOT NULL
);

CREATE TABLE match_candidates_next (
    id TEXT PRIMARY KEY,
    left_server_item_id TEXT NOT NULL REFERENCES server_items(id) ON DELETE CASCADE,
    right_server_item_id TEXT NOT NULL REFERENCES server_items(id) ON DELETE CASCADE,
    status TEXT NOT NULL CHECK (status IN ('suggested', 'conflict')),
    reason TEXT NOT NULL,
    evidence TEXT NOT NULL,
    UNIQUE (left_server_item_id, right_server_item_id),
    CHECK (left_server_item_id < right_server_item_id)
);

CREATE TABLE legacy_person_media (
    person_id TEXT NOT NULL,
    canonical_id TEXT NOT NULL,
    server_item_id TEXT NOT NULL,
    PRIMARY KEY (person_id, canonical_id, server_item_id)
);

INSERT INTO legacy_person_media (person_id, canonical_id, server_item_id)
SELECT DISTINCT source.person_id, match.canonical_id, server.id
FROM source_matches AS match
JOIN source_items AS source ON source.id = match.source_item_id
JOIN server_items AS server
  ON server.connection_id = source.connection_id
 AND server.remote_id = source.remote_id;

CREATE TABLE playback_observations_next (
    id TEXT PRIMARY KEY,
    person_id TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
    canonical_id TEXT NOT NULL,
    account_item_id TEXT REFERENCES account_items(id) ON DELETE SET NULL,
    remote_account_id TEXT NOT NULL REFERENCES remote_accounts(id) ON DELETE CASCADE,
    provider_kind TEXT NOT NULL,
    event_kind TEXT NOT NULL CHECK (event_kind IN ('observed', 'outbound')),
    playback_status TEXT NOT NULL,
    position_ms INTEGER NOT NULL,
    duration_ms INTEGER NOT NULL,
    last_played_at_unix INTEGER,
    observed_at_unix INTEGER NOT NULL,
    provenance TEXT NOT NULL,
    fingerprint TEXT NOT NULL UNIQUE,
    action_at_unix INTEGER NOT NULL DEFAULT 0,
    time_quality TEXT NOT NULL DEFAULT 'observed' CHECK (time_quality IN ('provider', 'observed', 'outbound')),
    explicit_action INTEGER NOT NULL DEFAULT 0,
    recorded_at_unix_nano INTEGER NOT NULL DEFAULT 0
);

INSERT INTO playback_observations_next (
    id, person_id, canonical_id, account_item_id, remote_account_id, provider_kind,
    event_kind, playback_status, position_ms, duration_ms, last_played_at_unix,
    observed_at_unix, provenance, fingerprint, action_at_unix, time_quality,
    explicit_action, recorded_at_unix_nano
)
SELECT
    id, person_id, canonical_id, source_item_id, remote_account_id, provider_kind,
    event_kind, playback_status, position_ms, duration_ms, last_played_at_unix,
    observed_at_unix, provenance, fingerprint, action_at_unix, time_quality,
    explicit_action, recorded_at_unix_nano
FROM playback_observations;

CREATE TABLE sync_mutations_next (
    id TEXT PRIMARY KEY,
    plan_id TEXT NOT NULL REFERENCES sync_plans(id) ON DELETE CASCADE,
    idempotency_key TEXT NOT NULL UNIQUE,
    canonical_id TEXT NOT NULL,
    destination_account_item_id TEXT NOT NULL REFERENCES account_items(id) ON DELETE CASCADE,
    from_status TEXT NOT NULL,
    from_position_ms INTEGER NOT NULL,
    to_status TEXT NOT NULL,
    to_position_ms INTEGER NOT NULL,
    to_duration_ms INTEGER NOT NULL,
    to_last_played_at_unix INTEGER,
    state TEXT NOT NULL CHECK (state IN ('pending', 'succeeded', 'failed')),
    error_message TEXT NOT NULL,
    applied_at_unix INTEGER
);

INSERT INTO sync_mutations_next (
    id, plan_id, idempotency_key, canonical_id, destination_account_item_id,
    from_status, from_position_ms, to_status, to_position_ms, to_duration_ms,
    to_last_played_at_unix, state, error_message, applied_at_unix
)
SELECT
    id, plan_id, idempotency_key, canonical_id, destination_source_item_id,
    from_status, from_position_ms, to_status, to_position_ms, to_duration_ms,
    to_last_played_at_unix, state, error_message, applied_at_unix
FROM sync_mutations;

CREATE TABLE playback_projections_next (
    person_id TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
    canonical_id TEXT NOT NULL,
    source_observation_id TEXT NOT NULL REFERENCES playback_observations_next(id) ON DELETE RESTRICT,
    playback_status TEXT NOT NULL,
    position_ms INTEGER NOT NULL,
    duration_ms INTEGER NOT NULL,
    last_played_at_unix INTEGER,
    updated_at_unix INTEGER NOT NULL,
    PRIMARY KEY (person_id, canonical_id)
);

INSERT INTO playback_projections_next
SELECT * FROM playback_projections;

CREATE TABLE propagation_writes_next (
    idempotency_key TEXT PRIMARY KEY,
    source_observation_id TEXT NOT NULL REFERENCES playback_observations_next(id) ON DELETE CASCADE,
    destination_account_item_id TEXT NOT NULL REFERENCES account_items(id) ON DELETE CASCADE,
    state TEXT NOT NULL CHECK (state IN ('succeeded', 'failed', 'active')),
    error_message TEXT NOT NULL,
    attempted_at_unix INTEGER NOT NULL
);

INSERT INTO propagation_writes_next (
    idempotency_key, source_observation_id, destination_account_item_id,
    state, error_message, attempted_at_unix
)
SELECT
    idempotency_key, source_observation_id, destination_source_item_id,
    state, error_message, attempted_at_unix
FROM propagation_writes;

CREATE TABLE playback_conflicts_next (
    id TEXT PRIMARY KEY,
    person_id TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
    canonical_id TEXT NOT NULL,
    left_observation_id TEXT NOT NULL REFERENCES playback_observations_next(id) ON DELETE CASCADE,
    right_observation_id TEXT NOT NULL REFERENCES playback_observations_next(id) ON DELETE CASCADE,
    reason TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('open', 'resolved')),
    created_at_unix INTEGER NOT NULL,
    resolved_at_unix INTEGER,
    selected_observation_id TEXT REFERENCES playback_observations_next(id) ON DELETE SET NULL
);

INSERT INTO playback_conflicts_next
SELECT * FROM playback_conflicts;

DROP TABLE playback_projections;
DROP TABLE propagation_writes;
DROP TABLE playback_conflicts;
DROP TABLE sync_mutations;
DROP TABLE playback_observations;
DROP TABLE match_candidates;
DROP TABLE source_matches;
DROP TABLE manual_matches;
DROP TABLE source_provider_ids;
DROP TABLE source_items;

ALTER TABLE manual_matches_next RENAME TO manual_matches;
ALTER TABLE source_matches_next RENAME TO source_matches;
ALTER TABLE match_candidates_next RENAME TO match_candidates;
ALTER TABLE playback_observations_next RENAME TO playback_observations;
ALTER TABLE sync_mutations_next RENAME TO sync_mutations;
ALTER TABLE playback_projections_next RENAME TO playback_projections;
ALTER TABLE propagation_writes_next RENAME TO propagation_writes;
ALTER TABLE playback_conflicts_next RENAME TO playback_conflicts;

CREATE INDEX source_matches_canonical_idx ON source_matches (canonical_id);
CREATE INDEX match_candidates_status_idx ON match_candidates (status, id);
CREATE INDEX playback_observations_person_time_idx ON playback_observations (person_id, observed_at_unix DESC);
CREATE INDEX playback_observations_canonical_idx ON playback_observations (person_id, canonical_id, observed_at_unix DESC);
CREATE INDEX playback_observations_recorded_idx ON playback_observations (recorded_at_unix_nano DESC);
CREATE INDEX sync_mutations_plan_idx ON sync_mutations (plan_id);
CREATE UNIQUE INDEX playback_conflicts_open_idx ON playback_conflicts (person_id, canonical_id) WHERE status = 'open';
CREATE INDEX playback_conflicts_status_time_idx ON playback_conflicts (status, created_at_unix DESC);
