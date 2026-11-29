package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type settingsFakeRPC struct {
	wireless       map[string]any
	clients        map[string]any
	failDisconnect bool
	packages       map[string]map[string]any
	files          map[string][]byte
	calls          []string
	staged         string
	failApply      bool
}

func (f *settingsFakeRPC) Call(object, method string, payload map[string]any) (map[string]any, error) {
	f.calls = append(f.calls, object+"/"+method)
	if object == "network.wireless" && method == "status" {
		return f.wireless, nil
	}
	if strings.HasPrefix(object, "hostapd.") {
		if method == "get_clients" {
			return map[string]any{"clients": f.clients}, nil
		}
		if method == "del_client" {
			if !f.failDisconnect {
				delete(f.clients, settingsText(payload["addr"]))
			}
			return map[string]any{}, nil
		}
	}

	switch object + "/" + method {
	case "uci/get":
		return map[string]any{"values": f.packages[settingsText(payload["config"])]}, nil
	case "session/create":
		return map[string]any{"ubus_rpc_session": strings.Repeat("a", 32)}, nil
	case "system/board":
		return map[string]any{"release": map[string]any{"version": "25.12.5"}}, nil
	}
	return map[string]any{}, nil
}
func (f *settingsFakeRPC) Stage(s, b string) error           { f.staged = b; return nil }
func (f *settingsFakeRPC) ReadFile(p string) ([]byte, error) { return f.files[p], nil }
func (f *settingsFakeRPC) WriteRuntime(p, v string) error    { f.files[p] = []byte(v); return nil }
func (f *settingsFakeRPC) Exists(p string) bool              { _, ok := f.files[p]; return ok }
func settingsFixture() *settingsFakeRPC {
	return &settingsFakeRPC{files: map[string][]byte{"/proc/sys/net/bridge/bridge-nf-call-iptables": []byte("0"), "/proc/sys/net/bridge/bridge-nf-call-ip6tables": []byte("0"), priorityBridgeMarker: {}, "/usr/libexec/ip-full": {}, "/sys/module/veth": {}, "/usr/bin/owut": {}, "/sbin/sysupgrade": {}, "/sys/module/br_netfilter": {}, "/var/state/nethera-time-valid": {}}, packages: map[string]map[string]any{
		"system":   {"sys": map[string]any{".type": "system", "hostname": "OpenWrt", "zonename": "Europe/Vienna"}},
		"network":  {"lan": map[string]any{".type": "interface", "proto": "static", "device": "br-lan", "ipaddr": "192.168.1.1", "netmask": "255.255.255.0"}, "wan": map[string]any{".type": "interface", "device": "wan", "proto": "dhcp"}, "bridge": map[string]any{".type": "device", "type": "bridge", "name": "br-lan", "ports": []any{"lan1", "lan2"}}},
		"wireless": {"radio0": map[string]any{".type": "wifi-device"}, "main": map[string]any{".type": "wifi-iface", "mode": "ap", "device": "radio0", "network": "lan", "ssid": "Home", "encryption": "psk2", "key": "original-test-password"}},
		"dhcp":     {"lan": map[string]any{".type": "dhcp", "interface": "lan"}}, "firewall": {}, "nethera_settings": {}}}
}
func sptr(v string) *string { return &v }
func bptr(v bool) *bool     { return &v }
func TestSettingsCommandValidation(t *testing.T) {
	now := time.Unix(1806500000, 0)
	base := settingsCommand{V: 1, Version: 1, RequestID: "test-request-123", BaseRevision: strings.Repeat("a", 64), IssuedAt: now.Unix(), ExpiresAt: now.Unix() + 120, Action: "apply", Changes: settingsChanges{RouterName: sptr("Nethera")}}
	data, _ := json.Marshal(base)
	if _, err := parseSettings(data, now); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*settingsCommand){"expired": func(c *settingsCommand) { c.ExpiresAt = now.Unix() }, "future": func(c *settingsCommand) { c.IssuedAt += 60 }, "weak-password": func(c *settingsCommand) { c.Changes.GuestPassword = sptr("short") }, "injection": func(c *settingsCommand) { c.Changes.RouterName = sptr("router;reboot") }, "empty": func(c *settingsCommand) { c.Changes = settingsChanges{} }, "confirm-changes": func(c *settingsCommand) { c.Action = "confirm" }} {
		t.Run(name, func(t *testing.T) {
			c := base
			change(&c)
			raw, _ := json.Marshal(c)
			if _, err := parseSettings(raw, now); err == nil {
				t.Fatal("accepted invalid command")
			}
		})
	}
	data = append(data[:len(data)-1], []byte(`,"unknown":true}`)...)
	if _, err := parseSettings(data, now); err == nil {
		t.Fatal("accepted unknown field")
	}
}
func TestSettingsSnapshotNeverReportsKeys(t *testing.T) {
	f := settingsFixture()
	s, err := discoverSettings(f)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(settingsReport{Values: s.Values, Capabilities: s.Caps})
	if strings.Contains(string(raw), "original-test-password") {
		t.Fatal("password leaked")
	}
	f.packages["wireless"]["main"].(map[string]any)["key"] = "new-secret"
	s2, _ := discoverSettings(f)
	if s.Revision == s2.Revision {
		t.Fatal("password change did not invalidate revision")
	}
}
func TestSettingsPlanScopesAndGuestIsolation(t *testing.T) {
	f := settingsFixture()
	s, _ := discoverSettings(f)
	p, err := buildSettingsPlan(s, settingsChanges{RouterName: sptr("Nethera"), GuestNetwork: bptr(true), GuestSSID: sptr("Guests"), GuestPassword: sptr("testing-only-123")})
	if err != nil {
		t.Fatal(err)
	}
	batch := p.batch(false)
	for _, expected := range []string{"system.sys.hostname='Nethera'", "firewall.nethera_guest.input='REJECT'", "firewall.nethera_guest.forward='REJECT'", "wireless.nethera_guest.isolate='1'", "firewall.nethera_guest_wan.dest='wan'"} {
		if !strings.Contains(batch, expected) {
			t.Fatal(expected)
		}
	}
	for _, forbidden := range []string{"commit", "system.sys.timezone", "wireless.main.key", "flush", "delete firewall\n"} {
		if strings.Contains(batch, forbidden) {
			t.Fatal("unrelated change", forbidden)
		}
	}
	f.packages["network"]["nethera_guest"] = map[string]any{".type": "interface"}
	s, _ = discoverSettings(f)
	if _, err = buildSettingsPlan(s, settingsChanges{GuestNetwork: bptr(true), GuestSSID: sptr("Guests"), GuestPassword: sptr("testing-only-123")}); err == nil {
		t.Fatal("adopted foreign section")
	}
}
func TestSettingsModePlans(t *testing.T) {
	s, _ := discoverSettings(settingsFixture())
	for _, mode := range []string{"GATEWAY", "REPEATER", "BRIDGE"} {
		t.Run(mode, func(t *testing.T) {
			c := settingsChanges{Mode: &mode}
			if mode == "REPEATER" {
				c.UplinkSSID = sptr("Upstream")
				c.UplinkPassword = sptr("testing-only-123")
				c.UplinkRadio = sptr("radio0")
			}
			p, err := buildSettingsPlan(s, c)
			if err != nil {
				t.Fatal(err)
			}
			batch := p.batch(false)
			if mode == "BRIDGE" && !strings.Contains(batch, "network.lan.proto='dhcp'") {
				t.Fatal(batch)
			}
			if mode == "REPEATER" && !strings.Contains(batch, "wireless.nethera_uplink.mode='sta'") {
				t.Fatal(batch)
			}
		})
	}
}
func TestSettingsReplayAndTimeout(t *testing.T) {
	f := settingsFixture()
	w := newSettingsWorker(f, filepath.Join(t.TempDir(), "state.json"))
	now := time.Unix(1806500000, 0)
	w.now = func() time.Time { return now }
	s, _ := discoverSettings(f)
	c := settingsCommand{V: 1, Version: 1, RequestID: "test-request-123", BaseRevision: s.Revision, IssuedAt: now.Unix(), ExpiresAt: now.Unix() + 120, Action: "apply", Changes: settingsChanges{RouterName: sptr("Nethera")}}
	raw, _ := json.Marshal(c)
	if w.handle(raw, true) == nil {
		t.Fatal("retained command accepted")
	}
	if err := w.handle(raw, false); err != nil {
		t.Fatal(err)
	}
	calls := len(f.calls)
	if err := w.handle(raw, false); err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != calls {
		t.Fatal("duplicate performed side effects")
	}
	now = now.Add(121 * time.Second)
	w.expire()
	if w.saved.Plan != nil || w.saved.State != "rolledBack" {
		t.Fatal("did not roll back")
	}
	data, _ := os.ReadFile(w.path)
	if strings.Contains(string(data), "password") {
		t.Fatal("retained secrets after rollback")
	}
}

