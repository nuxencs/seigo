ALTER TABLE playback_observations ADD COLUMN action_at_unix BIGINT NOT NULL DEFAULT 0;
ALTER TABLE playback_observations ADD COLUMN time_quality TEXT NOT NULL DEFAULT 'observed' CHECK (time_quality IN ('provider', 'observed', 'outbound'));
ALTER TABLE playback_observations ADD COLUMN explicit_action BOOLEAN NOT NULL DEFAULT FALSE;

UPDATE playback_observations SET action_at_unix = observed_at_unix WHERE action_at_unix = 0;

CREATE TABLE playback_projections (
    person_id TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
    canonical_id TEXT NOT NULL,
    source_observation_id TEXT NOT NULL REFERENCES playback_observations(id) ON DELETE RESTRICT,
    playback_status TEXT NOT NULL,
    position_ms BIGINT NOT NULL,
    duration_ms BIGINT NOT NULL,
    last_played_at_unix BIGINT,
    updated_at_unix BIGINT NOT NULL,
    PRIMARY KEY (person_id, canonical_id)
);

CREATE TABLE propagation_writes (
    idempotency_key TEXT PRIMARY KEY,
    source_observation_id TEXT NOT NULL REFERENCES playback_observations(id) ON DELETE CASCADE,
    destination_source_item_id TEXT NOT NULL REFERENCES source_items(id) ON DELETE CASCADE,
    state TEXT NOT NULL CHECK (state IN ('succeeded', 'failed', 'active')),
    error_message TEXT NOT NULL,
    attempted_at_unix BIGINT NOT NULL
);

CREATE TABLE playback_conflicts (
    id TEXT PRIMARY KEY,
    person_id TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
    canonical_id TEXT NOT NULL,
    left_observation_id TEXT NOT NULL REFERENCES playback_observations(id) ON DELETE CASCADE,
    right_observation_id TEXT NOT NULL REFERENCES playback_observations(id) ON DELETE CASCADE,
    reason TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('open', 'resolved')),
    created_at_unix BIGINT NOT NULL,
    resolved_at_unix BIGINT,
    selected_observation_id TEXT REFERENCES playback_observations(id) ON DELETE SET NULL
);

CREATE UNIQUE INDEX playback_conflicts_open_idx ON playback_conflicts (person_id, canonical_id) WHERE status = 'open';
CREATE INDEX playback_conflicts_status_time_idx ON playback_conflicts (status, created_at_unix DESC);
