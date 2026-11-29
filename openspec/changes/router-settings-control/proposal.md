## Why

Issue #26 currently saves general router settings to a database without applying or confirming them on OpenWrt. Users need a dashboard driven by real router state that safely changes everyday settings without replacing DNS, schedules or priority configuration.

## What Changes

- Add a separate, authenticated settings command/readback channel and an independently installable settings worker.
- Read actual state before accepting changes; send explicit changed fields only, with revision checks, deadlines and request IDs. Never replay legacy database defaults onto a router.
- Apply everyday router, WLAN/guest and LAN settings through an isolated UCI session with automatic rollback and dashboard confirmation for connectivity changes.
- Present saved, pending, confirmed, failed and rolled-back states clearly; unsupported operations remain explicitly unavailable rather than being simulated by database toggles.
- Extend the compatible cloud release while preserving its current login, shared-router adapter and existing controls.

## Capabilities

### New Capabilities
- `router-settings-control`: Versioned readback, scoped changes and rollback protected dashboard router settings.

### Modified Capabilities

None.

## Impact

Configuration UI, additive backend state/migration and authenticated resource, MQTT routing/publisher, separate Go worker and procd installer, cloud release file list/adaptation, and automated safety/contract tests. No automatic cloud rollout or unsolicited changes to current router settings.
