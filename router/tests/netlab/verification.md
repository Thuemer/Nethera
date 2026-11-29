# Isolated network verification, 28/29 November 2026

These are **simulated Linux devices, not new Mac/iPhone Speedtest results**.
Real-device acceptance remains open. No LeoCloud rollout was performed.

## Environment and method

An independent Debian 13 generic ARM64 QEMU guest (HVF, two vCPUs, 1536 MiB RAM)
ran kernel `6.12.118+deb13-arm64`. The official image SHA512 was checked before
boot. The Mac Docker Desktop kernel lacked CAKE and was not used as a substitute.
All workload traffic and public-address reflector aliases stayed inside newly
created Linux namespaces. The real home router supplied no demo traffic.

Topology: server → ISP HTB/netem bottleneck → router → separate clients A and B.
The server path adds 10 ms, the ISP data path another 10 ms and a bounded queue.
The known ISP rate is set only on the emulated ISP; it is **not passed to the
adaptive controller**. Production Go exports the CAKE arguments, actual MAC/IP
nftables rules and controller configs. Manual 95%-of-link cases are positive
controls, not automatic-capacity results. Network discovery, MQTT/procd and
physical Wi-Fi are outside this lab and have separate checks.

Each static measurement uses four TCP download streams per client, five warm-up
seconds and fifteen measured seconds. Receiver goodput is reported, not offered
load. A separate soak uses sixty measured seconds per direction. The dynamic run
keeps the same controller process while capacity changes 60→10→300→60 Mbit/s.
Its phase figures are **client-interface wire receive rates**, not application
goodput. The phase assessment excludes three seconds after a change (the first
phase excludes warm-up).

## Failure reproduced and candidate selection

- The old profile worked on a conventional congesting FIFO at 60 and 300 Mbit/s,
  but left only about 7.4–7.6 Mbit/s at a 10-Mbit/s link. One early guest clock
  correction produced an impossible ping sample; that sample is invalid and
  flagged, not evidence of enormous real latency. Guest NTP was then disabled,
  and subsequent tests reject clock steps, absent health and missing samples.
- A simulated ISP fast ICMP class held ping around 10 ms while TCP hit the real
  60-Mbit/s bottleneck. The old ICMP controller gave preferred/normal roughly
  28.94/28.24 and 30.97/26.21 Mbit/s: no dependable preference. This reproduces a
  failure mode; it does not prove the real provider uses ICMP priority.
- Kernel `autorate-ingress`, tested alone without the external controller,
  favored the selected device but totaled only about 49–49.35 Mbit/s against a
  57.26-Mbit/s baseline. It was not selected or enabled on the real router.
- The chosen optional TCP handshake probes use the same WAN and port 443 on the
  configured reflectors, no application data, DNS lookup, TLS credentials or
  inbound listener. Failed connects never become success samples. This makes
  the particular ICMP-bypass demo observable. TCP handshakes can themselves be
  treated specially on real networks; this is not a universal probe guarantee.
- Active congestion initially acquires observed delivery plus 10%; subsequent
  acquisitions require a >4x mismatch, preventing ordinary TCP/AQM variation
  from driving a downward spiral. Fine reductions are gentler. After two clear,
  loaded seconds an upward gain of 25% speeds recovery to a newly faster link.
  A too-eager intermediate acquisition caused a 7.90-Mbit/s short result and a
  slow dynamic recovery; both remain in the saved reports.

## Final static and long-run results

| ISP capacity | Measurement | Preferred / normal Mbit/s | Total | Matching unshaped baseline |
| --- | --- | ---: | ---: | ---: |
| 10 | 15 s, A preferred | 6.57 / 2.17 | 8.74 | 9.65 |
| 10 | 15 s, B preferred | 6.50 / 2.10 | 8.60 | 9.65 |
| 60 | 15 s, A preferred, shared FIFO | 37.96 / 17.76 | 55.71 | 57.25 |
| 60 | 15 s, B preferred, shared FIFO | 38.17 / 16.99 | 55.15 | 57.25 |
| 300 | 60 s, A preferred, ICMP bypass | 197.36 / 86.79 | 284.14 | 286.89 |
| 300 | 60 s, B preferred, ICMP bypass | 191.68 / 93.78 | 285.45 | 286.89 |

