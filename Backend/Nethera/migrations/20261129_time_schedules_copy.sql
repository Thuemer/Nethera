-- Phase B2 (device-time-limits task 1.8): copy the Phase A daily rules (device_time_limit)
-- into schedules. Run right BEFORE switching the backend to nethera.time.source=schedules,
-- after 20261120_time_schedules.sql. Repeatable: a rule that was copied once is never
-- copied again, so rules edited through the old API before the switch are not duplicated.
--
-- Per row (spec "Existing time limits are migrated"):
--   * one schedule named after the device (hostname, else MAC, else "Gerät <id>")
--   * one window on all weekdays from blocked_from to blocked_until, if both are set and differ
--   * one budget on all weekdays with daily_limit_minutes, if greater than 0
--     (Phase A: 0 means unlimited, not "no internet")
--   * one DEVICE assignment with the old status
--   * rows with neither a window nor a budget are skipped
--
-- Status: Phase A only enforced rules that were explicitly re-saved (router_enforcement).
-- A rule that was never sent to the router is copied as 'paused', so the switch does not
-- suddenly enforce something the owner never activated. They can resume it in the new UI.
BEGIN;
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '60s';

-- Remembers which time limit a schedule came from. Not mapped by Hibernate (extra columns are
-- allowed with "validate"); new schedules created through the API leave it empty.
ALTER TABLE schedule ADD COLUMN IF NOT EXISTS migrated_from_time_limit BIGINT;
CREATE UNIQUE INDEX IF NOT EXISTS schedule_migrated_from_time_limit_uk
    ON schedule (migrated_from_time_limit) WHERE migrated_from_time_limit IS NOT NULL;

CREATE TEMP TABLE time_limit_copy ON COMMIT DROP AS
SELECT l.id AS limit_id,
       d.router_id,
       left(coalesce(nullif(trim(d.hostname), ''), nullif(trim(d.mac_address), ''), 'Gerät ' || d.id), 60) AS name,
       CASE WHEN l.blocked_from ~ '^([01][0-9]|2[0-3]):[0-5][0-9](:[0-5][0-9])?$'
             AND l.blocked_until ~ '^([01][0-9]|2[0-3]):[0-5][0-9](:[0-5][0-9])?$'
             AND left(l.blocked_from, 5) <> left(l.blocked_until, 5)
            THEN left(l.blocked_from, 5) END AS from_time,
       CASE WHEN l.blocked_from ~ '^([01][0-9]|2[0-3]):[0-5][0-9](:[0-5][0-9])?$'
             AND l.blocked_until ~ '^([01][0-9]|2[0-3]):[0-5][0-9](:[0-5][0-9])?$'
             AND left(l.blocked_from, 5) <> left(l.blocked_until, 5)
            THEN left(l.blocked_until, 5) END AS until_time,
       CASE WHEN l.daily_limit_minutes BETWEEN 1 AND 1440 THEN l.daily_limit_minutes END AS minutes,
       CASE WHEN l.status = 'active' AND l.router_enforcement THEN 'active' ELSE 'paused' END AS status,
       l.device_id
FROM device_time_limit l
JOIN device d ON d.id = l.device_id
WHERE d.router_id IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM schedule s WHERE s.migrated_from_time_limit = l.id);

DELETE FROM time_limit_copy WHERE from_time IS NULL AND minutes IS NULL;

INSERT INTO schedule (router_id, name, migrated_from_time_limit)
SELECT router_id, name, limit_id FROM time_limit_copy;

INSERT INTO schedule_window (schedule_id, position, weekdays, from_time, until_time)
SELECT s.id, 0, 'MO,TU,WE,TH,FR,SA,SU', c.from_time, c.until_time
FROM time_limit_copy c JOIN schedule s ON s.migrated_from_time_limit = c.limit_id
WHERE c.from_time IS NOT NULL;

INSERT INTO schedule_budget (schedule_id, position, weekdays, minutes)
SELECT s.id, 0, 'MO,TU,WE,TH,FR,SA,SU', c.minutes
FROM time_limit_copy c JOIN schedule s ON s.migrated_from_time_limit = c.limit_id
WHERE c.minutes IS NOT NULL;

INSERT INTO schedule_assignment (schedule_id, target_type, target_id, status)
SELECT s.id, 'DEVICE', c.device_id, c.status
FROM time_limit_copy c JOIN schedule s ON s.migrated_from_time_limit = c.limit_id;

-- Overview for the person running it
SELECT count(*) AS copied_time_limits FROM time_limit_copy;
COMMIT;
-- device_time_limit is left untouched (migrations are additive). Rollback before the switch:
--   DELETE FROM schedule WHERE migrated_from_time_limit IS NOT NULL;  -- assignments, windows and
--   budgets follow through ON DELETE CASCADE when the tables were created by 20261120