// Opt-in integration uses a disposable OpenWrt container, never the home router.
type settingsDockerRPC struct{ container string }

func (d settingsDockerRPC) Call(o, m string, p map[string]any) (map[string]any, error) {
	data, _ := json.Marshal(p)
	raw, err := exec.Command("docker", "exec", d.container, "ubus", "call", o, m, string(data)).Output()
	if err != nil {
		return nil, err
	}
	v := map[string]any{}
	if len(strings.TrimSpace(string(raw))) > 0 {
		err = json.Unmarshal(raw, &v)
	}
	return v, err
}
func (d settingsDockerRPC) Stage(session, operations string) error {
	var edits any
	json.Unmarshal([]byte(operations), &edits)
	data, _ := json.Marshal(map[string]any{"session": session, "edits": edits})
	cmd := exec.Command("docker", "exec", "-i", d.container, "ucode", "-e", settingsStageScript)
	cmd.Stdin = strings.NewReader(string(data))
	return cmd.Run()
}
func (d settingsDockerRPC) ReadFile(p string) ([]byte, error) {
	return exec.Command("docker", "exec", d.container, "cat", p).Output()
}
func (d settingsDockerRPC) WriteRuntime(p, v string) error { return nil } // tests never change host kernel settings
func (d settingsDockerRPC) Exists(p string) bool {
	return exec.Command("docker", "exec", d.container, "test", "-e", p).Run() == nil
}
func TestSettingsRealOpenWrtIsolation(t *testing.T) {
	name := os.Getenv("NETHERA_SETTINGS_TEST_CONTAINER")
	if name == "" {
		t.Skip("set a disposable OpenWrt container name")
	}
	rpc := settingsDockerRPC{name}
	original, err := settingsConfig(rpc, "system")
	if err != nil {
		t.Fatal(err)
	}
	section := ""
	hostname := ""
	for k, v := range original {
		sec, _ := v.(map[string]any)
		if settingsText(sec[".type"]) == "system" {
			section = k
			hostname = settingsText(sec["hostname"])
			break
		}
	}
	sid, err := settingsSession(rpc)
	if err != nil {
		t.Fatal(err)
	}
	defer rpc.Call("session", "destroy", map[string]any{"ubus_rpc_session": sid})
	defer rpc.Call("uci", "rollback", map[string]any{"ubus_rpc_session": sid})
	// An unrelated LuCI session must remain staged and uncommitted.
	other, err := settingsSession(rpc)
	if err != nil {
		t.Fatal(err)
	}
	defer rpc.Call("session", "destroy", map[string]any{"ubus_rpc_session": other})
	if err = rpc.Stage(other, (settingsPlan{Edits: []settingsEdit{{Package: "system", Section: section, Option: "description", After: "Unrelated pending change"}}}).operations(false)); err != nil {
		t.Fatal(err)
	}
	synthetic := "Nethera's synthetic WLAN \\ $() `test`"
	batch := (settingsPlan{Edits: []settingsEdit{{Package: "system", Section: section, Option: "hostname", After: "Nethera-Lab"}, {Package: "system", Section: section, Option: "description", After: synthetic}}}).operations(false)
	if err = rpc.Stage(sid, batch); err != nil {
		t.Fatal(err)
	}
	staged, err := rpc.Call("uci", "get", map[string]any{"config": "system", "section": section, "ubus_rpc_session": sid})
	if err != nil {
		t.Fatal(err)
	}
	values, _ := staged["values"].(map[string]any)
	if settingsText(values["description"]) != synthetic {
		t.Fatalf("quote roundtrip failed: %q", settingsText(values["description"]))
	}
	if _, err = rpc.Call("uci", "apply", map[string]any{"ubus_rpc_session": sid, "rollback": true, "timeout": 5}); err != nil {
		t.Fatal(err)
	}
	current, _ := settingsConfig(rpc, "system")
	if settingsText(settingsSection(current, section)["hostname"]) != "Nethera-Lab" {
		t.Fatal("did not apply")
	}
	if _, err = rpc.Call("uci", "rollback", map[string]any{"ubus_rpc_session": sid}); err != nil {
		t.Fatal(err)
	}
	current, _ = settingsConfig(rpc, "system")
	if settingsText(settingsSection(current, section)["hostname"]) != hostname {
		t.Fatal("did not restore")
	}
	pending, err := rpc.Call("uci", "get", map[string]any{"config": "system", "section": section, "ubus_rpc_session": other})
	if err != nil {
		t.Fatal(err)
	}
	v, _ := pending["values"].(map[string]any)
	if settingsText(v["description"]) != "Unrelated pending change" {
		t.Fatal("other session was modified")
	}
}

