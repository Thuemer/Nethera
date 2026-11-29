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

## Remaining acceptance

Fresh normal/private Safari sessions on the actual Mac and iPhone must still be checked by the user. Existing offloaded long-lived sessions can outlive a new rule. Do not claim device acceptance or prevention of arbitrary VPN/unknown DoH tunnels from lab results. The temporary diagnostic SSH key remains until physical router acceptance is complete, as previously agreed.