In the 300-Mbit/s soak the selected device remained ahead in every recorded
five-second window (minimum ratios 1.61 and 1.38); normal traffic retained at
least 20.9% and 24.5% in those windows. Totals were about 99% of the matching
unshaped baseline. No fixed 20/35-Mbit/s ceiling was supplied to the controller.

A single preferred client reached 9.02 Mbit/s at 10 and 280.11 Mbit/s at 300.
A normal client alone, with the preferred client idle, reached 9.23 and
284.83 Mbit/s respectively. Different runs vary; a single result above a prior
baseline is not proof that QoS creates capacity. The 10-Mbit/s contention result
still gives up about 9–11% relative to its matching baseline; do not claim exact
100% utilization across all capacities.

## Capacity changes

| Actual ISP rate after change | Assessed phase wire Mbit/s | Preferred/normal ratio |
| --- | ---: | ---: |
| 60 | 57.72 | 2.19 |
| 10 | 8.89 | 2.86 |
| 300 | 272.43 | 1.55 |
| 60 | 57.98 | 2.20 |

The earlier candidate yielded only 152.24 Mbit/s in the fast-link phase. The
chosen recovery behavior reached approximately 300 Mbit/s of configured shaper
rate about five seconds after that step; the first few seconds are not instant
full-capacity service. Whole-run application goodput and per-phase wire values
are different metrics and must not be substituted for each other.

## Acceptance and artifacts

The assessor requires a valid ≥85%-of-nominal baseline, ≥85% of that baseline in
controlled tests, ≥1.5 overall preference ratio in both directions, ≥5% normal
share, and no preference reversal/starvation in recorded five-second windows
where those samples exist. These floors detect regressions; they are not an SLA
or a promise of exact full utilization. Missing/mismatched baselines are unknown,
not success. Kernel, fixture, vendor and probe-binary hashes accompany results.

All final reports pass these checks. Earlier failures remain visible:

- [Original matrix](reports/before-matrix.json)
- [ICMP blind spot and native alternative](reports/probe-blind-before.json)
- [Intermediate acquisition](reports/candidate-acquisition.json)
- [Intermediate TCP failure](reports/tcp-before-guard.json)
- [Earlier slow recovery](reports/tcp-dynamic-before.json)
- [Guarded candidate](reports/tcp-guard-candidate.json)
- [Final 10 Mbit/s](reports/final-10.json)
- [Final short 300 Mbit/s](reports/final-300.json)
- [Final conventional FIFO](reports/final-fifo.json)
- [Final dynamic link](reports/final-dynamic.json)
- [Final sixty-second soak](reports/final-soak.json)

Full raw queue/client samples stayed outside Git; these committed reports retain
receiver outcomes, acceptance decisions and rate ranges. Go race tests, the
Linux device-binding test, actual Bash decision-block tests, assessor tests,
strict OpenSpec and shell/Python syntax checks complement the network runs.

## Real router commissioning

The tested `priority-tcp-20261129-v4` binary and owned controller files were
installed on the Cudy. The three WAN TCP reflectors all answered in a bounded
three-second check. Fresh adaptive TCP start, manual override, restart and
all-normal queue/helper cleanup passed. The original agent kept its PID; all
existing `/etc/config/*`, original agent/init, DNS and time-control hashes matched
the immediate pre-installation snapshot. Stored device wishes were unchanged.
The installation rollback marker was cleared within the verified install,
rather than leaving a timer to silently revert later measurements.

The detached watchdog was also tested across a closed SSH command with both the MQTT worker and a same-binary TCP helper present: only the worker paused, reconciliation completed before resuming it, and the saved wishes stayed unchanged.

Only the priority component and its local adaptive config changed. Both devices
remain Normal as selected by the user; the new method starts when a device is
preferred. No new cloud deployment or migration is needed. The existing upload
limit remains 10 Mbit/s. The actual Mac/iPhone throughput comparison remains
required before claiming the real problem solved. A temporary diagnostic SSH
key remains for that unfinished acceptance and must be removed when it ends.

Background: [upstream controller](https://github.com/lynxthecat/cake-autorate/tree/v3.2.1),
[CAKE manual](https://man7.org/linux/man-pages/man8/tc-cake.8.html),
[netem manual](https://man7.org/linux/man-pages/man8/tc-netem.8.html).
