## ADDED Requirements

### Requirement: Desired time state is derived from device time limits
The backend SHALL derive, for each router, a map from device MAC address to its blocked windows. A device SHALL be included only when it belongs to that router, has a valid MAC address, and has a time limit whose status is not `paused` with `blockedFrom` and `blockedUntil` set and different from each other.

#### Scenario: Active window
- **WHEN** device 12 with MAC `aa:bb:cc:dd:ee:01` has an active limit `22:00`–`06:30`
- **THEN** the desired time state of its router maps `aa:bb:cc:dd:ee:01` to `[{ "from": "22:00", "until": "06:30" }]`

#### Scenario: Paused limit
- **WHEN** the limit of device 12 has status `paused`
- **THEN** the desired time state does not contain its MAC

#### Scenario: Budget only
- **WHEN** a limit has `dailyLimitMinutes = 120` but no blocked window
- **THEN** the desired time state does not contain that device

### Requirement: Time limit changes trigger publishing
Saving or deleting a device time limit SHALL fire `RouterControlChanged`, so the desired time state is published after the transaction commits. The backend SHALL publish the complete desired time state as a retained QoS-1 MQTT message on `nethera/<routerId>/config/time`, containing `v`, a monotonically increasing `version`, the timezone `tz` and `devices`. The version SHALL increase only when the content changed and SHALL be independent of other features' versions. The backend SHALL resend all states once at startup.

#### Scenario: Limit saved
- **WHEN** a user saves a new blocked window for device 12 and the transaction commits
- **THEN** a retained message with a higher `version` containing device 12's MAC is published on `nethera/<id>/config/time`

#### Scenario: Limit deleted
- **WHEN** a user deletes the time limit of device 12
- **THEN** a new version without device 12's MAC is published

### Requirement: Agent enforces blocked windows on the router
The router agent SHALL subscribe to `config/time`, refuse messages with an unknown schema version, a non-positive version, invalid MAC addresses or invalid `HH:mm` times, and apply only the newest valid message. Inside a device's window it SHALL drop that device's traffic forwarded to the WAN, evaluated on the router's clock. A window whose `from` is later than its `until` SHALL cover the time from `from` to midnight and from midnight to `until`. It SHALL remove the rules of every MAC that is no longer listed. It SHALL save the last valid state on flash, apply it at boot without a broker connection, and keep enforcing it while the backend or broker is unreachable.

#### Scenario: Window across midnight
- **WHEN** the window is `22:00`–`06:30` and the router time is `23:15` or `05:00`
- **THEN** forwarded traffic from that MAC to the WAN is dropped

#### Scenario: Outside the window
- **WHEN** the window is `22:00`–`06:30` and the router time is `12:00`
- **THEN** the device has normal internet access

#### Scenario: Limit removed
- **WHEN** a message no longer lists `aa:bb:cc:dd:ee:01`
- **THEN** the router has no time rule for that MAC afterwards

#### Scenario: Backend offline at window start
- **WHEN** the broker is unreachable at `22:00`
- **THEN** the device is still blocked from `22:00`

#### Scenario: Invalid time
- **WHEN** a message contains `"from": "25:00"`
- **THEN** the agent refuses the whole message, keeps the previous rules and reports an error

### Requirement: Agent refuses to apply windows in the wrong timezone
The agent SHALL compare the message's `tz` with the router's configured timezone. On a mismatch it SHALL NOT load new rules and SHALL report an error naming both timezones. The agent SHALL reload its time rules at least once a day and at every boot, so daylight-saving changes take effect.

#### Scenario: Timezone mismatch
- **WHEN** the message has `tz: "Europe/Vienna"` and the router is set to `UTC`
- **THEN** the report has an error naming both timezones and no device is reported as active

### Requirement: Agent reports active rules and current blocking
After every apply, the agent SHALL read the loaded time rules from the router and publish a retained report on `nethera/<routerId>/telemetry/time` with the handled `version`, router timestamp `ts`, `tz`, and per MAC `active` and `blockedNow`. `blockedNow` SHALL be derived from the loaded rules and the router's clock. The agent SHALL recompute `blockedNow` every minute and publish a new report when any value changes.

#### Scenario: Window starts
- **WHEN** the router clock passes `22:00` for a device with window `22:00`–`06:30`
- **THEN** within about one minute a report with `blockedNow: true` for that MAC is published

### Requirement: Router-control status reports time limits per device
`GET /api/router-control/status` SHALL return, under `timeLimits`, one entry per device of the caller's router that has a time limit, keyed by device ID, with `applied`, an optional `blockedNow`, an optional `budget` and an optional `error`. `applied` SHALL be `true` only when the connection is `online`, the router confirmed the current desired time version, and the reported `active` state matches the desired state. `blockedNow` SHALL be included only when `applied` is `true`. When the limit has `dailyLimitMinutes`, the entry SHALL contain `budget: "unsupported"`.

#### Scenario: Confirmed and blocked
- **WHEN** device 12's window is confirmed in the current version and the router reports `blockedNow: true`
- **THEN** `timeLimits["12"]` is `{ "applied": true, "blockedNow": true }`

#### Scenario: Pending
- **WHEN** the window was just changed and the router has only confirmed the previous version
- **THEN** `timeLimits["12"].applied` is `false` and `blockedNow` is absent

#### Scenario: Paused limit confirmed as removed
- **WHEN** device 12's limit is paused and the confirmed report does not list its MAC
- **THEN** `timeLimits["12"].applied` is `true` and `blockedNow` is `false`

#### Scenario: Budget set
- **WHEN** device 12's limit has `dailyLimitMinutes = 120`
- **THEN** `timeLimits["12"].budget` is `"unsupported"`