func TestSettingsFirmwareSchedulingUsesOptInClockAndOneAttemptPerDay(t *testing.T) {
	f := settingsFixture()
	f.packages["nethera_settings"]["policy"] = map[string]any{".type": "policy", "nethera_owner": settingsOwner, "updates": "1"}
	f.files["/var/run/nethera-ntp-synced"] = []byte("1")
	w := newSettingsWorker(f, filepath.Join(t.TempDir(), "state.json"))
	now := time.Date(2026, 11, 29, 3, 15, 0, 0, time.UTC)
	w.now = func() time.Time { return now }
	calls := 0
	run := func() error { calls++; return nil }
	w.maintenance(run)
	w.maintenance(run)
	if calls != 1 {
		t.Fatalf("expected one daily upgrade invocation, got %d", calls)
	}
	now = now.Add(24 * time.Hour)
	delete(f.files, "/var/run/nethera-ntp-synced")
	w.maintenance(run)
	if calls != 1 {
		t.Fatal("upgraded without synchronized clock")
	}
	f.files["/var/run/nethera-ntp-synced"] = []byte("1")
	w.saved.Plan = &settingsPlan{}
	w.maintenance(run)
	if calls != 1 {
		t.Fatal("upgraded during pending network changes")
	}
	w.saved.Plan = nil
	f.packages["nethera_settings"]["policy"].(map[string]any)["updates"] = "0"
	w.maintenance(run)
	if calls != 1 {
		t.Fatal("upgraded without opt-in")
	}
}
func TestSettingsLANAndGatewayValidation(t *testing.T) {
	s, _ := discoverSettings(settingsFixture())
	s.WANAddress = "10.0.0.2"
	s.WANMask = "255.255.255.0"
	for _, ip := range []string{"10.0.0.2", "10.1.0.1", "10.0.0.255"} {
		if _, err := buildSettingsPlan(s, settingsChanges{GatewayIP: &ip}); err == nil {
			t.Fatal("invalid gateway accepted", ip)
		}
	}
	if _, err := buildSettingsPlan(s, settingsChanges{GatewayIP: sptr("10.0.0.1")}); err != nil {
		t.Fatal(err)
	}
	for _, ip := range []string{"192.168.1.0", "192.168.1.255"} {
		if _, err := buildSettingsPlan(s, settingsChanges{LanIP: &ip}); err == nil {
			t.Fatal("invalid LAN accepted", ip)
		}
	}
}

