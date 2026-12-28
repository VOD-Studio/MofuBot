ALTER TABLE call_log ADD COLUMN confirmation_id TEXT NOT NULL DEFAULT '';
ALTER TABLE call_log ADD COLUMN confirmation_advanced INTEGER NOT NULL DEFAULT 0;
