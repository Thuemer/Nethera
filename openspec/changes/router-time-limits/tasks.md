## 1. Prerequisites and spike

- [ ] 1.1 Make sure the shared `RouterFeatureState` and the feature-generic publisher from `router-device-priority` (its group 2) exist; implement them here if this change goes first
- [ ] 1.2 On the Cudy, load a test chain with `meta hour` for one MAC by hand; check that the block starts and ends on the router clock, that established connections are cut, and in which timezone `nft` evaluates
- [ ] 1.3 Check the router timezone setting (`uci get system.@system[0].zonename`) and NTP behaviour after a cold boot without WAN

## 2. Backend: desired state and publishing

- [ ] 2.1 Add `control/TimeDesiredState.build(...)` (router-scoped, valid MACs, paused/empty windows skipped, sorted) plus unit tests
- [ ] 2.2 Register the time feature in the publisher with topic `nethera/<id>/config/time` and `tz` from a new config `nethera.router.timezone` (default `Europe/Vienna`)
- [ ] 2.3 Fire `RouterControlChanged` from `DeviceTimeLimitsResource.save` and `.delete`

## 3. Backend: readback and status

- [ ] 3.1 Add `telemetry/time` to the `TelemetryMessageHandler` topic pattern; add `TelemetryPayloadParser.time()` with validation and a test
- [ ] 3.2 Add `TimeIngestor`, which stores appliedVersion, checkedAt (router ts), error and detail (per-MAC `active`/`blockedNow`) in `RouterFeatureState`
- [ ] 3.3 Fill `timeLimits` in `RouterControlResource.status()` following design D5, including `budget: "unsupported"`
- [ ] 3.4 Integration tests: save → message published; delete → MAC gone; confirmed report → `applied` + `blockedNow`; newer version → `applied: false` without `blockedNow`; offline → `applied: false`; other router's device not listed

## 4. Agent: time controller

- [ ] 4.1 Add `control_time.go`: parse and validate the message (schema, version, MAC, `HH:mm`, max devices/windows)
- [ ] 4.2 Turn each window into nft `meta hour` ranges (split at midnight) in a fw4 include chain; write only when changed, then `fw4 reload`
- [ ] 4.3 Check the timezone against UCI; on a mismatch, apply nothing new and report an error
- [ ] 4.4 Readback from `nft -j list chain`; compute `active`/`blockedNow` per MAC and build the report
- [ ] 4.5 Add a one-minute ticker that recomputes `blockedNow` and publishes only on change; reload daily at 03:05 local time and at boot for DST
- [ ] 4.6 Subscribe to `config/time` after each connect, use a 1-slot channel, save the state on flash and apply it at boot
- [ ] 4.7 Unit tests with a fake clock and `Sources`: midnight split, removal, invalid time, timezone mismatch, DST day, `blockedNow` flip publishes exactly once
- [ ] 4.8 Add the `config/time` subscribe and `telemetry/time` publish rights to the MQTT ACL and the agent install script

## 5. Frontend and docs

- [ ] 5.1 Time-limits page: show "Am Router bestätigt", show "Jetzt gesperrt" only when `applied && blockedNow`, and show "Tagesbudget wird am Router noch nicht durchgesetzt" when `budget === "unsupported"`
- [ ] 5.2 Update `Documentation/router-control-frontend-contract.md` (`budget` field, meaning of `applied` for paused limits)

## 6. Acceptance on the real router

- [ ] 6.1 Set a window that starts in two minutes: the device loses WAN access on time, the status flips to `blockedNow: true`, and access returns at the end
- [ ] 6.2 Test a window across midnight (with the router clock set or on a real night)
- [ ] 6.3 Pause, then delete the limit: the rule is gone on the router each time and the status matches
- [ ] 6.4 Reboot the router without WAN: the rule is active again from flash and the clock warning is reported until NTP syncs
- [ ] 6.5 Stop the backend or broker during a window: blocking continues and the UI shows "nicht bestätigt"
