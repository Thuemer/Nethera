## ADDED Requirements

### Requirement: Desired QoS state is derived from presets
The backend SHALL derive, for each router, the set of device MAC addresses that need high priority. A device SHALL count as high priority only when it belongs to that router, has a valid MAC address, and has an assignment that is not paused to a preset with `priorityMode = true`. Every other device of the router SHALL count as normal priority.

#### Scenario: Active priority preset
- **WHEN** device 12 with MAC `aa:bb:cc:dd:ee:01` is assigned an active preset with `priorityMode = true`
- **THEN** the desired QoS state of its router contains `aa:bb:cc:dd:ee:01`

#### Scenario: Paused assignment
- **WHEN** the assignment of device 12 is set to `paused`
- **THEN** the desired QoS state no longer contains its MAC

#### Scenario: Device of another router
- **WHEN** a priority preset is assigned to a device of router 2
- **THEN** the desired QoS state of router 1 does not contain that device's MAC

### Requirement: Desired QoS state is published as a retained, versioned message
After every committed change to presets, preset assignments or devices, the backend SHALL publish the complete desired QoS state of each affected router as a retained MQTT message on `nethera/<routerId>/config/qos` with QoS 1. The message SHALL contain the schema version `v`, a monotonically increasing `version` and the sorted list `high`. The version SHALL increase only when the content changed. The backend SHALL resend all states once at startup. QoS versions SHALL be independent of DNS versions.

#### Scenario: Priority switched on
- **WHEN** a user assigns a priority preset to a device and the transaction commits
- **THEN** a retained message on `nethera/<id>/config/qos` with a higher `version` and the device's MAC in `high` is published

#### Scenario: Rolled back change
- **WHEN** the transaction that assigns the preset is rolled back
- **THEN** no QoS message is published and the desired version does not change

#### Scenario: Unrelated change
- **WHEN** only a blocklist changes
- **THEN** the QoS desired version stays the same

#### Scenario: SSH mode
- **WHEN** the backend runs in `ssh` telemetry mode
- **THEN** no QoS message is published and `capabilities.qos` is `false`

### Requirement: Agent applies and removes high priority per MAC
The router agent SHALL subscribe to `config/qos`, refuse messages with an unknown schema version, a non-positive version or invalid MAC addresses, and apply only the newest valid message. It SHALL configure the router so that traffic of every listed MAC is classified as high priority in both directions. It SHALL remove the classification for every MAC that is no longer listed. It SHALL save the last valid state on flash and apply it again after a reboot, before any broker connection exists.

#### Scenario: Device returns to normal
- **WHEN** the agent receives a message whose `high` list no longer contains `aa:bb:cc:dd:ee:01`
- **THEN** the router has no priority rule for `aa:bb:cc:dd:ee:01` afterwards

#### Scenario: Invalid MAC
- **WHEN** a message contains `"high": ["aa:bb; rm -rf /"]`
- **THEN** the agent refuses the whole message, changes nothing and reports an error

#### Scenario: Reboot without internet
- **WHEN** the router reboots and cannot reach the broker
- **THEN** the last saved QoS state is applied anyway

### Requirement: Agent reports the real QoS state of the router
After every apply, the agent SHALL read the live firewall and traffic-shaping state of the router and publish a retained report on `nethera/<routerId>/telemetry/qos` containing the handled `version`, the router timestamp `ts`, `supported`, `shaper`, the list `high` of MACs that actually have an active priority rule, and an optional `error`. The report SHALL be derived from the live router state, not from the received message or the files written.

#### Scenario: Shaper not running
- **WHEN** the priority rules exist but the cake shaper is not active on the WAN interface
- **THEN** the report has `shaper: false` and an `error` that explains why

#### Scenario: QoS packages unavailable
- **WHEN** `sqm-scripts` is missing and cannot be installed
- **THEN** the report has `supported: false`

### Requirement: Router-control status reports priority per device
`GET /api/router-control/status` SHALL return, under `priority`, one entry per device of the caller's router, keyed by device ID, with `mode` (`high` or `normal`), `applied` and an optional `error`. `applied` SHALL be `true` only when the router connection is `online`, the router confirmed the current desired QoS version, the shaper is active, and the reported `high` list matches the device's `mode`. `capabilities.qos` SHALL be `false` when the backend cannot publish or the router reported `supported: false`.

#### Scenario: Confirmed priority
- **WHEN** device 12 is desired `high`, the router confirmed the current QoS version with `shaper: true`, and it lists device 12's MAC
- **THEN** `priority["12"]` is `{ "mode": "high", "applied": true }`

#### Scenario: Pending change
- **WHEN** device 12 was just switched to high and the router has only confirmed the previous version
- **THEN** `priority["12"].applied` is `false`

#### Scenario: Router offline
- **WHEN** the router connection is `offline`, even though an earlier report confirmed the current version
- **THEN** every `priority` entry has `applied: false`

#### Scenario: Normal priority confirmed
- **WHEN** device 13 is desired `normal` and the confirmed report does not list its MAC
- **THEN** `priority["13"]` is `{ "mode": "normal", "applied": true }`

### Requirement: Unused QoS placeholder classes are removed
The backend SHALL NOT contain the unused, non-entity placeholder classes `QoSPolicy` and `Schedule`.

#### Scenario: Build after removal
- **WHEN** the backend is built
- **THEN** it compiles and all tests pass without `model/QoSPolicy.java` and `model/Schedule.java`
