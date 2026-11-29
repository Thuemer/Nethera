package main

import (
	"errors"
	"net"
	"sort"
	"strconv"
	"strings"
	"time"
)

type settingsSnapshot struct {
	HasVeth      bool
	SysctlConfig string
	Sysctls      map[string]string
	Packages     map[string]map[string]any
	Values       settingsValues
	Caps         settingsCapabilities
	Revision     string
	System       string
	Bridge       string
	WANDevice    string
	WANAddress   string
	WANMask      string
}

func discoverSettings(rpc settingsRPC) (settingsSnapshot, error) {
	sid, err := settingsSession(rpc)
	if err != nil {
		return settingsSnapshot{}, err
	}
	defer rpc.Call("session", "destroy", map[string]any{"ubus_rpc_session": sid})
	rpc = settingsReadSession{settingsRPC: rpc, sid: sid}
	s := settingsSnapshot{Packages: map[string]map[string]any{}, Sysctls: map[string]string{}}
	for _, name := range []string{"bridge-nf-call-iptables", "bridge-nf-call-ip6tables"} {
		path := "/proc/sys/net/bridge/" + name
		if raw, err := rpc.ReadFile(path); err == nil {
			s.Sysctls[path] = strings.TrimSpace(string(raw))
		}
	}
	if raw, err := rpc.ReadFile(settingsBridgeSysctlFile); err == nil {
		s.SysctlConfig = string(raw)
	}
	for _, p := range []string{"system", "network", "wireless", "firewall", "dhcp", "nethera_settings"} {
		s.Packages[p] = settingsOptionalConfig(rpc, p)
	}
	sys, network, wireless := s.Packages["system"], s.Packages["network"], s.Packages["wireless"]
	for key, raw := range sys {
		sec, _ := raw.(map[string]any)
		if settingsText(sec[".type"]) == "system" {
			s.System = key
			s.Values.RouterName = settingsText(sec["hostname"])
			s.Values.Timezone = settingsText(sec["zonename"])
			if s.Values.Timezone == "" && settingsText(sec["timezone"]) == "GMT0" {
				s.Values.Timezone = "UTC"
			}
			break
		}
	}
	lan := settingsSection(network, "lan")
	if lan == nil || s.System == "" {
		return s, errors.New("system or LAN configuration unavailable")
	}
	if dhcp := settingsSection(s.Packages["dhcp"], "lan"); dhcp != nil {
		enabled := !settingsBool(dhcp["ignore"])
		s.Values.DHCPEnabled = &enabled
	}
	s.Values.DHCPLease = settingsText(settingsSection(s.Packages["dhcp"], "lan")["leasetime"])
	s.Values.LanIP = settingsText(lan["ipaddr"])
	if ip, sub, err := net.ParseCIDR(s.Values.LanIP); err == nil {
		s.Values.LanIP = ip.String()
		s.Values.Netmask = net.IP(sub.Mask).String()
	}
	if mask := settingsText(lan["netmask"]); mask != "" {
		s.Values.Netmask = mask
	}
	if s.Values.Netmask == "" {
		s.Values.Netmask = "255.255.255.0"
	}
	device := settingsText(lan["device"])
	for key, raw := range network {
		sec, _ := raw.(map[string]any)
		if settingsText(sec[".type"]) == "device" && settingsText(sec["type"]) == "bridge" && settingsText(sec["name"]) == device {
			s.Bridge = key
		}
	}
	wan := settingsSection(network, "wan")
	s.Values.WANProtocol = settingsText(wan["proto"])
	s.WANDevice = settingsText(wan["device"])
	if s.WANDevice == "" {
		s.WANDevice = settingsText(settingsSection(s.Packages["nethera_settings"], "policy")["original_wan_device"])
	}
	policy := settingsSection(s.Packages["nethera_settings"], "policy")
	s.Values.Mode = settingsText(policy["mode"])
	if s.Values.Mode == "" {
		s.Values.Mode = "GATEWAY"
	}
	s.Values.Updates = settingsBool(policy["updates"])
	s.Values.Profiling = settingsBool(policy["profiling"])
	s.Values.GatewayOverride = settingsText(policy["gateway"])
	s.Values.GuestSSID = settingsText(settingsSection(wireless, "nethera_guest")["ssid"])
	s.Values.GuestNetwork = s.Values.GuestSSID != "" && !settingsBool(settingsSection(wireless, "nethera_guest")["disabled"])
	s.Values.GuestIP = settingsText(settingsSection(network, "nethera_guest")["ipaddr"])
	uplink := settingsSection(wireless, "nethera_uplink")
	s.Values.UplinkSSID = settingsText(uplink["ssid"])
	s.Values.UplinkRadio = settingsText(uplink["device"])
	s.Values.WiFi = []settingsWiFi{}
	s.Caps.Radios = []string{}
	keys := []string{}
	for key := range wireless {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		sec := settingsSection(wireless, key)
		if settingsText(sec[".type"]) == "wifi-device" && !settingsBool(sec["disabled"]) {
			s.Caps.Radios = append(s.Caps.Radios, key)
		}
		if settingsText(sec[".type"]) == "wifi-iface" && settingsText(sec["mode"]) == "ap" && settingsHas(settingsList(sec["network"]), "lan") {
			s.Values.WiFi = append(s.Values.WiFi, settingsWiFi{Section: key, SSID: settingsText(sec["ssid"]), Radio: settingsText(sec["device"]), Encryption: settingsText(sec["encryption"]), Active: !settingsBool(sec["disabled"]), Hidden: settingsBool(sec["hidden"])})
		}
	}
	if state, err := rpc.Call("network.interface.lan", "status", map[string]any{}); err == nil {
		if entries, ok := state["ipv4-address"].([]any); ok && len(entries) > 0 {
			addr, _ := entries[0].(map[string]any)
			if ip := settingsText(addr["address"]); ip != "" {
				s.Values.LanIP = ip
			}
		}
	}
	if state, err := rpc.Call("network.interface.wan", "status", map[string]any{}); err == nil {
		if up, ok := state["up"].(bool); ok {
			s.Values.WANUp = &up
		}
		if entries, ok := state["ipv4-address"].([]any); ok && len(entries) > 0 {
			address, _ := entries[0].(map[string]any)
			s.WANAddress = settingsText(address["address"])
			s.Values.WANIP = s.WANAddress
			if bits, ok := address["mask"].(float64); ok {
				s.WANMask = net.IP(net.CIDRMask(int(bits), 32)).String()
			}
		}
		if routes, ok := state["route"].([]any); ok {
			for _, item := range routes {
				route, _ := item.(map[string]any)
				if settingsText(route["target"]) == "0.0.0.0" {
					s.Values.GatewayIP = settingsText(route["nexthop"])
					break
				}
			}
		}
	}
	if board, err := rpc.Call("system", "board", map[string]any{}); err == nil {
		release, _ := board["release"].(map[string]any)
		s.Values.Firmware = settingsText(release["version"])
		s.Values.Model = settingsText(board["model"])
		s.Values.Kernel = settingsText(board["kernel"])
		s.HasVeth = rpc.Exists("/sys/module/veth") || rpc.Exists("/lib/modules/"+settingsText(board["kernel"])+"/veth.ko")
	}
	blockedRadios := map[string]bool{}
	for name, raw := range wireless {
		sec, _ := raw.(map[string]any)
		if name != "nethera_uplink" && settingsText(sec["mode"]) == "sta" && !settingsBool(sec["disabled"]) {
			blockedRadios[settingsText(sec["device"])] = true
		}
	}
	uplinkRadios := []string{}
	for _, radio := range s.Caps.Radios {
		if !blockedRadios[radio] {
			uplinkRadios = append(uplinkRadios, radio)
		}
	}
	s.Caps = settingsCapabilities{RouterName: true, LAN: s.Values.Mode != "BRIDGE", Gateway: wan != nil && s.Values.Mode != "BRIDGE", WiFi: len(s.Values.WiFi) > 0, Guest: len(s.Caps.Radios) > 0 && wan != nil, Repeater: len(uplinkRadios) > 0 && wan != nil, Bridge: s.Bridge != "" && s.WANDevice != "" && s.Sysctls["/proc/sys/net/bridge/bridge-nf-call-iptables"] != "" && s.Sysctls["/proc/sys/net/bridge/bridge-nf-call-ip6tables"] != "", Updates: rpc.Exists("/usr/bin/owut") && rpc.Exists("/sbin/sysupgrade"), Profiling: true, Radios: s.Caps.Radios, UplinkRadios: uplinkRadios}
	if _, err := time.LoadLocation(s.Values.Timezone); err != nil {
		s.Caps.Updates = false
	}
	s.Caps.Bridge = s.Caps.Bridge && s.HasVeth && rpc.Exists(priorityBridgeMarker) && rpc.Exists("/usr/libexec/ip-full")
	if s.SysctlConfig != "" && !strings.HasPrefix(s.SysctlConfig, "# Nethera settings bridge") {
		s.Caps.Bridge = false
	}
	// Revision includes credentials as a one-way digest; telemetry never contains them.
	s.Revision = settingsHash(map[string]any{"packages": s.Packages, "sysctls": s.Sysctls, "sysctlConfig": s.SysctlConfig})
	if s.Values.Profiling {
		if raw, err := rpc.ReadFile("/proc/loadavg"); err == nil {
			fields := strings.Fields(string(raw))
			if len(fields) > 0 {
				load, _ := strconv.ParseFloat(fields[0], 64)
				s.Values.Metrics = &settingsMetrics{Load: load}
			}
		}
		if s.Values.Metrics != nil {
			if raw, err := rpc.ReadFile("/proc/meminfo"); err == nil {
				for _, line := range strings.Split(string(raw), "\n") {
					f := strings.Fields(line)
					if len(f) > 1 && f[0] == "MemAvailable:" {
						kb, _ := strconv.ParseInt(f[1], 10, 64)
						s.Values.Metrics.AvailableMB = kb / 1024
					}
				}
			}
			if raw, err := rpc.ReadFile("/proc/uptime"); err == nil {
				f := strings.Fields(string(raw))
				if len(f) > 0 {
					v, _ := strconv.ParseFloat(f[0], 64)
					s.Values.Metrics.UptimeSeconds = int64(v)
				}
			}
		}
	}
	return s, nil
}

type settingsReadSession struct {
	settingsRPC
	sid string
}

func (r settingsReadSession) Call(object, method string, payload map[string]any) (map[string]any, error) {
	if object == "uci" && method == "get" {
		payload["ubus_rpc_session"] = r.sid
	}
	return r.settingsRPC.Call(object, method, payload)
}
