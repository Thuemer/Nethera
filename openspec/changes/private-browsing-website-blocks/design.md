## Context

The installed DNS/time agent is an older verified release. Its website firewall sets depend on clients asking dnsmasq; there is no external DNS enforcement. Preserve the installed agent and the priority worker during the live upgrade.

## Goals / Non-Goals

**Goals:** Apply website-filter protection automatically, handle IPv4/IPv6 and ordinary private browsing, preserve device scope of website rules, and remove owned protection when the final filter is removed.

**Non-Goals:** TLS interception, arbitrary VPN/proxy detection, blocking all HTTPS, or claiming complete protection against explicitly configured unknown encrypted resolvers.

## Decisions

- Generate separate, owned dnsmasq and fw4 includes. Redirect LAN DNS on TCP/UDP 53 to the router for filtered clients; reject TCP/UDP 853 and known dedicated encrypted-DNS IPs on 443 for these clients. Discover the current LAN interface through ubus; do not edit UCI settings.
- Send Apple's documented negative DNS response for mask.icloud.com and mask-h2.icloud.com, and Mozilla's use-application-dns.net canary while a filter is active. These signals apply network-wide because the existing resolver serves the entire LAN. Website restrictions remain per-device; disclose the Private Relay effect in the dashboard.
- Resolve the dedicated relay entrypoints through router-originated DNS, reject their cached destinations for filtered clients, and refresh only owned nft sets with 10-minute timeouts. Seed again after other firewall reloads; avoid recurring whole-firewall reloads. Also negate the observed mask.apple-dns.net CNAME target to cover cached CNAMEs.
- Current builds reconcile protection within DNS control, making errors part of the existing applied acknowledgement. For an already verified older agent, supply an independent guard-only binary/service watching the validated saved desired state, with local health JSON and retry. Never replace the running DNS/time or priority executable for this upgrade.
- Compare generated files before reload; use fw4 check and dnsmasq test before activation, restoring prior includes on failure. Invalid desired state preserves the last valid protection and reports an error.

## Risks / Trade-offs

- Cached relay sessions or offloaded existing connections can outlive a rule change → test new sessions and disclose that browser tabs/network sessions may need reopening.
- Unknown DoH over HTTPS/VPN can bypass a DNS filter → do not claim universal prevention or block all web traffic.
- Canary signals affect unfiltered clients' relay usage → explain the network-wide effect while leaving their website access untouched.
- Global firewall/DNS reloads may be brief → only reload on change; preserve other config files and independently recover from failed reloads.

## Migration Plan

Back up owned/new files and original configuration hashes. Build and test the companion, install under its own name and procd service with a detached rollback, activate using the saved dashboard state, verify DNS signals, syntax and existing services, then cancel rollback. For new installs the updated agent directly includes the guard. Rollback removes only guard files/service and reloads fw4/dnsmasq. No cloud deployment is needed for enforcement.

## Open Questions

Physical Safari/iPhone private-window acceptance requires the user's new browsing sessions; tests cannot prove the exact device behavior without them.

## Safari ODoH follow-up

Physical acceptance failed on both devices: normal Safari blocked HTL but private Safari loaded a cache-busting URL. A bounded header-only capture confirmed a direct Mac TCP connection to the public HTL server despite router NXDOMAIN. WebKit documents default Oblivious DoH in private browsing independently of iCloud+.

Proactively resolve saved network/device domains and their www hostnames through router-originated DNS and populate independent, scoped, expiring website IP sets. Refresh only owned sets; preserve address history through DNS rotation, bounded workers and deadlines. Rebuild target sets on scope or domain changes, retaining cached IPs only while that target's domain list is unchanged. Add Apple's documented DoH hostname and observed CNAME to the known resolver DNS list.

IP enforcement follows the existing per-device firewall model: shared server/CDN addresses can affect other domains. The dashboard must disclose this trade-off. Unknown subdomain/CDN destinations, arbitrary full proxies and offloaded old flows remain outside a guarantee of this DNS/IP filter.
