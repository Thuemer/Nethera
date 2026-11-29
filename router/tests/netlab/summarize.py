#!/usr/bin/env python3
"""Assess netlab receiver measurements; never infer pass from queue readback."""

import argparse
import json
import pathlib


def summarize(rows):
    key = lambda r: (
        r["capacityMbps"],
        r.get("probeBypass", False),
        r.get("streamsPerClient", 4),
        r.get("probeTransport", "icmp"),
        r.get("kernel"),
        r.get("productionFixtureSha256"),
        r.get("vendorScriptSha256"),
        r.get("probeBinarySha256"),
        r.get("measuredSeconds"),
        r.get("warmupSeconds"),
    )
    baselines = {
        key(r): r["aggregateMbps"]
        for r in rows
        if r["mode"] == "normal" and len(r["clients"]) == 2
    }
    report = []
    for r in rows:
        base = baselines.get(key(r))
        item = {
            k: v for k, v in r.items() if k not in ("queueSamples", "clientSamples")
        }
        q = r.get("queueSamples", [])
        if q:
            item["observedRateMinMbps"] = min(s["rateMbps"] for s in q)
            item["observedRateMaxMbps"] = max(s["rateMbps"] for s in q)
            item["backloggedSamples"] = sum(s["backlog"] > 0 for s in q)
        item["baselineUtilization"] = r["aggregateMbps"] / base if base else None
        checks = {
            "validTiming": r.get("pingMaxMs", 0) is None
            or r.get("pingMaxMs", 0) < r["seconds"] * 1000
        }
        if "phases" in r:
            for i, phase in enumerate(r["phases"]):
                checks[f"phase{i}UtilizationAtLeast85Percent"] = (
                    phase["aggregateWireMbps"] >= 0.85 * phase["capacityMbps"]
                )
                checks[f"phase{i}PriorityRatioAtLeast1p5"] = (
                    phase["preferredRatio"] >= 1.5
                )
        elif r["mode"] == "normal":
            checks["baselineReaches85PercentOfLink"] = (
                r["aggregateMbps"] >= 0.85 * r["capacityMbps"]
            )
        elif base and base >= 0.85 * r["capacityMbps"]:
            checks["aggregateAtLeast85PercentOfBaseline"] = (
                r["aggregateMbps"] >= 0.85 * base
            )
            if len(r["clients"]) == 2:
                directions = {
                    x["preferred"]
                    for x in rows
                    if key(x) == key(r)
                    and x["mode"] == r["mode"]
                    and len(x["clients"]) == 2
                }
                checks["bothPriorityDirectionsMeasured"] = directions == {"a", "b"}
                checks["preferredRatioAtLeast1p5"] = r["preferredRatio"] >= 1.5
                checks["normalShareAtLeast5Percent"] = r["normalShare"] >= 0.05
                if "preferred5sMinRatio" in r:
                    checks["preferredEvery5sWindowAtLeastEqual"] = (
                        r["preferred5sMinRatio"] >= 1
                    )
                    checks["normalEvery5sWindowAtLeast5Percent"] = (
                        r["normal5sMinShare"] >= 0.05
                    )
        item["checks"] = checks
        item["passed"] = (
            all(checks.values())
            if len(checks) > 1
            else (False if not checks["validTiming"] else None)
        )
        report.append(item)
    return report


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("input")
    p.add_argument("--output")
    args = p.parse_args()
    report = summarize(json.loads(pathlib.Path(args.input).read_text()))
    data = json.dumps(report, indent=2)
    if args.output:
        pathlib.Path(args.output).write_text(data + "\n")
    print(data)
    if any(r["passed"] is False for r in report):
        raise SystemExit(1)
    if any(r["passed"] is None for r in report):
        raise SystemExit(2)


if __name__ == "__main__":
    main()
