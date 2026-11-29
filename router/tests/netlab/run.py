#!/usr/bin/env python3
"""Isolated real-kernel priority acceptance lab; never runs on the home router.

server -- ISP (known bottleneck) -- router (unknown capacity) -- two clients.
Only the ISP is told the connection rate. Rules/queues/controller config are
exported by Go from production generators. procd/MQTT/discovery are excluded.
"""

import argparse
import hashlib
import json
import os
import pathlib
import re
import signal
import subprocess
import threading
import time
import uuid


def cmd(*args, input=None, check=True):
    r = subprocess.run(
        args, input=input, text=True, capture_output=True, timeout=15, check=False
    )
    if check and r.returncode:
        raise RuntimeError(f"{args}: {r.stderr.strip()}")
    return r.stdout


class Lab:
    def __init__(self, args):
        self.args = args
        self.token = "nh" + uuid.uuid4().hex[:6]
        self.names = {n: self.token + n for n in ("server", "isp", "router", "a", "b")}
        self.created = []
        self.children = []
        self.controller = None
        self.stop_sample = threading.Event()
        self.samples = []
        self.root = pathlib.Path("/tmp") / ("nethera-netlab-" + self.token)
        self.root.mkdir(mode=0o700)
        self.fixtures = json.loads(pathlib.Path(args.fixtures).read_text())

    def run(self, ns, *args, **kw):
        return cmd("ip", "netns", "exec", self.names[ns], *args, **kw)

    def spawn(self, ns, *args, **kw):
        p = subprocess.Popen(["ip", "netns", "exec", self.names[ns], *args], **kw)
        self.children.append(p)
        return p

    def link(self, ns1, dev1, ns2, dev2):
        x, y = self.token + "x", self.token + "y"
        cmd("ip", "link", "add", x, "type", "veth", "peer", "name", y)
        cmd("ip", "link", "set", x, "netns", self.names[ns1])
        cmd("ip", "link", "set", y, "netns", self.names[ns2])
        self.run(ns1, "ip", "link", "set", x, "name", dev1)
        self.run(ns2, "ip", "link", "set", y, "name", dev2)
        for ns, dev in ((ns1, dev1), (ns2, dev2)):
            self.run(ns, "ip", "link", "set", "dev", dev, "up")
            self.run(ns, "ethtool", "-K", dev, "tso", "off", "gso", "off", "gro", "off")

    def address(self, ns, dev, addr):
        self.run(ns, "ip", "address", "add", addr, "dev", dev)

    def setup(self):
        for ns in self.names.values():
            cmd("ip", "netns", "add", ns)
            self.created.append(ns)
            cmd("ip", "-n", ns, "link", "set", "lo", "up")
        self.link("server", "eth0", "isp", "server")
        self.link("isp", "down", "router", "wan")
        self.run("router", "ip", "link", "add", "br-lan", "type", "bridge")
        self.run("router", "ip", "link", "set", "br-lan", "up")
        for name, last in (("a", 2), ("b", 3)):
            self.link("router", "lan" + name, name, "eth0")
            self.run("router", "ip", "link", "set", "lan" + name, "master", "br-lan")
            self.run(
                name, "ip", "link", "set", "eth0", "address", f"02:00:00:00:60:0{last}"
            )
            self.address(name, "eth0", f"192.168.60.{last}/24")
            self.run(name, "ip", "route", "add", "default", "via", "192.168.60.1")
        self.address("router", "br-lan", "192.168.60.1/24")
        self.address("router", "wan", "10.21.0.2/24")
        self.address("isp", "down", "10.21.0.1/24")
        self.address("isp", "server", "10.20.0.1/24")
        self.address("server", "eth0", "10.20.0.2/24")
        for ip in ("1.1.1.1", "9.9.9.9", "8.8.8.8"):
            self.address("server", "lo", ip + "/32")
            self.run("isp", "ip", "route", "add", ip + "/32", "via", "10.20.0.2")
        self.run("server", "ip", "route", "add", "default", "via", "10.20.0.1")
        self.run("router", "ip", "route", "add", "default", "via", "10.21.0.1")
        self.run("isp", "ip", "route", "add", "192.168.60.0/24", "via", "10.21.0.2")
        for ns in ("router", "isp"):
            self.run(ns, "sysctl", "-qw", "net.ipv4.ip_forward=1")
        self.run(
            "server",
            "tc",
            "qdisc",
            "add",
            "dev",
            "eth0",
            "root",
            "netem",
            "delay",
            "10ms",
        )
        self.run("router", "ping", "-c", "2", "-W", "1", "1.1.1.1")
        for port in (5201, 5202):
            self.spawn(
                "server",
                "iperf3",
                "-s",
                "-p",
                str(port),
                stdout=subprocess.DEVNULL,
                stderr=subprocess.DEVNULL,
            )
        # Local TCP reflector: accepts handshakes, reads/sends no application data.
        self.spawn(
            "server",
            "python3",
            "-u",
            "-c",
            "import socket; s=socket.socket(); s.setsockopt(socket.SOL_SOCKET,socket.SO_REUSEADDR,1); s.bind(('0.0.0.0',443)); s.listen(128)\nwhile True:\n c,_=s.accept(); c.close()",
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
        )
        # Fail early when the VM/container kernel cannot execute the real scheduler.
        self.run("router", "tc", *self.fixtures["downloadArgs"])
        self.run(
            "router", "tc", "qdisc", "del", "dev", "br-lan", "root", "handle", "7d00:"
        )

    def capacity(self, rate, change=False):
        if not change:
            self.run("isp", "tc", "qdisc", "del", "dev", "down", "root", check=False)
            self.run(
                "isp",
                "tc",
                "qdisc",
                "add",
                "dev",
                "down",
                "root",
                "handle",
                "1:",
                "htb",
                "default",
                "1",
            )
        self.run(
            "isp",
            "tc",
            "class",
            "replace",
            "dev",
            "down",
            "parent",
            "1:",
            "classid",
            "1:1",
            "htb",
            "rate",
            f"{rate}mbit",
            "ceil",
            f"{rate}mbit",
            "burst",
            "16k",
        )
        if self.args.probe_bypass:
            # Model an ISP treating small ICMP probes differently from TCP.
            # The controller is deliberately not told about this scheduling.
            self.run(
                "isp",
                "tc",
                "class",
                "replace",
                "dev",
                "down",
                "parent",
                "1:",
                "classid",
                "1:2",
                "htb",
                "rate",
                "1mbit",
                "ceil",
                "1000mbit",
                "prio",
                "0",
            )
            self.run(
                "isp",
                "tc",
                "filter",
                "replace",
                "dev",
                "down",
                "parent",
                "1:",
                "protocol",
                "ip",
                "pref",
                "1",
                "u32",
                "match",
                "ip",
                "protocol",
                "1",
                "0xff",
                "flowid",
                "1:2",
            )
        # Approximately 100ms queue plus propagation; controlled before the router.
        limit = max(50, int(rate * 1e6 * 0.1 / (1500 * 8)))
        self.run(
            "isp",
            "tc",
            "qdisc",
            "replace",
            "dev",
            "down",
            "parent",
            "1:1",
            "handle",
            "10:",
            "netem",
            "delay",
            "10ms",
            "limit",
            str(limit),
        )

    def stop_controller(self):
        if self.controller and self.controller.poll() is None:
            os.killpg(self.controller.pid, signal.SIGTERM)
            try:
                self.controller.wait(timeout=10)
            except subprocess.TimeoutExpired:
                os.killpg(self.controller.pid, signal.SIGKILL)
                self.controller.wait()
        self.controller = None

    def policy(self, mode, preferred, rate):
        self.stop_controller()
        self.run(
            "router", "nft", "delete", "table", "inet", "nethera_priority", check=False
        )
        for dev in ("wan", "br-lan"):
            self.run("router", "tc", "qdisc", "del", "dev", dev, "root", check=False)
        if mode == "normal":
            return
        self.run("router", "tc", *self.fixtures["uploadArgs"])
        self.run(
            "router",
            "tc",
            *(
                self.fixtures["manualArgs"][str(rate)]
                if mode == "manual"
                else self.fixtures["downloadArgs"]
            ),
        )
        self.run("router", "nft", "-f", "-", input=self.fixtures["rules"][preferred])
        if mode == "native":
            self.run(
                "router",
                "tc",
                "qdisc",
                "change",
                "dev",
                "br-lan",
                "root",
                "handle",
                "7d00:",
                "cake",
                "autorate-ingress",
            )
        if mode == "adaptive":
            # Only filesystem isolation changes; all control parameters come
            # directly from renderAdaptive in production Go.
            config = self.fixtures[
                "tcpConfig" if self.args.probe_transport == "tcp" else "config"
            ].replace(
                "log_file_path_override='/var/run/nethera-priority'",
                f"log_file_path_override='{self.root}'",
            )
            path = self.root / ("config." + self.token + ".sh")
            path.write_text(config)
            env = dict(
                os.environ,
                CAKE_AUTORATE_SCRIPT_PREFIX=str(
                    pathlib.Path(self.args.vendor).resolve()
                ),
                CAKE_AUTORATE_CONFIG_PREFIX=str(self.root),
            )
            with open(self.root / "controller-output.log", "w") as log:
                self.controller = self.spawn(
                    "router",
                    "bash",
                    str(pathlib.Path(self.args.vendor) / "cake-autorate.sh"),
                    str(path),
                    env=env,
                    stdout=log,
                    stderr=log,
                    start_new_session=True,
                )
            time.sleep(2)
            if self.controller.poll() is not None:
                raise RuntimeError(
                    "controller failed: "
                    + (self.root / "controller-output.log").read_text()[-3000:]
                )

    def measure(self, mode, rate, preferred="a", clients=("a", "b"), timeline=None):
        self.capacity(rate)
        self.policy(mode, preferred, rate)
        self.samples = []
        self.stop_sample.clear()

        def sample():
            while not self.stop_sample.is_set():
                try:
                    queues = json.loads(
                        self.run(
                            "router", "tc", "-j", "-s", "qdisc", "show", "dev", "br-lan"
                        )
                    )
                    received = {
                        c: int(
                            self.run(
                                c, "cat", "/sys/class/net/eth0/statistics/rx_bytes"
                            ).strip()
                        )
                        for c in clients
                    }
                    self.samples.append(
                        {
                            "seconds": time.monotonic(),
                            "queues": queues,
                            "clientRxBytes": received,
                        }
                    )
                except (RuntimeError, ValueError, OSError, subprocess.SubprocessError):
                    break
                self.stop_sample.wait(0.5)

        thread = threading.Thread(target=sample)
        thread.start()
        started = time.monotonic()
        wall_started = time.time()
        ping = self.spawn(
            "router",
            "ping",
            "-n",
            "-i",
            "0.2",
            "-w",
            str(self.args.seconds + self.args.omit),
            "1.1.1.1",
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            text=True,
        )
        flows = {}
        transitions = [{"seconds": 0, "capacityMbps": rate}]
        change_errors = []
        stop_changes = threading.Event()

        def change_capacity():
            for at, newrate in timeline or []:
                if stop_changes.wait(max(0, started + at - time.monotonic())):
                    return
                try:
                    self.capacity(newrate, change=True)
                except (
                    RuntimeError,
                    ValueError,
                    OSError,
                    subprocess.SubprocessError,
                ) as exc:
                    change_errors.append(str(exc))
                    return
                transitions.append(
                    {"seconds": time.monotonic() - started, "capacityMbps": newrate}
                )

        changer = threading.Thread(target=change_capacity)
        changer.start()
        try:
            procs = {
                c: self.spawn(
                    c,
                    "iperf3",
                    "-c",
                    "10.20.0.2",
                    "-p",
                    str(5201 if c == "a" else 5202),
                    "-R",
                    "-P",
                    str(self.args.streams),
                    "-t",
                    str(self.args.seconds),
                    "-O",
                    str(self.args.omit),
                    "-J",
                    stdout=subprocess.PIPE,
                    stderr=subprocess.PIPE,
                    text=True,
                )
                for c in clients
            }
            for c, p in procs.items():
                out, err = p.communicate(
                    timeout=self.args.seconds + self.args.omit + 12
                )
                parsed = json.loads(out)
                (self.root / f"{mode}-{rate}-{preferred}-{c}.json").write_text(out)
                if p.returncode or "error" in parsed:
                    raise RuntimeError(f"iperf client {c}: {err} {parsed.get('error')}")
                flows[c] = parsed["end"]["sum_received"]["bits_per_second"] / 1e6
        finally:
            self.stop_sample.set()
            stop_changes.set()
            thread.join(timeout=5)
            changer.join(timeout=10)
        if change_errors or len(transitions) != len(timeline or []) + 1:
            raise RuntimeError("capacity transition failed: " + str(change_errors))
        if mode == "adaptive":
            health = (
                pathlib.Path("/var/run/cake-autorate")
                / self.token
                / "nethera.last-response"
            )
            fields = health.read_text().split()
            if (
                self.controller.poll() is not None
                or len(fields) != 2
                or int(fields[1]) != self.controller.pid
                or not 0 <= time.time() - int(fields[0]) <= 10
            ):
                raise RuntimeError("adaptive controller health failed during load")
        ping_output, _ = ping.communicate(timeout=3)
        rtts = [float(x) for x in re.findall(r"time=([0-9.]+) ms", ping_output)]
        elapsed = time.monotonic() - started
        if abs((time.time() - wall_started) - elapsed) > 0.5 or any(
            rtt > elapsed * 1000 for rtt in rtts
        ):
            raise RuntimeError("clock-adjustment-invalid load run")
        if elapsed > self.args.seconds + self.args.omit + 8:
            raise RuntimeError("timing-invalid load run")
        samples = []
        for s in self.samples:
            for q in s["queues"]:
                if q.get("kind") == "cake":
                    samples.append(
                        {
                            "seconds": s["seconds"] - started,
                            "rateMbps": q["options"]["bandwidth"] * 8 / 1e6,
                            "backlog": q["backlog"],
                            "tins": q.get("tins", []),
                        }
                    )
        if mode != "normal" and len(samples) < 5:
            raise RuntimeError("missing queue samples")
        row = {
            "kernel": os.uname().release,
            "streamsPerClient": self.args.streams,
            "measuredSeconds": self.args.seconds,
            "warmupSeconds": self.args.omit,
            "productionFixtureSha256": hashlib.sha256(
                pathlib.Path(self.args.fixtures).read_bytes()
            ).hexdigest(),
            "vendorScriptSha256": hashlib.sha256(
                (pathlib.Path(self.args.vendor) / "cake-autorate.sh").read_bytes()
            ).hexdigest(),
            "mode": mode,
            "probeBypass": self.args.probe_bypass,
            "probeTransport": self.args.probe_transport,
            "probeBinarySha256": hashlib.sha256(
                pathlib.Path("/usr/bin/nethera-priority").read_bytes()
            ).hexdigest()
            if self.args.probe_transport == "tcp"
            else None,
            "capacityMbps": rate,
            "preferred": preferred,
            "clients": list(clients),
            "receivedMbps": flows,
            "aggregateMbps": sum(flows.values()),
            "seconds": elapsed,
            "queueSamples": samples,
            "pingMeanMs": sum(rtts) / len(rtts) if rtts else None,
            "pingMaxMs": max(rtts) if rtts else None,
        }
        row["clientSamples"] = [
            {"seconds": s["seconds"] - started, "rxBytes": s["clientRxBytes"]}
            for s in self.samples
        ]
        if len(flows) == 2:
            windows = []
            for i, first in enumerate(row["clientSamples"]):
                if first["seconds"] < self.args.omit:
                    continue
                last = next(
                    (
                        s
                        for s in row["clientSamples"][i + 1 :]
                        if s["seconds"] - first["seconds"] >= 5
                    ),
                    None,
                )
                if last is None:
                    break
                duration = last["seconds"] - first["seconds"]
                rates = {
                    c: (last["rxBytes"][c] - first["rxBytes"][c]) * 8 / duration / 1e6
                    for c in clients
                }
                other = "b" if preferred == "a" else "a"
                if rates[other] > 0:
                    windows.append(
                        (
                            rates[preferred] / rates[other],
                            rates[other] / sum(rates.values()),
                        )
                    )
            if windows:
                row["preferred5sMinRatio"] = min(x[0] for x in windows)
                row["normal5sMinShare"] = min(x[1] for x in windows)
        if len(flows) == 2:
            other = "b" if preferred == "a" else "a"
            row["preferredRatio"] = flows[preferred] / flows[other]
            row["normalShare"] = flows[other] / sum(flows.values())
        if timeline:
            phases = []
            for i, transition in enumerate(transitions):
                end = (
                    transitions[i + 1]["seconds"]
                    if i + 1 < len(transitions)
                    else elapsed
                )
                # Allow 3s after a link change; first phase also excludes warm-up.
                begin = transition["seconds"] + max(3, self.args.omit if i == 0 else 3)
                points = [
                    s for s in self.samples if begin <= s["seconds"] - started <= end
                ]
                if len(points) < 2:
                    raise RuntimeError("missing dynamic phase samples")
                duration = points[-1]["seconds"] - points[0]["seconds"]
                rates = {
                    c: (points[-1]["clientRxBytes"][c] - points[0]["clientRxBytes"][c])
                    * 8
                    / duration
                    / 1e6
                    for c in clients
                }
                phases.append(
                    {
                        "capacityMbps": transition["capacityMbps"],
                        "start": begin,
                        "end": end,
                        "wireReceivedMbps": rates,
                        "aggregateWireMbps": sum(rates.values()),
                        "preferredRatio": rates[preferred]
                        / rates["b" if preferred == "a" else "a"],
                    }
                )
            row["capacityTimeline"] = transitions
            row["phases"] = phases
        return row

    def close(self):
        self.stop_controller()
        for p in self.children:
            if p.poll() is None:
                p.terminate()
                try:
                    p.wait(timeout=3)
                except subprocess.TimeoutExpired:
                    p.kill()
                    p.wait()
        for ns in reversed(self.created):
            cmd("ip", "netns", "del", ns, check=False)


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--allow-isolated-host", action="store_true", required=True)
    p.add_argument("--fixtures", required=True)
    p.add_argument("--vendor", required=True)
    p.add_argument(
        "--rates", nargs="+", type=int, default=[10, 60, 300], choices=[10, 60, 300]
    )
    p.add_argument(
        "--modes",
        nargs="+",
        default=["normal", "manual", "adaptive"],
        choices=["normal", "manual", "adaptive", "native"],
    )
    p.add_argument(
        "--dynamic",
        action="store_true",
        help="run 60→10→300→60 Mbit/s changes with one controller process",
    )
    p.add_argument(
        "--spare",
        action="store_true",
        help="also measure one normal and one preferred client alone",
    )
    p.add_argument("--probe-bypass", action="store_true")
    p.add_argument("--seconds", type=int, default=20)
    p.add_argument("--omit", type=int, default=5)
    p.add_argument("--streams", type=int, default=4)
    p.add_argument("--output", required=True)
    p.add_argument("--probe-transport", choices=["icmp", "tcp"], default="icmp")
    args = p.parse_args()
    lab = Lab(args)
    results = []
    try:
        lab.setup()
        print(
            json.dumps(
                {"event": "setup", "namespaces": lab.names, "workdir": str(lab.root)}
            ),
            flush=True,
        )
        if args.dynamic:
            args.seconds = 60
            row = lab.measure(
                "adaptive",
                60,
                "a",
                timeline=[
                    (args.omit + 15, 10),
                    (args.omit + 30, 300),
                    (args.omit + 45, 60),
                ],
            )
            results.append(row)
            pathlib.Path(args.output).write_text(json.dumps(results, indent=2))
            print(
                json.dumps(
                    {
                        k: v
                        for k, v in row.items()
                        if k not in ("queueSamples", "clientSamples")
                    }
                ),
                flush=True,
            )
            return
        for rate in args.rates:
            for mode in args.modes:
                for preferred in ("a", "b") if mode != "normal" else ("a",):
                    row = lab.measure(mode, rate, preferred)
                    results.append(row)
                    pathlib.Path(args.output).write_text(json.dumps(results, indent=2))
                    print(
                        json.dumps(
                            {
                                k: v
                                for k, v in row.items()
                                if k not in ("queueSamples", "clientSamples")
                            }
                        ),
                        flush=True,
                    )
            if args.spare and "adaptive" in args.modes:
                for client in ("a", "b"):
                    row = lab.measure("adaptive", rate, "a", (client,))
                    results.append(row)
                    pathlib.Path(args.output).write_text(json.dumps(results, indent=2))
                    print(
                        json.dumps(
                            {
                                k: v
                                for k, v in row.items()
                                if k not in ("queueSamples", "clientSamples")
                            }
                        ),
                        flush=True,
                    )
    finally:
        lab.close()


if __name__ == "__main__":
    main()