func TestSettingsRealOpenWrtWorkerRecovery(t *testing.T) {
	name := os.Getenv("NETHERA_SETTINGS_TEST_CONTAINER")
	if name == "" {
		t.Skip("set disposable OpenWrt container name")
	}
	rpc := settingsDockerRPC{name}
	if err := exec.Command("docker", "exec", name, "touch", "/etc/config/nethera_settings").Run(); err != nil {
		t.Fatal(err)
	}
	s, err := discoverSettings(rpc)
	if err != nil {
		t.Fatal(err)
	}
	original := s.Values.RouterName
	w := newSettingsWorker(rpc, filepath.Join(t.TempDir(), "state.json"))
	now := time.Now()
	c := settingsCommand{V: 1, Version: now.UnixMilli(), RequestID: "settings-recovery-test", BaseRevision: s.Revision, IssuedAt: now.Unix(), ExpiresAt: now.Unix() + 120, Action: "apply", Changes: settingsChanges{RouterName: sptr("Nethera-Recovery")}}
	raw, _ := json.Marshal(c)
	if err = w.handle(raw, false); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = w.rollback() }()
	current, err := discoverSettings(rpc)
	if err != nil || current.Values.RouterName != "Nethera-Recovery" {
		t.Fatal("candidate not committed", err)
	}
	// Simulate loss of rpcd's volatile rollback state while the durable settings
	// journal still contains an unconfirmed transaction (as after a reboot).
	if _, err = rpc.Call("uci", "confirm", map[string]any{"ubus_rpc_session": w.saved.Session}); err != nil {
		t.Fatal(err)
	}
	recovered := newSettingsWorker(rpc, w.path)
	if err = recovered.rollback(); err != nil {
		t.Fatal(err)
	}
	restored, err := discoverSettings(rpc)
	if err != nil || restored.Values.RouterName != original {
		t.Fatal("persistent scoped recovery failed", err)
	}
}

