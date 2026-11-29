## ADDED Requirements

### Requirement: Device display names preserve detected names
The system SHALL persist a display-name override separately from the detected
name. Telemetry SHALL continue updating the detected name without overwriting the
override, including concurrent refresh. Reset SHALL restore the latest detected
name. Account-scoped writes SHALL reject another account's devices.

#### Scenario: Rename and reset after telemetry refresh
- **WHEN** the user renames an owned device and a newer detected hostname arrives
- **THEN** the custom name remains visible
- **AND** resetting returns the newer detected hostname

### Requirement: Removal waits for router acknowledgement
Removing a WLAN device SHALL disconnect its hostapd association before hiding its
dashboard record and removing its own assignments. Cached telemetry SHALL NOT
restore the record; a new association SHALL make it visible again. Other devices
and rules SHALL remain unchanged. The UI SHALL explain that the device can
reconnect with its saved shared password. Online LAN removal SHALL require cable
disconnection rather than pretending to delete a client-side credential.

#### Scenario: Cached record and reconnection
- **WHEN** the router acknowledges removal of an owned WLAN device
- **THEN** the dashboard hides it despite cached leases
- **AND** a later new hostapd association restores visibility
