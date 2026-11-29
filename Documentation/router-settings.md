# Router settings and device management — #26

The configuration page now reads actual settings from the router. Legacy database
configuration defaults are never automatically applied. The original DNS/time
agent remains installed; settings, priority and DNS enforcement run as separate
workers. Existing DNS rules, schedules, accounts and router ownership are retained.

## Available settings

- Router hostname, main WLAN names and new write-only WPA2/WPA3 passwords.
- Guest WLAN with a distinct SSID, protected password, client isolation, DHCP/DNS
  access and IPv4 Internet access. Administration, private destinations and IPv6
  forwarding from guests are rejected. Network-wide website/DNS rules cover guests.
- Gateway, routed WLAN repeater and wired bridge operation. Repeater uses an
  available radio without taking over an existing station interface. Original
  interface options, radio channels and DHCP/RA options are preserved for return
  to Gateway. Bridge obtains its management address from upstream DHCP.
- LAN IPv4 address and optional, subnet-validated gateway override.
- Extra CPU/load, available-memory and uptime measurements (off by default).
- Explicit opt-in attended firmware upgrades at 04:00 in the router's configured
  timezone, once daily, after NTP synchronization. `owut upgrade` performs the
  image/package verification; no force/insecure flags are used. Its status is
  separate from the saved preference. Nethera binaries, configuration and state
  are listed in the sysupgrade keep files. Tests never flash firmware.

Every settings change is a non-retained, expiring command with an actual-state
revision and increasing version. Secrets travel in the transient request, not in
DB desired state, reports, process arguments or logs. A private rpcd UCI session
isolates other LuCI drafts. Changes require confirmation within 120 seconds;
rpcd independently restores unconfirmed changes. A protected inverse journal also
recovers after a worker/router restart. Readback and operational WLAN/interface
checks precede confirmation. Changed external state causes rejection and refresh.

Bridge uplink traffic passes through an owned veth pair instead of joining the
physical WAN switch port directly to the LAN bridge. This keeps wired traffic in
the software filtering path on DSA hardware. Priority classification occurs before
the download queue; normal and preferred main-network devices use separate CAKE tins. With no
preferred devices the forwarding link remains active without shaping. CPU-bound
bridge forwarding can limit throughput on hardware whose line rate exceeds its
CPU forwarding capacity; no fixed demonstration bandwidth cap is installed. Per-guest download priority is unavailable in Bridge mode because NAT hides its destination MAC; such requests are rejected rather than falsely confirmed. Gateway/repeater guest access and bridge guest isolation remain supported.

