# OpenWrt agent

The agent collects router telemetry and applies DNS controls (#23/#25). Time
control (#27) builds on Moritz's `b46710a`. Its current hardware verification and
remaining integration work are in
[device-time-limits/verification.md](../../openspec/changes/device-time-limits/verification.md).

## Time-control contract

Subscribe: `nethera/<routerId>/config/time`, QoS 1, retained. The complete desired
state is saved in `/etc/nethera/time-control.json` before applying it. Example
payload (documentation only, do not publish against a real router unchanged):

```json
{
  "v": 1,
  "version": 1,
  "timezone": "Europe/Vienna",
  "untilClockSync": "OPEN",
  "devices": {
    "02:00:00:00:00:01": {
      "windows": [{"days": ["MO", "TU", "WE", "TH", "FR"], "from": "21:00", "until": "07:00"}],
      "budgets": {"SA": 120, "SU": 120},
      "block": null,
      "allow": null
    }
  }
}
```

- Windows are blocked periods, not allowed periods. Their start weekday owns
  overnight windows. Time boundaries have one-minute resolution.
- `block` / `allow`: `null` means none; `{"until": null}` means indefinite;
  `{"until": 1795478400}` expires at that Unix timestamp in seconds. Block wins
  over allow, then windows, then budget. The backend resolves group membership.
- Versions must be positive and monotonic per router. Repeated identical state
  is accepted; older versions or changed state with the same version are rejected.
- An explicit `"devices": {}` removes all time rules. Missing/null is invalid.
  Limits: 256 KiB, 100 devices, 20 windows per device, budget 0-1440 minutes/day.
  A zero budget blocks that day immediately; omit the weekday for no budget.
- NTP must create `/var/run/nethera-ntp-synced`. Before that, `OPEN` applies only
  indefinite overrides; `BLOCK` blocks configured devices except indefinite allow.
  No usage is counted or saved until the clock is synchronized.

Publish: `nethera/<routerId>/telemetry/time`, QoS 1, retained, on a message and
every minute while time control is configured:

```json
{
  "v": 1, "ts": 1795380000, "version": 1,
  "applied": true, "clockSynced": true,
  "devices": {
    "02:00:00:00:00:01": {
      "usedMinutes": 10, "budgetMinutes": 120,
      "blocked": false
    }
  }
}
```

`reason` when blocked: `manual`, `window`, `budget`, `clock`. `budgetMinutes` is
null without a budget today. Errors have `applied: false` plus `error`; device
fields in a failed report are NOT confirmation of live enforcement. The backend
must compare the desired version and check freshness/online state before showing
anything as active. The backend publisher and report ingestion are still pending.

## Isolation and limitations

Own objects: `nethera_time`, `nethera_time_blocked`, `nethera_time_<MAC>` counters.
Own boot include: `/usr/share/nftables.d/table-post/91-nethera-time.nft`. Time
changes use a checked nft transaction, not a full firewall reload. DNS sets,
AdBlocker configuration, LAN bridge traffic and router management are not changed.
A DNS-triggered reload signals a time refresh; other reloads are caught next tick.

Active flowtables are rejected with an explicit error: offloading may bypass the
forward hook. The agent never silently changes that router-wide setting. Private
or changing client MACs require reassignment; this is not bypass-proof identity.

Usage is an estimate based on outgoing traffic above 20 KiB in a sampled minute,
not screen time. The threshold still needs idle/active hardware calibration.
Saved usage (`/etc/nethera/time-usage.json`) is restored after NTP in the selected
timezone. A power loss may lose up to five minutes. These paths are covered by
`router/files/lib/upgrade/keep.d/nethera-agent`.

## Tests

From this directory, with the Go version declared in `go.mod`:

```sh
go test -race ./...
docker build -f test.Dockerfile -t nethera-time-tests .
docker run --rm --network none --cap-add NET_ADMIN \
  -e NETHERA_NFT_INTEGRATION=1 \
  -v "$PWD:/workspace:ro" -w /workspace \
  -v nethera-time27-go-mod:/go/pkg/mod \
  -v nethera-time27-go-build:/root/.cache/go-build \
  nethera-time-tests go test -race -count=1 ./...
```

The real-nft test refuses a pre-existing `fw4` table and runs only in a disposable
container. It preserves actual generated device DNS sets for IPv4 and IPv6.
Populate the module cache with a normal test run in the same Go container first
when using `--network none` on a fresh machine.

`TestTimeHardwareWindow` is a separate opt-in physical test. It requires explicit
approval, a distinct test and management MAC, synchronized time, and no existing
time configuration/objects. It blocks only the test device until a near-future
minute boundary, with an independent 180-second cleanup watchdog. Never run it
as part of unattended deployment or against a household device without consent.

## Website filtering in private browsers

Updated builds automatically apply DNS enforcement with the dashboard DNS state.
TCP/UDP port 53 is redirected to the router for filtered LAN clients; port 853
and dedicated known encrypted-DNS endpoints on 443 are rejected. Network rules
and AdBlock protect the whole LAN; device-only rules enforce DNS only for those
MAC addresses. Router-originated DNS and ordinary HTTPS remain available.

While any filter is active, the shared resolver returns negative responses for
Apple's `mask.icloud.com` / `mask-h2.icloud.com` and Mozilla's
`use-application-dns.net`. This makes Private Relay unavailable **network-wide**;
website restrictions themselves still follow their selected group/device scope.
The observed Apple CNAME target and Apple's documented DoH hostname are also negated.
Safari private browsing additionally uses Oblivious DoH by default, independently
of iCloud+. [WebKit describes this behavior](https://webkit.org/blog/15697/private-browsing-2-0/).
Explicit website domains and their www hostnames are proactively resolved by the
router into separate network/per-MAC IPv4/IPv6 sets. These reject direct cached
or externally resolved connections without depending on client DNS. Domain-list
changes clear the previous address history; unchanged domains retain rotating
addresses for their remaining timeout. Shared server/CDN IPs can affect other
websites, as the dashboard explains. Unknown subdomain or alternate CDN addresses
are not exhaustively discoverable from a parent-domain lookup. Dedicated relay addresses are
resolved by the router and rejected only for protected clients, including cached
addresses; their own runtime nft sets refresh without reloading other sets.

Sources: [Apple network guidance](https://developer.apple.com/icloud/prepare-your-network-for-icloud-private-relay/),
[Mozilla canary](https://support.mozilla.org/en-US/kb/configuring-networks-disable-dns-over-https),
[dnsmasq manual](https://thekelleys.org.uk/dnsmasq/docs/dnsmasq-man.html).
Private browsing itself does not exempt network rules. Arbitrary VPNs, proxies,
unknown manually selected DoH services, and already offloaded long-lived sessions
are outside the guarantee of a DNS filter; do not label this as universal VPN
prevention. Reopen sessions for physical acceptance testing.

### Upgrade a router retaining its verified DNS/time agent

Use the standalone guard when replacing the existing agent would risk unrelated
features. Build from `router/agent`:

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath \
  -ldflags '-s -w -X main.version=dns-guard-20261129-v4' -o nethera-dns-guard .
```

Deliver the binary, `router/install-dns-guard.sh` and
`router/files/etc/init.d/nethera-dns-guard` to a private staging directory on the
router (use distinct destination names for the binary and init script). Run:

```sh
sh install-dns-guard.sh ./binary ./init
```

The installer backs up previous guard-owned files, validates and applies the
saved dashboard state, enables a separate procd service, and installs its
sysupgrade keep list. It does not replace the installed DNS/time or priority
executables, edit UCI or alter saved rules. No cloud rollout is required for
router enforcement. The companion retries state changes every five seconds;
health is `/tmp/nethera-dns-guard-status.json`. For the old agent, its cloud DNS
acknowledgement does **not** attest to companion health. New agent builds include
guard errors in the existing DNS acknowledgement. When upgrading to those builds,
stop/disable and remove the companion service first so there is one owner.

Owned generated files: `nethera-dns-guard.conf` in the current dnsmasq include
directory, and `/usr/share/nftables.d/table-post/91-nethera-dns-guard.nft`.
Removing the final filter removes these includes automatically. To uninstall only
the companion, stop/disable `nethera-dns-guard`, remove its owned generated files,
reload `fw4`, restart `dnsmasq`, and remove its binary, init script and keep list.
Do not delete `90-nethera.nft`, time rules, priority rules or saved desired state.

Validation commands and packet-test coverage are in
[tests/dns-guard](../tests/dns-guard/README.md).
