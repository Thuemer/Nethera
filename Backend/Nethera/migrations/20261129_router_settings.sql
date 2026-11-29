BEGIN;
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '30s';
-- Additive; no default configuration is pushed to existing routers.
CREATE TABLE IF NOT EXISTS router_settings_state (
 router_id BIGINT PRIMARY KEY REFERENCES router(id),
 command_version BIGINT,
 forget_device_id BIGINT,
 request_id VARCHAR(255),
 command_expires_at TIMESTAMP WITH TIME ZONE,
 report TEXT,
 reported_at TIMESTAMP WITH TIME ZONE
);
COMMIT;