Kernel background: [DSA forwarding architecture](https://www.kernel.org/doc/html/latest/networking/dsa/dsa.html)
and [bridge netfilter](https://www.kernel.org/doc/html/latest/networking/bridge.html).

## Device names and removal

Device names are display-name overrides. Telemetry continues updating the detected
name separately; **Auf Standard zurücksetzen** uses its latest value. Renaming
never changes device access or DHCP/WLAN configuration.

**Gerät entfernen** waits for a router acknowledgement, disconnects an associated
WLAN station and removes its dashboard entry and its own priority, time/group and
preset assignments. Other devices are untouched. A tombstone prevents cached
telemetry from recreating the entry; a new hostapd association makes it visible
again with its detected name. For online LAN devices the cable must first be
unplugged. A router cannot erase a shared WLAN password saved on a phone/computer:
reconnection with that password remains possible and is explained in the dialog.

## Installation and cloud rollout

Build the router binary using the agent's Go module (Linux/arm64 on WR3000S), then
run `router/install-settings.sh BINARY router/files` **on the router**, with these
files copied there first. The script checks current state, refuses a concurrent
pending settings/firmware operation, adds only missing signed dependencies and
refuses an existing-package upgrade plan. Package hooks are suppressed during
installation so loading bridge support does not change the current forwarding
behavior. Only its own binaries/init/keep/sysctl files are backed up/replaced;
the original main agent and all existing UCI packages are preserved.

Settings, priority and DNS guard share the executable inode to save router flash.
The existing priority/DNS guard init scripts and saved rules remain in place.
Matching kernel packages, `ip-full`, rpcd/ucode and owut are required; the firmware
package list is `router/settings-packages.txt`. Fresh images use the provided
first-boot enable script and bridge sysctl defaults. Unsupported capabilities are
disabled rather than reported as applied.

Generate the shared-router compatible cloud source:

```sh
node deploy/leocloud/prepare-time-release.mjs /tmp/nethera-settings-release WORKTREE
```

Before deploying, back up the database and apply the new additive migrations:

1. `Backend/Nethera/migrations/20261129_router_settings.sql`
2. `Backend/Nethera/migrations/20261129_device_management.sql`

Earlier time/priority migrations remain required on installations that lack them.
Build and deploy backend **and** frontend from that generated directory. The
release keeps the existing LeoCloud login/account code and shared-router access;
it does not roll out the separate ownership model or replace Keycloak. The router
need not be at the deployment computer: MQTT connects it when it is online. Follow
`https://cloud.htl-leonding.ac.at/llms.txt` for the actual LeoCloud deployment.
The compatible release was deployed on 2026-11-29; see the active image digests,
backup/migration order and rollback information in `deploy/leocloud/README.md`.

## Verification and limits

### Cloud verification on 2026-11-29

The configuration confirmation UI used an undefined `report` variable while a
dirty form awaited confirmation. It now reads the current status report. Unit
and browser regressions cover the pending state, disabled save action and usable
confirmation action. Release verification and deployment evidence are recorded
in `openspec/changes/router-settings-control/cloud-verification.md`.
The live check also exposed a missing shared-Config adaptation. The release
generator now uses the existing global Config lookup, without rolling out the
ownership model. The authenticated settings/device integration test runs against
both models. The final live configuration page loads real values successfully;
no network settings, passwords or firmware were changed during acceptance.

- Go regression tests plus disposable OpenWrt rpcd staging, independent timed
  rollback, scoped restart recovery and guest firewall compilation.
- Authenticated PostgreSQL/MQTT integration: account scoping, non-retention,
  password projection, name reset, acknowledged removal and reconnection.
- Frontend unit tests and isolated browser checks for drafts, failures, stale/demo
  state, confirmations, mobile layout and device management.
- Compatible cloud release preserves verified login and existing DNS/time sources.
- Physical WR3000S: installation and readback; rejected expired hostname command;
  actual extra metrics; apply/confirm/rollback; original UCI/rule hashes preserved.
- Physical kernel bridge classifier test uses a separate network namespace and
  synthetic packets only. Both normal/preferred tins receive the expected traffic.

Actual home-network LAN/WLAN/mode switching and firmware flashing were deliberately
not used as automatic acceptance tests. They can interrupt access and require
controlled acceptance using the dashboard's confirmation/rollback flow. Firmware
maintenance is verified with an injected execution function, not a real flash.

## Follow-up: device reconnects and additional details

A shared WLAN credential is saved on the client, not revocable per client from
the router. Removing a device deauthenticates its association and hides the
record after acknowledgement. A phone with auto-join can immediately associate
again and reappear. For the requested later password prompt, choose “Forget
This Network” on the phone before removal, then join again manually later.
Removal does not secretly install a permanent access ban.

The configuration page now distinguishes the actual system hostname from the
WLAN name, and offers Nethera as an explicit draft. A source refresh must not
clear a draft during asynchronous write validation. No hostname is fabricated
or automatically replaced on existing installations.

Additional read-only fields: hardware model, kernel, timezone, LAN mask, WAN
address/protocol/link state and DHCP state/lease. Unreported values are marked
unavailable. The WLAN visibility switch changes only the selected main AP's
hidden option with existing apply/confirm/rollback protection. Hidden SSIDs
are not access protection. Older workers without hidden readback have that
control disabled.

Deploy updated frontend and backend using the compatible release builder.
Install an updated settings worker using the existing installation procedure
for the new readback/visibility contract. No additional database migration is
needed for this follow-up. Existing installations still require both original
20261129 migrations. This follow-up has automated fixture/contract tests; it
has not been installed or tested on the physical router or deployed to LeoCloud.

## Dashboard timezone

Dashboard timestamp formatting uses Europe/Vienna, independent of the browser's
timezone. Legacy LeoCloud telemetry fields (LocalDateTime serialized without
an offset) are interpreted as UTC; offset-bearing timestamps and epoch values
retain their instant. This fixes the one-hour winter offset without hardcoding
a +1 adjustment; summer and DST transitions use the IANA timezone rules.
Only timestamps are converted: user-entered schedule HH:mm values remain
Austrian wall-clock times. This is a frontend release; it does not change the
router clock, existing saved schedules or database timestamps.
