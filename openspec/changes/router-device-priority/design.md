## Context

How router control works today (adblock and website blocking):

```
REST write ──fires──▶ RouterControlChanged ──AFTER_SUCCESS──▶ RouterControlPublisher
                                                               │ builds DnsDesiredState for each router
                                                               │ version++ only when the content changed
                                                               ▼
                                              retained MQTT nethera/<id>/config/dns
                                                               ▼
                                              agent control_dns.go: validate → apply → save to flash
                                                               ▼
                                              retained MQTT nethera/<id>/telemetry/control
                                                               ▼
                                     ControlIngestor → RouterControlState (desired vs applied version)
                                                               ▼
                                     GET /api/router-control/status
```

The UI already stores priority. `SecurityPreset.priorityMode` is a boolean, and `PUT /api/security/devices/{deviceId}/preset/{presetId}` already fires `RouterControlChanged`. The status endpoint currently returns `priority: {}`.

Target hardware: a Cudy WR3000S on OpenWrt 25.12 (`apk`, fw4/nftables). No QoS packages are installed on it yet.

## Goals / Non-Goals

**Goals:**
- A device whose active preset has `priorityMode = true` gets measurable precedence over other devices for both upload and download.
- Switching back to normal, or pausing or removing the preset, reliably removes the rule from the router.
- Each device's status is confirmed by reading back the router's real state, never by a sent message or a saved DB value.
- QoS is separate from DNS. A failing QoS apply must not mark DNS as failed, and the other way round.

**Non-Goals:**
- Bandwidth caps or guaranteed rates per device ("max 5 Mbit").
- More than two levels. `mode` is `high` or `normal`, and `low`/"bulk" is out of scope.
- Measuring the bandwidth effect in the backend. Proof is the rule on the router plus a manual test.
- Automatically measuring the WAN line speed. The agent uses a value configured once on the router.

## Decisions

### D1: A separate topic and version per feature (`config/qos`), not an extension of `config/dns`
- **Why:** The contract needs `applied` per rule. With one combined message, a failed `apk add sqm-scripts` would turn adblock "not applied" too. Separate topics also let the agent apply QoS without restarting dnsmasq.
- **Alternative:** a combined `config/control` message. That is simpler to version, but every feature fails as one unit, and the existing `config/dns` contract the agent already relies on would have to change.
- **Consequence:** a new entity `RouterFeatureState(routerId, feature)` with `desiredVersion`, `desiredContent`, `appliedVersion`, `checkedAt`, `error` and `detail` (JSON of what the router reported). `RouterControlState` keeps handling DNS unchanged. `router-time-limits` reuses the same entity with `feature = "time"`.

### D2: The publisher becomes feature-generic
`RouterControlPublisher.prepare()` builds a list of messages for each router: DNS (unchanged) plus one per registered feature. Each feature provides `topic`, `buildContent(routerId, snapshot)` and a state lookup. The versioning (clock-based, bumped only when the content changes, `force` at startup) moves into a shared helper. This keeps today's guarantees: the message goes out only after commit, versions stay in order (`synchronized`), and a startup resend covers a broker that lost its retained messages.

### D3: Desired QoS state = a sorted list of MACs
```json
{ "v": 1, "version": 1764400000000, "high": ["aa:bb:cc:dd:ee:01", "aa:bb:cc:dd:ee:07"] }
```
- A device counts as `high` when it belongs to the router, has a valid MAC, and has a non-paused assignment whose preset has `priorityMode = true`.
- Sorted and de-duplicated, so an unchanged state produces identical JSON and no new version.
- Every device not in the list is `normal`. That makes "remove the old rule" automatic: the agent always writes the complete rule set.

