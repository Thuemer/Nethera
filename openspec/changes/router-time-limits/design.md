## Context

What exists today:
- `DeviceTimeLimit` (one per device): `blockedFrom`, `blockedUntil` (`HH:mm`, validated), `dailyLimitMinutes`, `usedMinutesToday`, `status` (`active`/`paused`), `note`.
- `DeviceTimeLimitsResource` PUT/DELETE validates input and checks ownership, but does **not** fire `RouterControlChanged`.
- Router control already works for DNS (`config/dns` → agent → `telemetry/control` → versioned confirmation). `router-device-priority` generalises this into per-feature state (`RouterFeatureState`) and per-feature topics. This change reuses that work.

Router: Cudy WR3000S, OpenWrt 25.12, fw4/nftables, timezone configured through UCI.

## Goals / Non-Goals

**Goals:**
- Inside the blocked window, a device has no internet access through the router (forwarded traffic is dropped). Outside the window it has normal access.
- Windows that cross midnight (`22:00`–`06:30`) work.
- Enforcement keeps running when the backend, broker or internet is down, and after a reboot.
- Pausing or deleting a limit reliably removes the rule.
- `blockedNow` reflects the router's own clock and rule, not a computation in the browser or backend.

**Non-Goals:**
- Enforcing the daily budget (`dailyLimitMinutes`). That needs a usage counter measured on the router per MAC, which belongs in a separate change.
- Different windows per weekday. The model has one daily window. Weekdays can be added later through the nft `meta day` match.
- Blocking LAN-internal traffic (printer, NAS). Only forwarding to WAN is blocked.
- Applying the preset-level time fields (`SecurityPreset.blockedFrom/Until`).

## Decisions

### D1: Enforce on the router with nft `meta hour`, not with backend-driven toggles
```
chain nethera_time {
  type filter hook forward priority filter - 4; policy accept;
  ether saddr aa:bb:cc:dd:ee:01 oifname @wan meta hour "22:00"-"23:59:59" drop
  ether saddr aa:bb:cc:dd:ee:01 oifname @wan meta hour "00:00"-"06:30"   drop
}
```
- **Why:** The router decides from its own clock, so no backend or broker is needed at window start. A backend that toggles rules on a schedule would stop enforcing during every outage.
- **Midnight:** the agent always splits a crossing window into two ranges (shown above), instead of relying on nft's handling of `from > until`, which differs between versions.
- **Alternative:** cron entries that add and remove rules. Missing a cron tick, for example during a reboot, leaves the wrong state. Rules that are always loaded do not have that problem.
- **Alternative:** the OpenWrt parental-control UCI rules (`firewall.@rule` with `start_time`/`stop_time`). These work, but they mix with the user's own firewall config and are harder to read back exactly.
- **Existing connections:** nft `forward` drops packets of established connections too, so an ongoing stream stops at window start. The established/related accept in fw4 runs at `priority filter`, so `filter - 4` runs before it, like the DNS block chain at `- 5`.

### D2: Timezone is checked, not converted
nft evaluates `meta hour` in the timezone that `nft` userspace reads when it loads the rules. The message carries `"tz": "Europe/Vienna"`. The agent compares it with `uci get system.@system[0].zonename`:
- Match: apply.
- Mismatch: do not apply, report `error: "Router-Zeitzone X statt Europe/Vienna"`. Blocking at the wrong hours is worse than not blocking.
- **DST:** offsets change twice a year. The agent reloads its nft file once a day at 03:05 local time and on every boot, so a shifted offset is picked up within hours. The acceptance test checks a DST date with a fake clock.
- **Alternative:** convert to UTC in the backend. That breaks twice a year unless the backend republishes on DST days, and it puts the logic in the wrong place.

### D3: Desired state message
```json
{ "v": 1, "version": 1764400000000, "tz": "Europe/Vienna",
  "devices": { "aa:bb:cc:dd:ee:01": [{ "from": "22:00", "until": "06:30" }] } }
```
- Only limits whose `status` is not `paused`, with both `from` and `until` set and different from each other, and whose device belongs to the router with a valid MAC.
- A list per MAC, even though the model has one window today. This keeps the format stable for weekdays or several windows later.
- Sorted maps, so identical content means the same version.

### D4: Readback and `blockedNow`
After applying, the agent reads `nft -j list chain inet fw4 nethera_time`, extracts the MACs and ranges that are actually loaded, and checks for each MAC whether the current router time falls into a loaded range. Report:
```json
{ "v": 1, "ts": 1764400005, "version": 1764400000000, "tz": "Europe/Vienna",
  "devices": { "aa:bb:cc:dd:ee:01": { "active": true, "blockedNow": false } },
  "error": "" }
```
- A one-minute ticker recomputes `blockedNow` from the loaded rules and publishes again **only when a value flips**. The UI then sees "jetzt gesperrt" at most about one minute late, without a report every minute.
- `ts` is the router's clock, so an old retained report does not look fresh.

### D5: Status mapping
For each device of the current router that has a `DeviceTimeLimit` (key = device ID):
- `applied`: the connection is `online` and the time feature version is confirmed, and either the device is desired active and the report lists it with `active: true`, or it is desired paused or without a window and the report does not list it.
- `blockedNow`: only when `applied` is true. In every other case it is left out, since the contract allows only a value confirmed by the router.
- `budget: "unsupported"` when `dailyLimitMinutes` is set. This does not affect `applied` for the window.
- `error`: the per-MAC agent error, or the global error (for example a timezone mismatch).

### D6: Budget is explicitly unsupported
Showing a budget that is not enforced would be dishonest, and the contract forbids treating `usedMinutesToday` as proof. The backend keeps storing it for the later counter change and marks it `unsupported` in the status. A follow-up change ("router usage counter") can add nft counters per MAC with a daily reset and enforcement.

## Risks / Trade-offs

- [Router clock wrong after a cold boot without NTP] → The agent reports `error: "Uhrzeit nicht synchronisiert"` while the system year is below the build year, and still applies the rules from flash. The time is wrong but the rule is there. The acceptance test covers a reboot without WAN.
- [MAC randomisation lets a child get around the block by switching to a new private address] → Known limitation, same as for blocking. Documented in the UI help text, not solved here.
- [Rules drop VPN/DoH traffic only by MAC, so a device behind another NAT router is not covered] → Out of scope for home use.
- [Two features (DNS, time) each reload fw4] → fw4 reloads only when the file of that feature changed. Reloads are cheap (under a second).
- [Preset time fields confuse users because they look like they work] → Open question below. At minimum the UI labels them as not router-enforced.

## Migration Plan

- `drop-and-create` creates the new table rows. No data migration is needed, since time limits keep their current table.
- Rollout order: agent, then backend, then frontend. The agent ignores a missing `config/time`.
- Rollback: publish `devices: {}` (removes all rules), then disable the feature in the backend.

## Open Questions

- Should `SecurityPreset.blockedFrom/blockedUntil` also be enforced, merged with the device limit? Recommendation: decide in a separate change. For now the device limit is the only source.
- Should "pause" be available as a quick toggle for each device in the UI, or only through the form? This doesn't change the backend design.
- Should the window block only WAN, or also Wi-Fi association (for example by deauthenticating the device)? Recommendation: WAN only, since it is simpler and the device stays reachable on the LAN.
