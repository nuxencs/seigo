CREATE INDEX playback_observations_account_event_time_idx
    ON playback_observations (account_item_id, event_kind, observed_at_unix DESC);