func TestSettingsDeviceRemovalAndGenuineReconnection(t *testing.T) {
	f := settingsFixture()
	mac := "02:00:00:00:00:01"
	f.clients = map[string]any{mac: map[string]any{"assoc": true}}
	f.wireless = map[string]any{"radio0": map[string]any{"up": true, "interfaces": []any{map[string]any{"section": "main", "ifname": "phy0-ap0"}, map[string]any{"section": "foreign", "ifname": "foreign-ap"}}}}
	w := newSettingsWorker(f, filepath.Join(t.TempDir(), "state.json"))
	if err := w.forgetDevice(mac); err != nil {
		t.Fatal(err)
	}
	if w.saved.State != "deviceForgotten" || len(w.saved.Forgotten) != 1 {
		t.Fatal("missing acknowledgement")
	}
	w.checkReconnections()
	if len(w.saved.Reconnected) != 0 {
		t.Fatal("old record reappeared without association")
	}
	f.clients[mac] = map[string]any{"assoc": true}
	w.checkReconnections()
	if len(w.saved.Reconnected) != 1 || len(w.saved.Forgotten) != 0 {
		t.Fatal("new association did not restore device")
	}
	for _, call := range f.calls {
		if strings.Contains(call, "foreign-ap") {
			t.Fatal("touched another WLAN")
		}
	}
	f.failDisconnect = true
	if err := w.forgetDevice(mac); err == nil {
		t.Fatal("claimed removal while still connected")
	}
}

func TestSettingsRealOpenWrtGuestFirewall(t *testing.T) {
	name := os.Getenv("NETHERA_SETTINGS_TEST_CONTAINER")
	if name == "" {
		t.Skip("set disposable OpenWrt container name")
	}
	rpc := settingsDockerRPC{name}
	_ = exec.Command("docker", "exec", name, "touch", "/etc/config/wireless", "/etc/config/nethera_settings").Run()
	fixture := settingsPlan{Edits: []settingsEdit{
		{Package: "network", Section: "wan", After: "interface"}, {Package: "network", Section: "wan", Option: "device", After: "lab-wan"}, {Package: "network", Section: "wan", Option: "proto", After: "dhcp"},
		{Package: "wireless", Section: "lab_radio", After: "wifi-device"}, {Package: "wireless", Section: "lab_radio", Option: "type", After: "mac80211"},
	}}
	stage := func(p settingsPlan, reverse bool) {
		t.Helper()
		sid, err := settingsSession(rpc)
		if err != nil {
			t.Fatal(err)
		}
		defer rpc.Call("session", "destroy", map[string]any{"ubus_rpc_session": sid})
		if err = rpc.Stage(sid, p.operations(reverse)); err != nil {
			t.Fatal(err)
		}
		if _, err = rpc.Call("uci", "apply", map[string]any{"ubus_rpc_session": sid, "rollback": true, "timeout": 30}); err != nil {
			t.Fatal(err)
		}
		if _, err = rpc.Call("uci", "confirm", map[string]any{"ubus_rpc_session": sid}); err != nil {
			t.Fatal(err)
		}
	}
	stage(fixture, false)
	defer stage(fixture, true)
	snapshot, err := discoverSettings(rpc)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := buildSettingsPlan(snapshot, settingsChanges{GuestNetwork: bptr(true), GuestSSID: sptr("Nethera-Lab-Guests"), GuestPassword: sptr("synthetic-lab-password")})
	if err != nil {
		t.Fatal(err)
	}
	stage(plan, false)
	defer stage(plan, true)
	output, err := exec.Command("docker", "exec", name, "fw4", "check").CombinedOutput()
	if err != nil {
		t.Fatalf("guest firewall invalid: %s", output)
	}
	rules, err := exec.Command("docker", "exec", name, "fw4", "print").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"br-nethera-g", "forward_nethera_guest", "192.168.0.0/16", "reject_from_nethera_guest"} {
		if !strings.Contains(string(rules), want) {
			t.Fatal("missing guest isolation", want)
		}
	}
}

