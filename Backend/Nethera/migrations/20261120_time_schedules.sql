-- Phase B1 (device-time-limits): reusable schedules, assignments, instant overrides and
-- router time settings. Apply BEFORE starting the new backend (LeoCloud runs with
-- hibernate "validate"). Additive and repeatable: creates tables and columns only.
-- Existing device_time_limit rows are NOT copied here; that happens in
-- 20261129_time_schedules_copy.sql at the switch to nethera.time.source=schedules (B2).
BEGIN;
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '30s';

ALTER TABLE config ADD COLUMN IF NOT EXISTS timezone VARCHAR(255) NOT NULL DEFAULT 'Europe/Vienna';
ALTER TABLE config ADD COLUMN IF NOT EXISTS time_limits_until_clock_sync VARCHAR(255) NOT NULL DEFAULT 'OPEN';
DO $$ BEGIN
    ALTER TABLE config ADD CONSTRAINT config_time_limits_until_clock_sync_check
        CHECK (time_limits_until_clock_sync IN ('OPEN', 'BLOCK'));
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

CREATE TABLE IF NOT EXISTS schedule (
    id BIGSERIAL PRIMARY KEY,
    router_id BIGINT NOT NULL REFERENCES router(id),
    name VARCHAR(255) NOT NULL
);
CREATE INDEX IF NOT EXISTS schedule_router_idx ON schedule (router_id);

-- Value objects of a schedule; replaced as a whole on update
CREATE TABLE IF NOT EXISTS schedule_window (
    schedule_id BIGINT NOT NULL REFERENCES schedule(id) ON DELETE CASCADE,
    position INTEGER NOT NULL,
    weekdays VARCHAR(255) NOT NULL,
    from_time VARCHAR(5) NOT NULL,
    until_time VARCHAR(5) NOT NULL,
    PRIMARY KEY (schedule_id, position)
);

CREATE TABLE IF NOT EXISTS schedule_budget (
    schedule_id BIGINT NOT NULL REFERENCES schedule(id) ON DELETE CASCADE,
    position INTEGER NOT NULL,
    weekdays VARCHAR(255) NOT NULL,
    minutes INTEGER NOT NULL,
    PRIMARY KEY (schedule_id, position)
);

-- target_id is device.id or device_group.id depending on target_type: no foreign key,
-- the backend deletes these rows together with the schedule, device group or device
CREATE TABLE IF NOT EXISTS schedule_assignment (
    id BIGSERIAL PRIMARY KEY,
    schedule_id BIGINT NOT NULL REFERENCES schedule(id) ON DELETE CASCADE,
    target_type VARCHAR(255) NOT NULL CHECK (target_type IN ('DEVICE', 'GROUP')),
    target_id BIGINT NOT NULL,
    status VARCHAR(255) NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'paused')),
    CONSTRAINT schedule_assignment_target_uk UNIQUE (schedule_id, target_type, target_id)
);
CREATE INDEX IF NOT EXISTS schedule_assignment_target_idx ON schedule_assignment (target_type, target_id);

CREATE TABLE IF NOT EXISTS time_override (
    id BIGSERIAL PRIMARY KEY,
    router_id BIGINT NOT NULL REFERENCES router(id),
    target_type VARCHAR(255) NOT NULL CHECK (target_type IN ('DEVICE', 'GROUP')),
    target_id BIGINT NOT NULL,
    mode VARCHAR(255) NOT NULL CHECK (mode IN ('BLOCK', 'ALLOW')),
    until_ts TIMESTAMP(6) WITH TIME ZONE,
    CONSTRAINT time_override_target_uk UNIQUE (target_type, target_id)
);
CREATE INDEX IF NOT EXISTS time_override_router_idx ON time_override (router_id);
COMMIT;
-- Rollback (only before B2, when nothing reads these tables yet):
--   DROP TABLE time_override, schedule_assignment, schedule_budget, schedule_window, schedule;
--   ALTER TABLE config DROP COLUMN time_limits_until_clock_sync, DROP COLUMN timezone;
