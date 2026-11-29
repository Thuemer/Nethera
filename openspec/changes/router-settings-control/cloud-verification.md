# Compatible cloud release verification - 2026-11-29

## Scope

Based on main `b85d2fe`, with the configuration confirmation regression fix.
Branch: `release/router-settings-cloud`. The separate
`feat/time-schedules-b1` branch is not merged or activated. The existing daily
time rules remain the source. Existing unrelated dirty worktrees are untouched.

The release is generated with `deploy/leocloud/prepare-time-release.mjs`.
It preserves the verified login and shared-router model; the normal main backend
must not be substituted. No Keycloak, account/ownership, router-binary or firmware
deployment is included. Existing DNS/time/priority settings are retained.

## Required migrations

After verified backups and before changing the backend image:

1. `20261127_priority_bandwidth.sql`
2. `20261129_router_settings.sql`
3. `20261129_device_management.sql`

Earlier time/priority migrations must already exist. These three add tables or
columns; they do not seed, replace or delete existing rules or credentials.

## Verification status

The original error was reproduced in an isolated browser with pending
confirmation and a dirty form. After the fix, all 125 frontend/release tests and
the configuration browser fixture pass, including the newly asserted confirmation
message and button states. The generated compatible backend passes 141 tests;
all four browser fixtures (configuration, device management, priority/time and
time-control) pass. Browser API responses are fixtures, not hardware evidence.

Both production databases were backed up on 2026-11-29. Both archives were fully
parsed by pg_restore. An isolated PostgreSQL 15 restore of the application backup
passed all three migrations twice; all original columns and rows in 19 tables
were unchanged. The built backend starts with Hibernate schema validation and
without seed imports. This validation network has no external access.
The first live browser check also found a cloud-adapter defect: the new settings
queries expected `Config.routerId`, which the preserved shared-router model does
not contain. The release adapter now uses the same first-config lookup as the
existing DNS controller. No ownership/schema migration is introduced. The
authenticated settings/device-management MQTT integration test is now included
in the generated release, with the deliberately shared access expectation.
All 143 generated-backend tests pass, including status/adblock reads and writes,
transient commands, confirmed device removal and reconnection. Deployment checks
for this correction are in progress; the initial backend image is not the final
accepted release.
OpenSpec CLI is not installed on the deployment computer; strict CLI validation
has not been rerun here.

Physical client blocking, priority saturation, LAN/WLAN mode changes and firmware
flashing are not inferred from mocked browser tests or MQTT acknowledgements.
No destructive hardware acceptance test is part of this rollout.
