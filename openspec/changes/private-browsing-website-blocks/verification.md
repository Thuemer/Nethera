# Verification — 2026-11-29

## Automated

- Entire router Go suite passed with `go test -race ./...` on the Mac and as a Linux test binary with real nft integration enabled in a disposable container.
- A clean build of the committed Debian test image passed the 52 packet checks. Rotating relay destinations retain their original timeout so old cached addresses stay blocked.
- Real dnsmasq in a disposable Linux container returned NXDOMAIN for Apple/Mozilla canaries, the observed relay CNAME target and blocked example domains/subdomains, for A, AAAA and HTTPS records; allowed DNS remained available.
- 52 real-packet checks passed across isolated Linux namespaces. IPv4/IPv6, UDP/TCP DNS redirection, per-device/network scope, common encrypted-DNS endpoints, cached relay destinations, ordinary HTTPS, router-originated DNS and removal are covered. See `router/tests/dns-guard/report.json`.
- Injected DNS syntax, firewall validation/reload and DNS restart failures restore the previous guard-owned includes. Unsafe LAN names are rejected. Empty relay sets after another firewall reload are reseeded without reloading unrelated rules.
- All 125 frontend unit tests, priority/time/DNS browser fixture and compatible cloud release baseline test passed.
- Shell syntax checks and strict OpenSpec validation passed.

## Physical router

Installed `dns-guard-20261129-v3` as a separate binary/procd service. The verified original DNS/time agent and priority worker were not replaced; their process IDs remained 2665 and 1182. Comparison of 24 existing configuration, binary, service and saved DNS/time rule hashes was identical before/after. Only new guard-owned files/service/keep-list were added.

- Existing saved dashboard state was used, without editing or republishing rules.
- Companion health reported `active:true, applied:true` and service enablement/restart succeeded.
- `fw4 check` passed.
- Queries to router DNS and deliberately addressed to public resolvers returned NXDOMAIN for relay names, including TCP DNS. The redirect counter increased.
- Saved network TikTok block returned NXDOMAIN; allowed example.com resolved and HTTPS returned 200.
- Connections to a dedicated DoH resolver and a resolved Apple relay IP were rejected; the corresponding nft counters increased.
- Relay endpoint sets were populated with expiring addresses and the companion refreshed after restart.
- Detached three-minute rollback was cancelled only after the checks passed.

The pre-existing network rule `htl-leonding.at` also covers the configured LeoCloud broker/dashboard hostname. This was disclosed to the user; the saved rule was not altered. Localhost development is unaffected.

## Initial v3 acceptance status (superseded below)

At the v3 checkpoint, fresh normal/private Safari sessions on the actual Mac and iPhone had not yet passed acceptance; see the v4 results below. Existing offloaded long-lived sessions can outlive a new rule. Do not claim device acceptance or prevention of arbitrary VPN/unknown DoH tunnels from lab results. The temporary diagnostic SSH key was retained during this investigation, pending physical acceptance.

## Safari ODoH follow-up — v4

The user reported that the ordinary Safari window blocked HTL but the private
window loaded it on both Mac/iPhone. A cache-busting private request to
`https://www.htl-leonding.at/?nethera-test=20261129-2` succeeded; header-only
capture confirmed a direct Mac TLS connection to `46.30.59.242`. Thus the first
fix was insufficient: private Safari had resolved the address without the
router's DNS. WebKit confirms default private-mode Oblivious DoH.

Added proactive, scoped network/device destination sets, independent of client
DNS, including domain/www lookup, IPv4/IPv6, expiring history, bounded workers,
failure handling and immediate history reset on domain changes. No broad Apple
CDN ranges or mask-api address blocks were added. Added known Apple DoH hostname
and its observed alias to the DNS provider list.

- Router race suite and full Linux nft/resolver suite passed.
- Clean disposable-container packet test passed all 66 checks, including cached
  direct website access before the filter, rejection afterwards, per-MAC scope,
  IPv4/IPv6 and access restored after removing the rules.
- Installed `dns-guard-20261129-v4` through the separate guarded installer.
- Companion health was active/applied; `fw4 check` passed.
- The network destination set contained the actual HTL server; a Mac curl request
  with `--resolve www.htl-leonding.at:443:46.30.59.242` was rejected in 2 ms,
  whereas allowed example.com HTTPS returned 200.
- All 24 original configuration, binary, init and saved-rule hashes still matched;
  original DNS/time agent and priority worker PIDs remained 2665 and 1182.

The user confirmed the fresh private Safari request is blocked on the Mac after
v4. Initially the iPhone still loaded the site with mobile data available. In a
controlled follow-up with mobile data temporarily disabled and WLAN kept on,
the user confirmed the private iPhone request was also blocked. This establishes
acceptance for both devices on the Nethera router path. Cellular connectivity is
outside this router's control; no permanent change to Safari settings is needed.

Shared hosting IP side effects and unknown alternate destinations remain
explicit product limitations; do not equate destination-set coverage with a
universal domain-aware HTTPS firewall.

## Final handoff

Both physical devices passed the private-Safari test on the Nethera WLAN path.
The temporary diagnostic SSH public key was removed specifically by its exact
key material after final checks; other authorized keys were preserved. A new
BatchMode SSH login with the removed key was denied. The guard remains enabled
and automatically follows future saved dashboard website rules.
