## 1. Contracts and safety

- [x] 1.1 Define settings request/readback schema, actual-state revision, expiry and secret handling.
- [x] 1.2 Verify isolated rpcd UCI apply/confirm/rollback and create recoverable, scoped change plans.

## 2. Router implementation

- [x] 2.1 Implement actual-state discovery, capabilities, router name, LAN/gateway and WLAN changes.
- [x] 2.2 Implement owned guest network isolation and gateway/repeater/bridge transitions with preserved existing control paths.
- [x] 2.3 Implement opt-in firmware maintenance, extra metrics, replay protection, persistence and recovery.
- [x] 2.4 Add independent settings MQTT worker, startup/install/upgrade assets and installation without settings changes.

## 3. Backend and frontend

- [x] 3.1 Add additive state migration, authenticated revision-checked API, transient MQTT publishing and sanitized settings ingestion.
- [x] 3.2 Connect configuration UI to actual values, all controls, required credentials and apply/confirm/rollback feedback.
- [x] 3.3 Extend compatible cloud release generation while preserving existing login/shared-router behavior.

## 4. Verification and delivery

- [x] 4.1 Test invalid/stale commands, scope preservation, credentials, rollback/restart, modes, guest isolation and update scheduling with fake firmware execution.
- [x] 4.2 Verify backend ownership, MQTT contracts, browser behavior and generated cloud release regressions.
- [x] 4.3 Install and verify the settings worker on the physical router when authorized access is available; keep destructive tests explicitly separate.
- [x] 4.4 Document evidence, remaining hardware/deployment requirements and commit/push the implementation without a cloud rollout.

## 5. Additional device management requested during implementation

- [x] 5.1 Add persistent display names, preserve detected names and restore the default name.
- [x] 5.2 Add acknowledged router disconnect/forget with dashboard removal; explain reconnection with the stored shared WLAN password and preserve other devices.
- [x] 5.3 Verify ownership, telemetry refresh, reset, removal/reappearance and cloud release compatibility.

## 6. Follow-up: reconnect explanation and additional settings

- [x] 6.1 Clarify shared-password device removal and report missing API/auth failures accurately.
- [x] 6.2 Expose sanitized hardware/network details and revision-checked WLAN visibility, preserving older agents.
- [x] 6.3 Offer the requested Nethera name as an explicit saved change; verify UI, backend and worker contracts and document rollout.

## 7. Austrian dashboard time

- [x] 7.1 Parse legacy Cloud UTC telemetry explicitly and display all dashboard timestamps in Europe/Vienna, including schedules and DST.
- [x] 7.2 Verify winter/summer/clock-transition cases and independent browser timezones; include shared helper and affected pages in the cloud release.

## 8. Priority follows the active internet uplink

- [x] 8.1 Discover the actual routed uplink without WAN/WWAN naming assumptions; handle failover and reject ambiguous multipath safely.
- [x] 8.2 Verify wired/wireless/PPPoE/cellular, IPv6-only, metrics, missing uplinks and topology changes.
- [x] 8.3 Update only the physical priority worker, verify actual readback and preserve existing router configuration; remove temporary access and publish the fix.

## 9. Automatic upload/download and online-first device filters

- [x] 9.1 Add explicit automatic/manual bandwidth mode, preserve existing manual preferences and require fresh bidirectional automatic readback.
- [x] 9.2 Adapt both directions with the existing owned controller; provide safe defaults and preserve legacy download-only configuration.
- [x] 9.3 Show automatic mode by default with manual bounds under advanced settings; label device filters Online and activate by default.
- [x] 9.4 Verify transitions, missing/old workers, directional rate policies, device filtering and compatible cloud release; document migration and router update.

## 10. Review refinements

- [x] 10.1 Use mutually exclusive Alle Geräte/Online buttons without a duplicate beside search, and prefill advanced fields only from confirmed automatic rates.
- [x] 10.2 Restore the selected main screen and protection subtab on reload through validated URL state, without changing login.
- [x] 10.3 Verify browser behavior and update the isolated local preview before cloud rollout.
