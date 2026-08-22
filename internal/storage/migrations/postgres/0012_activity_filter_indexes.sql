CREATE INDEX sync_runs_state_started_idx ON sync_runs (state, started_at_unix DESC, id DESC);