### D4: On the router, cake `diffserv4` on WAN plus an nft chain that marks prioritised MACs with DSCP
```
upload:   LAN client ──▶ nft (fw4 include) "ether saddr <mac> → ip dscp set cs4 + ct mark set 0x4e"
                         ──▶ WAN egress cake diffserv4 → Video tin (high)
download: WAN ingress ──▶ ifb (sqm) with act_ctinfo restores DSCP from ct mark
                         ──▶ cake diffserv4 → Video tin
```
- `sqm-scripts` with `cake`/`piece_of_cake` and `diffserv4` is the standard OpenWrt route and needs no custom kernel modules beyond `kmod-sched-cake`/`kmod-sched-ctinfo`.
- Download priority only works if DSCP comes back from conntrack (`ctinfo`) on the ingress ifb. Without that, only upload would be prioritised. The **spike in task group 1** checks this on the Cudy before the agent code is written.
- `cs4` → cake "Video" tin (high), not `ef`/Voice. The Voice tin has a small bandwidth share, and a heavy download in it would get throttled.
- nft file: `/usr/share/nftables.d/chain-pre/mangle_prerouting/90-nethera-qos.nft` (or a fw4 table-post include with its own chain, like DNS). Rules are written only when they changed, followed by `fw4 reload`.
- **Alternative:** `qosify` (eBPF, maintained by OpenWrt). It is lighter, but it classifies by IP/port/DNS name, not MAC. Device IPs change through DHCP, so the agent would have to translate MAC→IP on every lease change. That is fragile.
- **Alternative:** plain `tc` HTB classes. They need line speed and class management by hand, which means more code and more ways to break.

### D5: Readback is the live router state, not the files written
After applying, the agent runs:
- `nft -j list chain …` and parses the MACs that actually have the marking rule,
- `tc -s qdisc show dev <wan>` (and the ifb) to check that cake is active with `diffserv4`.

It then reports:
```json
{ "v": 1, "ts": 1764400005, "version": 1764400000000,
  "supported": true, "shaper": true,
  "high": ["aa:bb:cc:dd:ee:01"], "error": "aa:bb:cc:dd:ee:07: …" }
```
- `supported: false` means `sqm-scripts` or `cake` is missing and could not be installed. The backend shows this as `capabilities.qos = false`.
- `shaper: false` means the rules exist but cake is not running, for example because the WAN speed is not configured. Then no device counts as applied: a DSCP mark without a shaper does nothing.

### D6: Status mapping in the backend
For each device of the current router (key = device ID):
- `mode` = `high` if its MAC is in the desired list, otherwise `normal`.
- `applied` = `connection == "online"`, the feature version is confirmed, `shaper == true`, and either the MAC is in the reported `high` list (when `mode == high`) or it is not (when `mode == normal`).
- `error` is the agent error for that MAC, or the global error.

This follows the contract: `applied` only for the current desired version, and only from a fresh readback.

### D7: Auto-install like adblock
When `high` is not empty and `sqm-scripts` is missing, the agent runs `apk update && apk add sqm-scripts kmod-sched-cake kmod-sched-ctinfo` once, configures an SQM instance on the WAN device, and enables it. The line speed comes from the agent config (`qos_download_kbit` / `qos_upload_kbit`, both mandatory). Without it the agent reports `shaper: false, error: "WAN-Geschwindigkeit nicht konfiguriert"`.

## Risks / Trade-offs

- [The Cudy firmware lacks `kmod-sched-ctinfo`, so download priority is impossible] → The spike checks this first. Fallback: prioritise upload only, report `detail: "download nicht priorisiert"`, and show it in the UI.
- [SQM with a wrong line speed lowers throughput for everyone] → Speeds are set explicitly in the agent config (not guessed). The acceptance test measures speed with and without SQM.
- [Hardware offloading (`flow_offloading_hw`) bypasses cake] → The agent disables software/hardware flow offloading while QoS is active, reports this in `detail`, and restores the previous setting when the last device goes back to normal.
- [Many restarts when users click around] → The agent only applies the newest message (same 1-slot channel as DNS) and only reloads when a file changed.
- [MAC randomisation on phones] → Priority follows the MAC that was synced. A new random MAC is a new device. This is a known limitation, documented, and the same as for blocking.

## Migration Plan

- The DB uses `drop-and-create`, so the new table appears automatically. In LeoCloud this means a reset, as with earlier changes.
- Rollout order: agent first (it ignores a missing `config/qos`), then backend, then frontend.
- Rollback: the backend stops publishing `config/qos`, and the agent keeps the last state on flash. To remove all QoS, publish `high: []`, then stop the agent.

## Open Questions

- Should high priority also be allowed per **group** (DeviceGroup) and not just per preset? Recommendation: not now. Presets are the only place the UI sets it.
- Is cs4/Video the right tin, or should gaming devices go to Voice? This needs a measurement on the Cudy.
- Should the agent install SQM by itself (D7), or should a backend action trigger it, like the adblock install button? Recommendation: by itself, matching adblock, with `capabilities.qos` as the visible result.
