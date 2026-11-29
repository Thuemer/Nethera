import unittest

from summarize import summarize


def baseline(rate=60, total=57):
    return {
        "mode": "normal",
        "capacityMbps": rate,
        "clients": ["a", "b"],
        "aggregateMbps": total,
        "receivedMbps": {"a": total / 2, "b": total / 2},
        "preferred": "a",
        "preferredRatio": 1,
        "normalShare": 0.5,
        "seconds": 20,
        "pingMaxMs": 100,
        "queueSamples": [],
    }


def pair(preferred="a", total=54, ratio=3, share=0.25):
    result = baseline(total=total)
    result.update(
        mode="adaptive", preferred=preferred, preferredRatio=ratio, normalShare=share
    )
    return result


class SummaryTest(unittest.TestCase):
    def test_both_directions_and_capacity_are_required(self):
        rows = [baseline(), pair("a"), pair("b")]
        self.assertTrue(all(r["passed"] for r in summarize(rows)))
        self.assertFalse(summarize([baseline(), pair("a")])[1]["passed"])
        rows[1]["preferredRatio"] = 0.8
        self.assertFalse(summarize(rows)[1]["passed"])

    def test_low_goodput_and_starvation_cannot_pass(self):
        rows = [baseline(), pair("a", total=35), pair("b", share=0.01)]
        self.assertFalse(summarize(rows)[1]["passed"])
        self.assertFalse(summarize(rows)[2]["passed"])

    def test_bad_baseline_is_not_controller_acceptance(self):
        rows = [baseline(total=20), pair("a"), pair("b")]
        report = summarize(rows)
        self.assertFalse(report[0]["passed"])
        self.assertIsNone(report[1]["passed"])

    def test_mismatched_probe_baseline_is_unknown_not_success(self):
        rows = [baseline(), pair("a"), pair("b")]
        rows[0]["probeTransport"] = "icmp"
        rows[1]["probeTransport"] = "tcp"
        rows[2]["probeTransport"] = "tcp"
        self.assertIsNone(summarize(rows)[1]["passed"])

    def test_short_starvation_or_preference_reversal_cannot_hide_in_average(self):
        rows = [baseline(), pair("a"), pair("b")]
        rows[1].update(preferred5sMinRatio=0.6, normal5sMinShare=0.2)
        self.assertFalse(summarize(rows)[1]["passed"])

    def test_clock_anomaly_cannot_pass(self):
        rows = [baseline(), pair("a"), pair("b")]
        rows[1]["pingMaxMs"] = 5571006
        self.assertFalse(summarize(rows)[1]["passed"])

    def test_spare_capacity_requires_goodput_but_not_pair_ratio(self):
        row = pair()
        row["clients"] = ["b"]
        row["aggregateMbps"] = 55
        self.assertTrue(summarize([baseline(), row])[1]["passed"])


if __name__ == "__main__":
    unittest.main()
