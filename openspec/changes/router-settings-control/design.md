## Context

Issue #26 stores routerName, mode, updates, DNS blocking, LAN/gateway IP, guestNetwork and profiling in Config. Only DNS blocking currently reaches the router. The user explicitly requested all existing controls, including mode and automatic firmware updates. Preserve the separately verified DNS/time, priority and DNS-guard workers and the cloud's current account model.

## Goals / Non-Goals

**Goals:** Real readback and acknowledged changes for every existing control; supplementary WLAN credentials for guest/repeater operation; rollback protected connectivity changes; explicit firmware-update opt-in; no replay of legacy database defaults.

**Non-Goals:** Cloud deployment without the deployment procedure; testing destructive network/firmware operations on the user's router without a controlled test; claiming physical validation from mocked or virtual results.

## Decisions

- Add an independent settings worker, MQTT config/settings (non-retained commands) and telemetry/settings (sanitized, retained readback), with unique client ID and no global Last Will. Normal agent builds start this worker; older routers can install a companion without replacing existing binaries.
- GET uses reported router values and capabilities, never Config defaults. Changes carry request ID, monotonic sequence, base revision, issue/expiry times and changed fields only. Reject stale/offline/cross-router requests, duplicates, unknown fields and expired commands. Backend stores no WLAN passwords; secrets exist only in the transient command and root-only router staging/recovery data.
- Use an isolated rpcd/UCI session, restricted package grants and OpenWrt apply/confirm/rollback. Preserve root-only inverse changes before activation so unconfirmed operations can recover after process restart or router reboot. Only restore options still matching this transaction's candidate; never apply another user's pending UCI edits.
- Routername changes system hostname. WLAN edits target discovered LAN APs. Guest network owns separate sections/bridge, subnet, DHCP, WPA2/WPA3-compatible password and an isolated firewall zone, with DNS/DHCP access and WAN-only internet. Never adopt or overwrite unrelated guest sections.
- Gateway mode restores the recorded routed topology. Repeater uses a managed WPA-secured STA uplink attached to WAN while retaining the Nethera LAN. Bridge forwards the discovered wired uplink through an owned software veth pair into the LAN bridge (physical DSA port stays outside it), obtains management addressing upstream and disables local LAN DHCP. Capability checks require bridge netfilter and preserve DNS/time/priority behavior across modes. Mode transitions and LAN/gateway changes require confirmation with automatic rollback.
- Gateway override is optional; empty means the existing automatic WAN default. An explicit gateway installs an owned default route and is validated against the actual uplink subnet. LAN changes validate host address, prefix and overlap against uplink/guest networks.
- Automatic updates persist an opt-in policy and run the official owut upgrade path in a daily maintenance window with a valid clock, no forced image checks or insecure downloads. Keep Nethera binaries/settings through sysupgrade. Report enabled policy and last maintenance result separately. Never flash firmware in automated or physical acceptance tests.
- Profiling controls additional real CPU/memory/uptime metrics published by the settings worker, without reconfiguring existing telemetry.
- Extend the existing compatible release builder with an additive migration, settings resource/state/channel and shared-router adapter while preserving login and all existing DNS/time/priority files.

## Risks / Trade-offs

- Network changes can interrupt connectivity → isolated UCI session, expiry, rollback timer and persistent inverse journal, explicit confirmation and clear UI.
- Bridge changes packet paths → require working bridge netfilter, adapt interface discovery and verify DNS/time/priority in an isolated mode-transition lab before marking support.
- Firmware upgrade can reboot or fail → opt-in, official owut validation, one job per maintenance day, audit result, no force flags and preserved upgrade keep lists. Physical flashing is excluded from tests.
- Existing custom topology may be unsupported → report capability errors instead of overwriting foreign sections or pretending an applied state.
- Stored credentials could leak → never return passwords in readback/errors/logs or database; submit staging content on stdin and protect recovery files.

## Migration Plan

Implement and test frontend/backend/worker and virtual OpenWrt first. Build compatible release without deploying. Install read-only worker on the physical router only when it is reachable and an authorized access path is available; installation itself must not change settings. Preserve existing configuration and validate non-disruptive behavior. Network-changing acceptance needs an explicit controlled dashboard action; firmware uses a fake runner only. Keep #26 In Progress until deployment/hardware checks are complete.

## Open Questions

The previous temporary SSH key was removed. A new authorized access path will be needed for physical installation if no existing router terminal session is available. The router need not stay connected during development.

Implementation: staging uses the public ucode/ubus API with JSON on stdin, independent of rpcd private session directory names. The bridge forwarding worker also keeps an unshaped L2 path with all devices normal. Bridge guest download priority is explicitly rejected because its NAT path hides the station MAC at classification. Device aliases retain the detected name; removal waits for hostapd acknowledgement and a new association restores visibility.

Follow-up: expose board/kernel and WAN/DHCP scalar details through the sanitized projection, and add a boolean hidden property to scoped main-AP changes. Absence of the hidden property denotes an older worker. Keep actual hostname readback and offer Nethera as an explicit draft. Device removal cannot erase client credentials: explain network-forget on the device before removal and automatic reassociation accurately; do not silently add a permanent ban.

Priority uplink follow-up: routed priority uses the kernel's lowest-metric default route and verifies the selected L3 device against current up netifd interfaces, excluding LAN/loopback. It does not assume an interface name or edit uplink UCI. Prefer IPv4 default routing, fall back to IPv6-only. Equal-cost/multipath routes fail explicitly because single-uplink shaping cannot truthfully confirm those topologies. Existing owned-queue cleanup and adaptive-controller interface comparison handle subsequent uplink changes. Bridge mode retains its separate forwarding path.

Automatic bandwidth follow-up: a new database boolean preserves existing explicit manual/off preferences; unconfigured routers default to automatic enabled. Automatic commands use the existing 1 Gbit/s technical safety ceiling in both directions, never an invented measured ISP speed. The owned controller varies both CAKE rates based on observed traffic and latency; the legacy local configuration remains download-only unless automatic mode is explicitly selected. Only fresh automatic-capable, adaptive-upload and valid directional queue readback confirms automatic effect. Manual controls move under advanced settings; device filters read Online and start active.
