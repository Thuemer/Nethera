BEGIN;
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '30s';
-- Existing explicit manual/off preferences remain unchanged. New, unconfigured
-- routers use the application automatic default without an invented ISP speed.
ALTER TABLE priority_bandwidth ADD COLUMN IF NOT EXISTS automatic BOOLEAN NOT NULL DEFAULT FALSE;
COMMIT;
