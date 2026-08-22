UPDATE automation_settings
SET poll_interval_seconds = 1800
WHERE poll_interval_seconds < 1800;
