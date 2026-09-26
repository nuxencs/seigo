ALTER TABLE connections ADD COLUMN sync_direction TEXT NOT NULL DEFAULT 'send_receive' CHECK (sync_direction IN ('send_only', 'send_receive'));
ALTER TABLE remote_accounts ADD COLUMN sync_direction_override TEXT CHECK (sync_direction_override IS NULL OR sync_direction_override IN ('send_only', 'send_receive'));
