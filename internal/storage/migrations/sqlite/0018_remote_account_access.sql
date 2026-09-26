ALTER TABLE remote_accounts ADD COLUMN access_mode TEXT NOT NULL DEFAULT 'read_write' CHECK (access_mode IN ('read_only', 'read_write'));