func TestSettingsReenablingGatewayOverrideClearsDisabledFlag(t *testing.T) {
	f := settingsFixture()
	f.packages["network"]["nethera_default"] = map[string]any{".type": "route", "nethera_owner": settingsOwner, "disabled": "1", "gateway": "10.0.0.1"}
	s, _ := discoverSettings(f)
	s.WANAddress = "10.0.0.2"
	s.WANMask = "255.255.255.0"
	plan, err := buildSettingsPlan(s, settingsChanges{GatewayIP: sptr("10.0.0.1")})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(plan.batch(false), "network.nethera_default.disabled='0'") {
		t.Fatal("override remains disabled")
	}
}
func TestSettingsRealOpenWrtWatchdog(t *testing.T) {
	name := os.Getenv("NETHERA_SETTINGS_TEST_CONTAINER")
	if name == "" {
		t.Skip("set disposable OpenWrt container name")
	}
	rpc := settingsDockerRPC{name}
	s, err := discoverSettings(rpc)
	if err != nil {
		t.Fatal(err)
	}
	plan := settingsPlan{Edits: []settingsEdit{{Package: "system", Section: s.System, Option: "hostname", Before: s.Values.RouterName, After: "Nethera-Watchdog"}}}
	sid, err := settingsSession(rpc)
	if err != nil {
		t.Fatal(err)
	}
	defer rpc.Call("session", "destroy", map[string]any{"ubus_rpc_session": sid})
	defer rpc.Call("uci", "rollback", map[string]any{"ubus_rpc_session": sid})
	if err = rpc.Stage(sid, plan.operations(false)); err != nil {
		t.Fatal(err)
	}
	if _, err = rpc.Call("uci", "apply", map[string]any{"ubus_rpc_session": sid, "rollback": true, "timeout": 2}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		current, err := discoverSettings(rpc)
		if err == nil && current.Values.RouterName == s.Values.RouterName {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatal("rpcd did not independently restore the hostname")
}

func TestSettingsVisibilityScopedAndReversible(t *testing.T) {
	rpc := settingsFixture()
	rpc.packages["wireless"]["other"] = map[string]any{".type": "wifi-iface", "mode": "ap", "network": "other", "ssid": "Other"}
	s, err := discoverSettings(rpc)
	if err != nil {
		t.Fatal(err)
	}
	p, err := buildSettingsPlan(s, settingsChanges{WiFi: []settingsWiFiChange{{Section: "main", Hidden: bptr(true)}}})
	if err != nil {
		t.Fatal(err)
	}
	if !p.Reconnect || !strings.Contains(p.batch(false), "wireless.main.hidden='1'") {
		t.Fatalf("visibility must require confirmation: %+v", p)
	}
	if strings.Contains(p.batch(false), "wireless.other") || strings.Contains(p.batch(false), "wireless.main.key") {
		t.Fatal("visibility changed unrelated configuration")
	}
	if !strings.Contains(p.batch(true), "delete wireless.main.hidden") {
		t.Fatal("rollback must restore absent visibility option")
	}
	if _, err := buildSettingsPlan(s, settingsChanges{WiFi: []settingsWiFiChange{{Section: "other", Hidden: bptr(true)}}}); err == nil {
		t.Fatal("foreign AP accepted")
	}
	rpc.packages["wireless"]["main"].(map[string]any)["hidden"] = "1"
	s, err = discoverSettings(rpc)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Values.WiFi) != 1 || !s.Values.WiFi[0].Hidden || s.Values.RouterName != "OpenWrt" {
		t.Fatal("readback fabricated hostname or omitted hidden state")
	}
}
