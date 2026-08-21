ALTER TABLE playback_observations ADD COLUMN recorded_at_unix_nano INTEGER NOT NULL DEFAULT 0;
UPDATE playback_observations SET recorded_at_unix_nano = observed_at_unix * 1000000000 WHERE recorded_at_unix_nano = 0;
CREATE INDEX playback_observations_recorded_idx ON playback_observations (recorded_at_unix_nano DESC);
