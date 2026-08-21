ALTER TABLE people ADD COLUMN baseline_account_id TEXT REFERENCES remote_accounts(id) ON DELETE SET NULL;
ALTER TABLE people ADD COLUMN initialized_at_unix INTEGER;

ALTER TABLE source_items ADD COLUMN playback_status TEXT NOT NULL DEFAULT 'unwatched' CHECK (playback_status IN ('unwatched', 'in_progress', 'watched'));
ALTER TABLE source_items ADD COLUMN playback_position_ms INTEGER NOT NULL DEFAULT 0;
ALTER TABLE source_items ADD COLUMN last_played_at_unix INTEGER;

CREATE TABLE playback_observations (
    id TEXT PRIMARY KEY,
    person_id TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
    canonical_id TEXT NOT NULL,
    source_item_id TEXT REFERENCES source_items(id) ON DELETE SET NULL,
    remote_account_id TEXT NOT NULL REFERENCES remote_accounts(id) ON DELETE CASCADE,
    provider_kind TEXT NOT NULL,
    event_kind TEXT NOT NULL CHECK (event_kind IN ('observed', 'outbound')),
    playback_status TEXT NOT NULL,
    position_ms INTEGER NOT NULL,
    duration_ms INTEGER NOT NULL,
    last_played_at_unix INTEGER,
    observed_at_unix INTEGER NOT NULL,
    provenance TEXT NOT NULL,
    fingerprint TEXT NOT NULL UNIQUE
);

CREATE INDEX playback_observations_person_time_idx ON playback_observations (person_id, observed_at_unix DESC);
CREATE INDEX playback_observations_canonical_idx ON playback_observations (person_id, canonical_id, observed_at_unix DESC);

CREATE TABLE sync_plans (
    id TEXT PRIMARY KEY,
    person_id TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
    baseline_account_id TEXT NOT NULL REFERENCES remote_accounts(id) ON DELETE CASCADE,
    status TEXT NOT NULL CHECK (status IN ('preview', 'applying', 'applied', 'failed')),
    created_at_unix INTEGER NOT NULL,
    applied_at_unix INTEGER
);

CREATE INDEX sync_plans_person_time_idx ON sync_plans (person_id, created_at_unix DESC);

CREATE TABLE sync_mutations (
    id TEXT PRIMARY KEY,
    plan_id TEXT NOT NULL REFERENCES sync_plans(id) ON DELETE CASCADE,
    idempotency_key TEXT NOT NULL UNIQUE,
    canonical_id TEXT NOT NULL,
    destination_source_item_id TEXT NOT NULL REFERENCES source_items(id) ON DELETE CASCADE,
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

CREATE INDEX sync_mutations_plan_idx ON sync_mutations (plan_id);
