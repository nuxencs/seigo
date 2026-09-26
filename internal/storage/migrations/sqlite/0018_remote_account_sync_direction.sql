ALTER TABLE remote_accounts ADD COLUMN sync_direction TEXT NOT NULL DEFAULT 'send_receive' CHECK (sync_direction IN ('send_only', 'send_receive'));
