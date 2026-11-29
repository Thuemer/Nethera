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
message and button states. The final generated compatible backend passes 143 tests;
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
transient commands, confirmed device removal and reconnection. The same settings
integration tests also pass on the main ownership model. The initial backend
image is superseded by the corrected, accepted release below.

## Deployed release

- Source `765cb0b7288b39dad62dc0275dfa328dbe528f27`; frontend bytes identical to
  `7019e5c6301ca2549db86d32a92b7de331108bae`.
- Backend `20261129-144400`, digest
  `sha256:56933767564183d4b6482c1c2cca781b91be3d99b4b3655c23493badb21a7cc9`.
- Frontend `20261129-142927`, digest
  `sha256:a3d50be71fe9304a6b7ea4aaf0cb8edde160da6cd04236b35aa74161e33571aa`.
- Both private repositories under `ghcr.io/denizbernecker`, linux/amd64. Rollouts
  complete; running pods match registry digests. Only image fields were patched.
- Backups and machine-readable evidence under
  `~/NetheraBackups/20261129-142927-settings/`; an additional pair of verified
  dumps was taken in `20261129-144400-settings-correction/` before the correction.
- All 14 protected application/Keycloak tables, DNS/time/priority settings,
  protected pod identities/restart counts, secrets, PVCs and unrelated resource
  specifications match the initial snapshot. Telemetry continues updating.
- All 82 static files match the checked image through public HTTPS. Exactly ten
  app files differ from the previous cloud image; public website, topology and
  account/login JavaScript remain byte-identical. Protected APIs reject anonymous
  requests with 401.
- Existing browser authentication succeeded. Live dashboard, concrete network
  blocks, adblock status, priority and three saved time rules loaded correctly.
  The final configuration screen loads actual router values and editable
  controls without HTTP 500. No production settings were submitted in this check.
- Router 1 is online. After the final restart, DNS desired/applied version
  `1795793010793` matches (adblock installed/enabled, no error); time version
  `1795441858079` matches (clock synchronized); priority version `1795963034317`
  matches. Fresh settings readback reports `applied`, no error. Status evidence
  was captured at 2026-11-29 14:47 UTC.

## Rollback and remaining limits

Previous actual cloud images: backend `20261127-155157` at
`sha256:6be482454c2f2300ced883b8acc1459aa2207004d721b42820e60f42095e8d94`,
frontend `20261127-155238` at
`sha256:33c7c9c190514408119ce3ebc29b287bc4f731afbd3266a8d08879f0d5c3b661`.
Keep additive schema/data on image rollback; never delete volumes or restore
stale settings wholesale. The initial backend `20261129-142927` is not a rollback
target because its Config lookup failed. The final correction needs no further
schema changes.

The existing "Kinder Schutz" list consists of unsupported category tokens,
not domains; its error is expected and not evidence that domain blocking failed.
No rule was deleted to hide that limitation. DNS bypass limits and physical
traffic behavior still require controlled client tests.
OpenSpec CLI is not installed on the deployment computer; strict CLI validation
has not been rerun here.

Physical client blocking, priority saturation, LAN/WLAN mode changes and firmware
flashing are not inferred from mocked browser tests or MQTT acknowledgements.
No destructive hardware acceptance test is part of this rollout.
