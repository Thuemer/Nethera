package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Export production queue/rule/config generation for the isolated Linux netlab.
// Normal test runs do not write anything. The lab never supplies ISP capacity
// to the adaptive controller; known rates belong only to the emulated ISP.
func TestExportPriorityNetlabFixtures(t *testing.T) {
	dir := os.Getenv("NETHERA_NETLAB_EXPORT")
	if dir == "" {
		t.Skip("netlab export not requested")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	b := priorityBandwidth{Enabled: true, DownloadKbit: 1000000, UploadKbit: 10000}
	p := priorityAdaptiveConfig{Enabled: true, CapacityFirst: true, MinDownloadKbit: 1000, BaseDownloadKbit: 35000, Reflectors: []string{"1.1.1.1", "9.9.9.9", "8.8.8.8"}}
	config, err := renderAdaptive(p, b, "wan", "br-lan")
	if err != nil {
		t.Fatal(err)
	}
	p.ProbeTransport = "tcp"
	tcpConfig, err := renderAdaptive(p, b, "wan", "br-lan")
	if err != nil {
		t.Fatal(err)
	}
	rules := map[string]string{}
	for _, preferred := range []string{"a", "b"} {
		devices := map[string]string{"02:00:00:00:60:02": "normal", "02:00:00:00:60:03": "normal"}
		mac := "02:00:00:00:60:02"
		if preferred == "b" {
			mac = "02:00:00:00:60:03"
		}
		devices[mac] = "high"
		rules[preferred] = priorityRules(priorityControl{V: 1, Version: 1, Devices: devices}, map[string][]string{"02:00:00:00:60:02": {"192.168.60.2"}, "02:00:00:00:60:03": {"192.168.60.3"}})
	}
	manual := map[int][]string{}
	for _, rate := range []int{10, 60, 300} {
		manual[rate] = cakeQueueArgs("add", "br-lan", rate*950, true)
	}
	data, err := json.MarshalIndent(map[string]any{"uploadArgs": cakeQueueArgs("add", "wan", b.UploadKbit, false), "downloadArgs": cakeQueueArgs("add", "br-lan", b.DownloadKbit, true), "manualArgs": manual, "rules": rules, "config": string(config), "tcpConfig": string(tcpConfig)}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "production.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
}
