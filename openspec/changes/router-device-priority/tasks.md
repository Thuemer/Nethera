## 1. Spike on the Cudy (before any code)

- [ ] 1.1 Check `apk` availability of `sqm-scripts`, `kmod-sched-cake`, `kmod-sched-ctinfo` on OpenWrt 25.12 / WR3000S and record the result in `Recherche/QoS.md`
- [ ] 1.2 Manually set up SQM (cake, diffserv4) on WAN plus one nft DSCP rule for a test MAC; confirm with `tc -s qdisc` that the Video tin counts packets for upload **and** download
- [ ] 1.3 Check whether flow offloading must be disabled for cake to see the traffic; note the side effects on throughput
- [ ] 1.4 Decide the final nft include path and rule shape (update design.md D4 if it differs)

## 2. Backend: shared feature state

- [ ] 2.1 Add entity `RouterFeatureState` (PK routerId + feature; desiredVersion, desiredContent, appliedVersion, checkedAt, error, detail JSON) with a `versionConfirmed()` helper
- [ ] 2.2 Pull the versioning logic out of `RouterControlPublisher.prepare()` into a shared helper usable by DNS and new features (DNS behaviour unchanged; `RouterControlIT` stays green)
- [ ] 2.3 Let the publisher publish several features per router (DNS + registered features), each to its own retained topic

## 3. Backend: QoS desired state and publishing

- [ ] 3.1 Add `control/QosDesiredState.build(...)` (router-scoped, valid MACs only, paused assignments ignored, sorted, de-duplicated) plus unit tests `QosDesiredStateTest`
- [ ] 3.2 Register the QoS feature with topic `nethera/<id>/config/qos`; check that preset, assignment and device-sync changes fire `RouterControlChanged`
- [ ] 3.3 Remove `model/QoSPolicy.java` and `model/Schedule.java`

## 4. Backend: readback and status

- [ ] 4.1 Extend the `TelemetryMessageHandler` topic pattern with `telemetry/qos`; add `TelemetryPayloadParser.qos()` with validation and a parser test
- [ ] 4.2 Add `QosIngestor`, which stores appliedVersion, checkedAt (router ts), error and detail (`supported`, `shaper`, `high`) in `RouterFeatureState`
- [ ] 4.3 Fill `priority` in `RouterControlResource.status()` per device of the current router following design D6; add `capabilities.qos`
- [ ] 4.4 Extend `RouterControlIT`: switch on → message published; report confirmed → `applied: true`; newer desired version → `applied: false`; offline → `applied: false`; other router's device not included

## 5. Agent: QoS controller

- [ ] 5.1 Add `control_qos.go`: parse and validate the message (schema, version > 0, MAC pattern, max devices)
- [ ] 5.2 Install and configure SQM when needed (as with adblock); WAN speeds come from the agent config, and a missing value gives `shaper: false` with an error
- [ ] 5.3 Write the nft QoS rules only when they changed, then `fw4 reload`; an empty list removes all rules
- [ ] 5.4 Readback via `nft -j list` and `tc qdisc show`; build the report (`supported`, `shaper`, `high`, `error`)
- [ ] 5.5 Subscribe to `config/qos` after every connect, use a 1-slot channel for the newest message, save the state to flash and apply it again at boot
- [ ] 5.6 Unit tests with fake `Sources` (valid/invalid message, removal, shaper missing, unchanged state → no reload)
- [ ] 5.7 Add the `config/qos` subscribe and `telemetry/qos` publish rights to the MQTT ACL and the agent install script

## 6. Frontend and docs

- [ ] 6.1 Priority view: show `capabilities.qos === false` as "Am Router nicht unterstützt"; otherwise use `priority[deviceId].applied` for "Am Router bestätigt"
- [ ] 6.2 Update `Documentation/router-control-frontend-contract.md` (new `capabilities.qos`, meaning of `applied` for `normal`)

## 7. Acceptance on the real router

- [ ] 7.1 Prioritise one device and read the rule back on the Cudy (`nft list`, `tc -s qdisc`); status shows `applied: true`
- [ ] 7.2 Load test: saturate the line from a normal device and measure that the prioritised device keeps low latency and higher throughput
- [ ] 7.3 Switch back to normal: the rule is gone on the router and status shows `normal` + `applied: true`
- [ ] 7.4 Reboot the router without internet: the last QoS state is active again
- [ ] 7.5 Stop the agent or broker: the UI shows "nicht bestätigt" and the saved preset remains
