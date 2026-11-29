## Why

Issue #27 (Zeitlimits) only saves data today. `PUT /api/device-time-limits/{deviceId}` stores a daily blocked window, a daily budget and a pause status in PostgreSQL. Nothing reaches the router, that endpoint does not even fire `RouterControlChanged`, and `GET /api/router-control/status` always returns `timeLimits: {}`. Parents therefore see a rule that has no effect. The blocked window can be enforced on the router alone. The daily budget cannot yet, because nothing on the router measures each device's usage.

## What Changes

- Saving or deleting a time limit, and syncing devices, fires `RouterControlChanged`.
- The backend works out a desired time state for each router: for each device MAC, the blocked window (`from`/`until`, local `HH:mm`) of every limit whose status is active. Paused or deleted limits are not included.
- The backend publishes that state as a retained MQTT message on `nethera/<id>/config/time` with its own version and the router timezone (`Europe/Vienna`).
- The router agent gets a time controller. It blocks forwarded traffic from each listed MAC inside the window, using nft `meta hour` rules evaluated on the router's own clock. It handles windows that cross midnight, removes rules for MACs that are no longer listed, saves the state on flash, and keeps enforcing it when the backend or broker is unreachable.
- The agent checks that the router's timezone matches the message and reports a mismatch as an error instead of blocking at the wrong hours.
- The agent reports on `nethera/<id>/telemetry/time`: the handled version, the MACs that have an active rule, and for each MAC whether it is `blockedNow`. It sends a new report whenever a window starts or ends.
- `GET /api/router-control/status` fills `timeLimits` with one `{ applied, blockedNow, budget?, error? }` entry per device that has a time limit.
- **Daily budget is out of scope.** When a limit has `dailyLimitMinutes`, its status entry carries `budget: "unsupported"`, and the UI says the budget is not enforced on the router yet. `usedMinutesToday` keeps coming from the browser and is never shown as router-measured.

## Capabilities

### New Capabilities
- `router-time-limits`: desired time-window state from `DeviceTimeLimit`, MQTT delivery, router-side enforcement of each window per MAC including midnight, reboot and timezone, readback with `blockedNow`, and the `timeLimits` block of the router-control status.

### Modified Capabilities
<!-- None: router control/status is not yet an archived spec. -->

## Impact

- **Depends on** `router-device-priority` group 2 (shared `RouterFeatureState` and the feature-generic publisher). Whichever change is implemented first builds that part.
- **Backend**: `boundary/DeviceTimeLimitsResource` (fires the event), new `control/TimeDesiredState`, time feature registration in the publisher, `telemetry/time` stream in `TelemetryMessageHandler`/`TelemetryPayloadParser`, new `TimeIngestor`, `RouterControlResource.status()` (`timeLimits`).
- **Agent (Go)**: new `router/agent/control_time.go` + tests, subscription, saved-state file, a one-minute ticker for `blockedNow`.
- **Router**: no new packages. nftables `meta hour` is part of fw4. The router timezone must be set (`system.@system[0].zonename`).
- **MQTT ACL**: `config/time` subscribe and `telemetry/time` publish for the agent.
- **Frontend**: time-limits page shows router confirmation, "jetzt gesperrt", and the budget-unsupported note.
- **Not changed**: the preset-level fields `SecurityPreset.blockedFrom/blockedUntil/timeLimitMinutes` (see design, Open Questions).
