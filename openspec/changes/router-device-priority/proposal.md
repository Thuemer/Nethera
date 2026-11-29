## Why

Issue #24 (Priorisierung) is only half done. The UI saves a preset with `priorityMode` and assigns it to a device, but the backend never sends that to the router and `GET /api/router-control/status` always returns an empty `priority` map. That is why the frontend can only show "Nur gespeichert". Adblock and website blocking already go all the way to the router and back (#23/#25), so priority is the next feature to get the same pattern.

## What Changes

- The backend works out a desired QoS state for each router: the MAC addresses of devices whose active (not paused) preset assignment has `priorityMode = true`.
- The backend publishes that state as a retained MQTT message on `nethera/<id>/config/qos`. The message carries its own version number, separate from `config/dns`.
- The router agent gets a new QoS controller. It checks the message, applies high priority per MAC (SQM/cake `diffserv4` with nft DSCP marking), removes rules for devices that are no longer in the list, and saves the last valid state on flash.
- The agent reads the result back from the router's live nft/tc state and reports it on `nethera/<id>/telemetry/qos`, listing each MAC that is actually prioritised.
- A new per-feature confirmation row stores the desired and confirmed version for each router and feature (`qos` now, `time` later). The existing DNS row stays as it is.
- `GET /api/router-control/status` fills `priority` with one `{ mode, applied, error? }` entry per device of the router, keyed by device ID. `applied` is true only when the current desired QoS version is confirmed and the router reports that device's MAC.
- `capabilities.qos` tells the frontend when the router cannot do QoS at all (no `sqm-scripts`/`cake`), so the UI can show "nicht unterstützt" instead of "ausstehend".
- The unused classes `model/QoSPolicy.java` and `model/Schedule.java` are removed.

## Capabilities

### New Capabilities
- `router-device-priority`: desired QoS state from presets, MQTT delivery to the agent, applying and removing high priority per MAC on the router, readback, and the `priority` block of the router-control status.

### Modified Capabilities
<!-- None: router control/status is not yet an archived spec (it lives in the open router-telemetry-agent change). -->

## Impact

- **Backend**: `control/RouterControlPublisher` (generalised to several features), new `control/QosDesiredState`, new entity `RouterFeatureState`, `mqtt/TelemetryMessageHandler` + `TelemetryPayloadParser` (new `telemetry/qos` stream), new `QosIngestor`, `boundary/RouterControlResource` (`priority`, `capabilities.qos`).
- **Agent (Go)**: new `router/agent/control_qos.go` + tests, a subscription in `agent.go`, a new saved-state file, and package detection for `sqm-scripts`/`kmod-sched-cake`.
- **Router**: needs `sqm-scripts` (`apk add sqm-scripts luci-app-sqm` or similar) and a WAN bandwidth value. QoS only works when cake knows the line speed.
- **MQTT ACL**: the agent needs to subscribe to `nethera/<id>/config/qos` and publish `nethera/<id>/telemetry/qos`.
- **Frontend**: reads the new `priority` entries and `capabilities.qos`. The data contract in `Documentation/router-control-frontend-contract.md` already covers `priority`. Only the capability flag is new.
- **Docs**: update the router-control contract and record the Cudy acceptance test.
