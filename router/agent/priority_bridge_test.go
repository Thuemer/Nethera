package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBridgeClassificationUsesDestinationMACBeforeIFB(t *testing.T) {
	c := priorityControl{Devices: map[string]string{"02:00:00:00:00:01": "high", "02:00:00:00:00:02": "normal"}}
	commands := bridgePriorityFilters(c, "wan")
	if len(commands) != 2 {
		t.Fatal(commands)
	}
	high := strings.Join(commands[0], " ")
	normal := strings.Join(commands[1], " ")
	for _, want := range []string{"dst_mac 02:00:00:00:00:01", "skbedit priority 0x7d000002", "redirect dev nth-down"} {
		if !strings.Contains(high, want) {
			t.Fatal(high)
		}
	}
	if !strings.Contains(normal, "matchall") || !strings.Contains(normal, "priority 0x7d000001") {
		t.Fatal(normal)
	}
	if defaultBridgeQueue("qdisc htb 1234: root") {
		t.Fatal("adopted a foreign queue")
	}
	if !defaultBridgeQueue("qdisc pfifo_fast 0: root") {
		t.Fatal("rejected initial kernel IFB default")
	}
}
func TestBridgePreflightNeverChangesForeignIngress(t *testing.T) {
	calls := []string{}
	w := newPriorityWorker()
	w.bridgePath = filepath.Join(t.TempDir(), "bridge.json")
	w.run = func(name string, args ...string) ([]byte, error) {
		call := name + " " + strings.Join(args, " ")
		calls = append(calls, call)
		if strings.Contains(call, "qdisc show") {
			return []byte("qdisc noqueue 0: root\nqdisc ingress ffff: parent ffff:fff1\n"), nil
		}
		return nil, errors.New("unexpected mutation")
	}
	if err := w.prepareBridgePriority(priorityControl{Devices: map[string]string{}}, "wan", "br-lan", 10000); err == nil {
		t.Fatal("adopted foreign ingress")
	}
	if len(calls) != 1 {
		t.Fatal(calls)
	}
	if _, err := os.Stat(w.bridgePath); !os.IsNotExist(err) {
		t.Fatal("persisted an ownership claim for a foreign qdisc")
	}
}
func TestBridgeAdaptiveProbesUseManagementBridge(t *testing.T) {
	p := adaptiveFixture()
	p.ProbeInterface = "br-lan"
	config, err := renderAdaptive(p, priorityBandwidth{Enabled: true, DownloadKbit: 1000000, UploadKbit: 10000}, "wan", "nth-down")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(config), "dl_if='nth-down'") || !strings.Contains(string(config), "ping_extra_args='-I br-lan'") {
		t.Fatal(string(config))
	}
	p.ProbeInterface = "br-lan;reboot"
	if _, err = renderAdaptive(p, priorityBandwidth{Enabled: true, DownloadKbit: 1000000, UploadKbit: 10000}, "wan", "nth-down"); err == nil {
		t.Fatal("accepted shell injection")
	}
}
