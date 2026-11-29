package main

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sort"
	"strings"
)

type settingsEdit struct {
	Package string `json:"package"`
	Section string `json:"section"`
	Option  string `json:"option,omitempty"`
	Before  any    `json:"before,omitempty"`
	After   any    `json:"after,omitempty"`
}
type settingsRuntimeEdit struct {
	Path   string `json:"path"`
	Before string `json:"before"`
	After  string `json:"after"`
}
type settingsPlan struct {
	Runtime   []settingsRuntimeEdit `json:"runtime,omitempty"`
	Edits     []settingsEdit        `json:"edits"`
	Reconnect bool                  `json:"reconnect"`
}

func (p *settingsPlan) set(s settingsSnapshot, pkg, section, option string, value any) {
	before := settingsSection(s.Packages[pkg], section)[option]
	for i, e := range p.Edits {
		if e.Package == pkg && e.Section == section && e.Option == option {
			if settingsHash(e.Before) == settingsHash(value) {
				p.Edits = append(p.Edits[:i], p.Edits[i+1:]...)
			} else {
				p.Edits[i].After = value
			}
			return
		}
	}
	if settingsHash(before) != settingsHash(value) {
		p.Edits = append(p.Edits, settingsEdit{pkg, section, option, before, value})
	}
}
func (p *settingsPlan) own(s settingsSnapshot, pkg, section, kind string) error {
	for _, e := range p.Edits {
		if e.Package == pkg && e.Section == section && e.Option == "" {
			if settingsText(e.After) != kind {
				return errors.New("conflicting settings section")
			}
			return nil
		}
	}
	old := settingsSection(s.Packages[pkg], section)
	if old != nil {
		if !settingsOwned(s, pkg, section, kind) {
			return errors.New("settings section conflicts with existing configuration: " + pkg + "." + section)
		}
		return nil
	}
	p.Edits = append(p.Edits, settingsEdit{Package: pkg, Section: section, After: kind})
	if pkg == "firewall" {
		owned := settingsList(settingsSection(s.Packages["nethera_settings"], "policy")["owned_sections"])
		for _, e := range p.Edits {
			if e.Package == "nethera_settings" && e.Section == "policy" && e.Option == "owned_sections" {
				owned = settingsList(e.After)
			}
		}
		entry := pkg + "." + section + ":" + kind
		if !settingsHas(owned, entry) {
			owned = append(owned, entry)
		}
		p.set(s, "nethera_settings", "policy", "owned_sections", owned)
	} else {
		p.set(s, pkg, section, "nethera_owner", settingsOwner)
	}
	return nil
}
func (p settingsPlan) batch(reverse bool) string {
	var out strings.Builder
	edits := append([]settingsEdit(nil), p.Edits...)
	if reverse {
		for i, j := 0, len(edits)-1; i < j; i, j = i+1, j-1 {
			edits[i], edits[j] = edits[j], edits[i]
		}
	}
	for _, e := range edits {
		value := e.After
		if reverse {
			value = e.Before
		}
		key := e.Package + "." + e.Section
		if e.Option != "" {
			key += "." + e.Option
		}
		if value == nil {
			fmt.Fprintf(&out, "delete %s\n", key)
			continue
		}
		if list, ok := value.([]string); ok {
			fmt.Fprintf(&out, "delete %s\n", key)
			for _, v := range list {
				fmt.Fprintf(&out, "add_list %s=%s\n", key, settingsQuote(v))
			}
			continue
		}
		if list, ok := value.([]any); ok {
			fmt.Fprintf(&out, "delete %s\n", key)
			for _, v := range list {
				fmt.Fprintf(&out, "add_list %s=%s\n", key, settingsQuote(settingsText(v)))
			}
			continue
		}
		fmt.Fprintf(&out, "set %s=%s\n", key, settingsQuote(settingsText(value)))
	}
	return out.String()
}
func buildSettingsPlan(s settingsSnapshot, c settingsChanges) (settingsPlan, error) {
	p := settingsPlan{}
	own := func(pkg, section, kind string) error { return p.own(s, pkg, section, kind) }
	set := func(pkg, section, option string, value any) { p.set(s, pkg, section, option, value) }
	enabled := func(v bool) string {
		if v {
			return "1"
		}
		return "0"
	}
	if err := c.validate(); err != nil {
		return p, err
	}
	if c.Mode != nil && *c.Mode == "BRIDGE" && (c.LanIP != nil || c.GatewayIP != nil) {
		return p, errors.New("bridge management addresses are assigned by the upstream router")
	}
	if c.Mode != nil && *c.Mode != s.Values.Mode && c.GatewayIP != nil && *c.GatewayIP != "" {
		return p, errors.New("set a gateway override only after the new uplink is confirmed")
	}

	if err := own("nethera_settings", "policy", "policy"); err != nil {
		return p, err
	}
	if c.RouterName != nil {
		set("system", s.System, "hostname", *c.RouterName)
	}
	if c.Profiling != nil {
		set("nethera_settings", "policy", "profiling", enabled(*c.Profiling))
	}
	if c.Updates != nil {
		if *c.Updates && !s.Caps.Updates {
			return p, errors.New("attended firmware upgrade is unavailable; install owut first")
		}
		set("nethera_settings", "policy", "updates", enabled(*c.Updates))
	}
	if c.LanIP != nil {
		if !s.Caps.LAN {
			return p, errors.New("LAN address is supplied by the upstream router in bridge mode")
		}
		if !settingsHostInSubnet(*c.LanIP, s.Values.Netmask) {
			return p, errors.New("LAN address cannot be the subnet or broadcast address")
		}
		candidate := settingsSubnet(*c.LanIP, s.Values.Netmask)
		for name, raw := range s.Packages["network"] {
			if name == "lan" {
				continue
			}
			sec, _ := raw.(map[string]any)
			other := settingsSubnet(settingsText(sec["ipaddr"]), settingsText(sec["netmask"]))
			if candidate != nil && other != nil && (candidate.Contains(other.IP) || other.Contains(candidate.IP)) {
				return p, errors.New("LAN subnet overlaps an existing interface")
			}
		}
		if uplink := settingsSubnet(s.WANAddress, s.WANMask); candidate != nil && uplink != nil && (candidate.Contains(uplink.IP) || uplink.Contains(candidate.IP)) {
			return p, errors.New("LAN subnet overlaps the active internet uplink")
		}
		set("network", "lan", "ipaddr", *c.LanIP)
		p.Reconnect = true
	}
	if c.GatewayIP != nil {
		if !s.Caps.Gateway {
			return p, errors.New("gateway override unavailable")
		}
		if *c.GatewayIP != "" {
			if s.WANAddress == "" || s.WANMask == "" {
				return p, errors.New("uplink subnet is not available; gateway override cannot be verified")
			}
			mask := net.ParseIP(s.WANMask).To4()
			subnet := net.IPNet{IP: net.ParseIP(s.WANAddress).Mask(net.IPMask(mask)), Mask: net.IPMask(mask)}
			if !subnet.Contains(net.ParseIP(*c.GatewayIP)) || *c.GatewayIP == s.WANAddress || !settingsHostInSubnet(*c.GatewayIP, s.WANMask) {
				return p, errors.New("gateway must be a different host inside the active uplink subnet")
			}

			if err := own("network", "nethera_default", "route"); err != nil {
				return p, err
			}
			set("network", "nethera_default", "interface", "wan")
			set("network", "nethera_default", "target", "0.0.0.0/0")
			set("network", "nethera_default", "gateway", *c.GatewayIP)
			set("network", "nethera_default", "disabled", "0")
			set("network", "wan", "defaultroute", "0")
		} else {
			if route := settingsSection(s.Packages["network"], "nethera_default"); route != nil {
				if settingsText(route["nethera_owner"]) != settingsOwner {
					return p, errors.New("foreign default route")
				}
				set("network", "nethera_default", "disabled", "1")
			}
			set("network", "wan", "defaultroute", "1")
		}
		set("nethera_settings", "policy", "gateway", *c.GatewayIP)
		p.Reconnect = true
	}
	for _, change := range c.WiFi {
		found := false
		for _, w := range s.Values.WiFi {
			if w.Section == change.Section {
				found = true
			}
		}
		if !found {
			return p, errors.New("WLAN section does not belong to the main LAN")
		}
		sec := settingsSection(s.Packages["wireless"], change.Section)
		enc := settingsText(sec["encryption"])
		if change.Password != nil {
			if enc != "psk2" && enc != "sae" && enc != "sae-mixed" && enc != "psk2+ccmp" {
				return p, errors.New("unsupported WLAN authentication; existing encryption is preserved")
			}
			set("wireless", change.Section, "key", *change.Password)
		}
		if change.SSID != nil {
			set("wireless", change.Section, "ssid", *change.SSID)
		}
		if change.Hidden != nil {
			set("wireless", change.Section, "hidden", enabled(*change.Hidden))
		}
		p.Reconnect = true
	}
	if c.GuestNetwork != nil || c.GuestSSID != nil || c.GuestPassword != nil {
		if err := settingsGuestPlan(s, c, &p); err != nil {
			return p, err
		}
		p.Reconnect = true
	}
	if c.Mode != nil || c.UplinkSSID != nil || c.UplinkPassword != nil || c.UplinkRadio != nil {
		if err := settingsModePlan(s, c, &p); err != nil {
			return p, err
		}
		p.Reconnect = true
	}
	return p, nil
}
func settingsHostInSubnet(address, mask string) bool {
	ip := net.ParseIP(address).To4()
	m := net.ParseIP(mask).To4()
	if ip == nil || m == nil {
		return false
	}
	if ones, bits := net.IPMask(m).Size(); bits != 32 || ones < 1 || ones > 30 {
		return false
	}
	v := binary.BigEndian.Uint32(ip)
	bits := binary.BigEndian.Uint32(m)
	return v&^bits != 0 && v&^bits != ^bits
}
func settingsGuestPlan(s settingsSnapshot, c settingsChanges, p *settingsPlan) error {
	if !s.Caps.Guest {
		return errors.New("no usable guest radio or routed uplink")
	}
	on := s.Values.GuestNetwork
	if c.GuestNetwork != nil {
		on = *c.GuestNetwork
	}
	existing := settingsSection(s.Packages["wireless"], "nethera_guest")
	if existing == nil && !on {
		return nil
	}
	guestSSID := s.Values.GuestSSID
	if c.GuestSSID != nil {
		guestSSID = *c.GuestSSID
	}
	if on {
		for _, wifi := range s.Values.WiFi {
			ssid := wifi.SSID
			for _, change := range c.WiFi {
				if change.Section == wifi.Section && change.SSID != nil {
					ssid = *change.SSID
				}
			}
			if guestSSID == ssid {
				return errors.New("guest WLAN must use a different SSID from the main WLAN")
			}
		}
		key := settingsText(existing["key"])
		if c.GuestPassword != nil {
			key = *c.GuestPassword
		}
		if !settingsPassword(key) {
			return errors.New("guest WLAN requires a valid secure password")
		}
	}
	if existing == nil && (c.GuestSSID == nil || c.GuestPassword == nil) {
		return errors.New("new guest network requires an SSID and password")
	}
	for _, section := range []struct{ pkg, name, kind string }{{"network", "nethera_guest_device", "device"}, {"network", "nethera_guest", "interface"}, {"wireless", "nethera_guest", "wifi-iface"}, {"dhcp", "nethera_guest", "dhcp"}, {"firewall", "nethera_guest", "zone"}, {"firewall", "nethera_guest_wan", "forwarding"}, {"firewall", "nethera_guest_dns", "rule"}, {"firewall", "nethera_guest_dhcp", "rule"}, {"firewall", "nethera_guest_private", "rule"}, {"firewall", "nethera_guest_ipv6", "rule"}, {"firewall", "nethera_guest_bridge_nat", "nat"}} {
		if err := p.own(s, section.pkg, section.name, section.kind); err != nil {
			return err
		}
	}
	set := func(pkg, section, option string, value any) { p.set(s, pkg, section, option, value) }
	ip := s.Values.GuestIP
	if ip == "" {
		ip = "192.168.237.1"
		lan := net.ParseIP(s.Values.LanIP).To4()
		if lan != nil && lan[0] == 192 && lan[1] == 168 && lan[2] == 237 {
			ip = "192.168.238.1"
		}
	}
	if uplink := settingsSubnet(s.WANAddress, s.WANMask); uplink != nil && uplink.Contains(net.ParseIP(ip)) {
		return errors.New("guest subnet overlaps the active uplink; guest network was not changed")
	}
	// Refuse overlapping configured local subnets, including custom non-LAN interfaces.
	for name, raw := range s.Packages["network"] {
		if name == "nethera_guest" {
			continue
		}
		sec, _ := raw.(map[string]any)
		addr := settingsText(sec["ipaddr"])
		mask := settingsText(sec["netmask"])
		if addr != "" {
			if mask == "" {
				mask = "255.255.255.0"
			}
			a := net.ParseIP(addr)
			m := net.ParseIP(mask).To4()
			if a != nil && m != nil {
				sub := net.IPNet{IP: a.Mask(net.IPMask(m)), Mask: net.IPMask(m)}
				if sub.Contains(net.ParseIP(ip)) {
					return errors.New("guest subnet overlaps an existing interface")
				}
			}
		}
	}
	set("network", "nethera_guest_device", "name", "br-nethera-g")
	set("network", "nethera_guest_device", "type", "bridge")
	set("network", "nethera_guest", "device", "br-nethera-g")
	set("network", "nethera_guest", "proto", "static")
	set("network", "nethera_guest", "ipaddr", ip)
	set("network", "nethera_guest", "netmask", "255.255.255.0")
	set("nethera_settings", "policy", "guest_subnet", ip+"/24")
	enabledValue := "0"
	if on {
		enabledValue = "1"
	}
	set("nethera_settings", "policy", "guest_network", enabledValue)
	guestRadio := s.Caps.Radios[0]
	for _, wifi := range s.Values.WiFi {
		if wifi.Active {
			guestRadio = wifi.Radio
			break
		}
	}
	set("wireless", "nethera_guest", "device", guestRadio)
	set("wireless", "nethera_guest", "mode", "ap")
	set("wireless", "nethera_guest", "network", "nethera_guest")
	set("wireless", "nethera_guest", "encryption", "psk2")
	set("wireless", "nethera_guest", "isolate", "1")
	disabled := "1"
	if on {
		disabled = "0"
	}
	set("wireless", "nethera_guest", "disabled", disabled)
	if c.GuestSSID != nil {
		set("wireless", "nethera_guest", "ssid", *c.GuestSSID)
	}
	if c.GuestPassword != nil {
		set("wireless", "nethera_guest", "key", *c.GuestPassword)
	}
	set("dhcp", "nethera_guest", "interface", "nethera_guest")
	set("dhcp", "nethera_guest", "start", "100")
	set("dhcp", "nethera_guest", "limit", "100")
	set("dhcp", "nethera_guest", "leasetime", "1h")
	set("dhcp", "nethera_guest", "ignore", disabled)
	set("firewall", "nethera_guest", "name", "nethera_guest")
	set("firewall", "nethera_guest", "network", []string{"nethera_guest"})
	set("firewall", "nethera_guest", "device", []string{"br-nethera-g"})
	set("firewall", "nethera_guest", "input", "REJECT")
	set("firewall", "nethera_guest", "output", "ACCEPT")
	set("firewall", "nethera_guest", "forward", "REJECT")
	set("firewall", "nethera_guest_wan", "src", "nethera_guest")
	set("firewall", "nethera_guest_bridge_nat", "src", "lan")
	set("firewall", "nethera_guest_bridge_nat", "src_ip", ip+"/24")
	set("firewall", "nethera_guest_bridge_nat", "target", "MASQUERADE")
	set("firewall", "nethera_guest_bridge_nat", "family", "ipv4")
	natEnabled := "0"
	if s.Values.Mode == "BRIDGE" {
		natEnabled = "1"
	}
	set("firewall", "nethera_guest_bridge_nat", "enabled", natEnabled)
	dest := "wan"
	if s.Values.Mode == "BRIDGE" {
		dest = "lan"
	}
	set("firewall", "nethera_guest_wan", "dest", dest)
	set("firewall", "nethera_guest_private", "src", "nethera_guest")
	set("firewall", "nethera_guest_private", "dest", "*")
	set("firewall", "nethera_guest_private", "dest_ip", []string{"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12", "192.168.0.0/16", "224.0.0.0/4"})
	set("firewall", "nethera_guest_private", "proto", "all")
	set("firewall", "nethera_guest_private", "target", "REJECT")
	set("firewall", "nethera_guest_private", "family", "ipv4")
	set("firewall", "nethera_guest_ipv6", "src", "nethera_guest")
	set("firewall", "nethera_guest_ipv6", "dest", "*")
	set("firewall", "nethera_guest_ipv6", "family", "ipv6")
	set("firewall", "nethera_guest_ipv6", "proto", "all")
	set("firewall", "nethera_guest_ipv6", "target", "REJECT")
	for name, port := range map[string]string{"nethera_guest_dns": "53", "nethera_guest_dhcp": "67"} {
		set("firewall", name, "src", "nethera_guest")
		set("firewall", name, "proto", "udp")
		if port == "53" {
			set("firewall", name, "proto", "tcp udp")
		}
		set("firewall", name, "dest_port", port)
		set("firewall", name, "target", "ACCEPT")
		set("firewall", name, "family", "ipv4")
	}
	return nil
}
func settingsModePlan(s settingsSnapshot, c settingsChanges, p *settingsPlan) error {
	mode := s.Values.Mode
	if c.Mode != nil {
		mode = *c.Mode
	}
	set := func(pkg, section, option string, value any) { p.set(s, pkg, section, option, value) }
	if mode == "BRIDGE" {
		if !s.Caps.Bridge {
			return errors.New("bridge mode requires a managed LAN bridge, a dedicated WAN port and br_netfilter")
		}

	}
	if mode == "REPEATER" {
		for name, raw := range s.Packages["wireless"] {
			sec, _ := raw.(map[string]any)
			if name != "nethera_uplink" && settingsText(sec["mode"]) == "sta" && !settingsBool(sec["disabled"]) && settingsHas(settingsList(sec["network"]), "wan") {
				return errors.New("an existing wireless WAN uplink must be kept unchanged")
			}
		}
		if !s.Caps.Repeater {
			return errors.New("wireless uplink unavailable")
		}
		if err := p.own(s, "wireless", "nethera_uplink", "wifi-iface"); err != nil {
			return err
		}
		radio := s.Values.UplinkRadio
		if c.UplinkRadio != nil {
			radio = *c.UplinkRadio
		}
		if !settingsHas(s.Caps.UplinkRadios, radio) {
			return errors.New("select an available uplink radio")
		}
		ssid := s.Values.UplinkSSID
		if c.UplinkSSID != nil {
			ssid = *c.UplinkSSID
		}
		if !settingsSSID(ssid) {
			return errors.New("repeater requires an uplink SSID")
		}
		if settingsSection(s.Packages["wireless"], "nethera_uplink") == nil && c.UplinkPassword == nil {
			return errors.New("repeater requires an uplink password")
		}
		policy := settingsSection(s.Packages["nethera_settings"], "policy")
		restoreChannel := func(oldRadio string) {
			if !settingsName.MatchString(oldRadio) {
				return
			}
			value, known := policy["original_channel_"+oldRadio]
			if !known {
				return
			}
			var original any
			if settingsText(value) != "" {
				original = value
			}
			set("wireless", oldRadio, "channel", original)
		}
		if s.Values.Mode != "REPEATER" || radio != s.Values.UplinkRadio {
			if s.Values.Mode == "REPEATER" {
				restoreChannel(s.Values.UplinkRadio)
			}
			set("nethera_settings", "policy", "original_channel_"+radio, settingsText(settingsSection(s.Packages["wireless"], radio)["channel"]))
		}
		set("wireless", radio, "channel", "auto")
		set("wireless", "nethera_uplink", "device", radio)
		set("wireless", "nethera_uplink", "mode", "sta")
		set("wireless", "nethera_uplink", "network", "wan")
		set("wireless", "nethera_uplink", "encryption", "sae-mixed")
		set("wireless", "nethera_uplink", "ssid", ssid)
		set("wireless", "nethera_uplink", "disabled", "0")
		if c.UplinkPassword != nil {
			set("wireless", "nethera_uplink", "key", *c.UplinkPassword)
		}
		set("network", "wan", "device", nil)
		set("network", "wan", "proto", "dhcp")
	} else if settingsSection(s.Packages["wireless"], "nethera_uplink") != nil {
		set("wireless", "nethera_uplink", "disabled", "1")
		oldRadio := s.Values.UplinkRadio
		policy := settingsSection(s.Packages["nethera_settings"], "policy")
		if value, known := policy["original_channel_"+oldRadio]; known && settingsName.MatchString(oldRadio) {
			var original any
			if settingsText(value) != "" {
				original = value
			}
			set("wireless", oldRadio, "channel", original)
		}

	}
	if mode != s.Values.Mode {

		next := map[string]string{}
		for k, v := range s.Sysctls {
			next[k] = v
		}
		for _, name := range []string{"bridge-nf-call-iptables", "bridge-nf-call-ip6tables"} {
			path := "/proc/sys/net/bridge/" + name
			before := s.Sysctls[path]
			if mode == "BRIDGE" {
				if before != "0" && before != "1" {
					return errors.New("bridge netfilter is unavailable")
				}
				p.Runtime = append(p.Runtime, settingsRuntimeEdit{path, before, "1"})
				next[path] = "1"
				set("nethera_settings", "policy", "original_"+strings.ReplaceAll(name, "-", "_"), before)
			} else if s.Values.Mode == "BRIDGE" {
				original := settingsText(settingsSection(s.Packages["nethera_settings"], "policy")["original_"+strings.ReplaceAll(name, "-", "_")])
				if original == "0" || original == "1" {
					p.Runtime = append(p.Runtime, settingsRuntimeEdit{path, before, original})
					next[path] = original
				}
			}
		}

		if mode == "BRIDGE" || s.Values.Mode == "BRIDGE" {
			if s.SysctlConfig != "" && !strings.HasPrefix(s.SysctlConfig, "# Nethera settings bridge") {
				return errors.New("foreign bridge sysctl file; left unchanged")
			}
			config := settingsBridgeSysctlConfig(next["/proc/sys/net/bridge/bridge-nf-call-iptables"], next["/proc/sys/net/bridge/bridge-nf-call-ip6tables"])
			p.Runtime = append(p.Runtime, settingsRuntimeEdit{settingsBridgeSysctlFile, s.SysctlConfig, config})
		}
		// Persist the precise original option values in the protected policy, never a
		// whole-package replacement. This also permits transition back after reboot.
		policy := settingsSection(s.Packages["nethera_settings"], "policy")
		if s.Values.Mode == "GATEWAY" {
			encoded, _ := json.Marshal(settingsSection(s.Packages["network"], "lan")["ipaddr"])
			set("nethera_settings", "policy", "original_lan_ipaddr_json", string(encoded))
			set("nethera_settings", "policy", "original_gateway", s.Values.GatewayOverride)
			set("nethera_settings", "policy", "original_wan_defaultroute", settingsText(settingsSection(s.Packages["network"], "wan")["defaultroute"]))
			for _, e := range []struct{ sec, opt string }{{"wan", "device"}, {"wan", "proto"}, {"lan", "proto"}, {"lan", "ipaddr"}} {
				value := settingsText(settingsSection(s.Packages["network"], e.sec)[e.opt])
				set("nethera_settings", "policy", "original_"+e.sec+"_"+e.opt, value)
			}
			set("nethera_settings", "policy", "original_dhcp_ignore", settingsText(settingsSection(s.Packages["dhcp"], "lan")["ignore"]))
			for _, option := range []string{"ra", "dhcpv6", "ndp"} {
				set("nethera_settings", "policy", "original_dhcp_"+option, settingsText(settingsSection(s.Packages["dhcp"], "lan")[option]))
			}
			for _, option := range []string{"auto", "disabled"} {
				set("nethera_settings", "policy", "original_wan6_"+option, settingsText(settingsSection(s.Packages["network"], "wan6")[option]))
			}

		}
		original := func(sec, opt string) string {
			if s.Values.Mode == "GATEWAY" {
				return settingsText(settingsSection(s.Packages["network"], sec)[opt])
			}
			return settingsText(policy["original_"+sec+"_"+opt])
		}
		ports := settingsList(settingsSection(s.Packages["network"], s.Bridge)["ports"])
		wanDevice := s.WANDevice
		if wanDevice == "" {
			wanDevice = original("wan", "device")
		}
		if mode == "BRIDGE" {
			if !settingsHas(ports, priorityBridgePeer) {
				ports = append(ports, priorityBridgePeer)
			}
			set("network", s.Bridge, "ports", ports)
			set("network", "lan", "proto", "dhcp")
			set("network", "lan", "ipaddr", nil)
			set("network", "wan", "device", wanDevice)
			set("network", "wan", "proto", "none")
			set("dhcp", "lan", "ignore", "1")
			for _, option := range []string{"ra", "dhcpv6", "ndp"} {
				set("dhcp", "lan", option, "disabled")
			}
			if settingsSection(s.Packages["network"], "wan6") != nil {
				set("network", "wan6", "auto", "0")
				set("network", "wan6", "disabled", "1")
			}

		} else if s.Values.Mode == "BRIDGE" {
			out := []string{}
			for _, port := range ports {
				if port != priorityBridgePeer {
					out = append(out, port)
				}
			}
			set("network", s.Bridge, "ports", out)
			set("network", "lan", "proto", original("lan", "proto"))
			var address any = original("lan", "ipaddr")
			if encoded := settingsText(policy["original_lan_ipaddr_json"]); encoded != "" {
				if json.Unmarshal([]byte(encoded), &address) != nil {
					return errors.New("invalid preserved LAN address")
				}
			}
			set("network", "lan", "ipaddr", address)
			restore := func(pkg, section, option, key string) {
				value := settingsText(policy[key])
				var original any
				if value != "" {
					original = value
				}
				set(pkg, section, option, original)
			}
			restore("dhcp", "lan", "ignore", "original_dhcp_ignore")
			for _, option := range []string{"ra", "dhcpv6", "ndp"} {
				restore("dhcp", "lan", option, "original_dhcp_"+option)
			}
			if settingsSection(s.Packages["network"], "wan6") != nil {
				for _, option := range []string{"auto", "disabled"} {
					restore("network", "wan6", option, "original_wan6_"+option)
				}
			}
		}
		if mode != "GATEWAY" {
			set("network", "wan", "defaultroute", "1")
			if route := settingsSection(s.Packages["network"], "nethera_default"); route != nil && settingsText(route["nethera_owner"]) == settingsOwner {
				set("network", "nethera_default", "disabled", "1")
				set("network", "wan", "defaultroute", "1")
			}
			set("nethera_settings", "policy", "gateway", "")
		}
		if mode == "GATEWAY" {
			var originalDefault any
			if value := settingsText(policy["original_wan_defaultroute"]); value != "" {
				originalDefault = value
			}
			set("network", "wan", "defaultroute", originalDefault)
			gateway := settingsText(policy["original_gateway"])
			set("nethera_settings", "policy", "gateway", gateway)
			if route := settingsSection(s.Packages["network"], "nethera_default"); route != nil && settingsText(route["nethera_owner"]) == settingsOwner {
				disabled := "1"
				if gateway != "" {
					disabled = "0"
					set("network", "nethera_default", "gateway", gateway)
				}
				set("network", "nethera_default", "disabled", disabled)
				var defaultroute any
				if value := settingsText(policy["original_wan_defaultroute"]); value != "" {
					defaultroute = value
				}
				set("network", "wan", "defaultroute", defaultroute)
			}
			set("network", "wan", "device", original("wan", "device"))
			set("network", "wan", "proto", original("wan", "proto"))
		}
		guestEnabled := s.Values.GuestNetwork
		if c.GuestNetwork != nil {
			guestEnabled = *c.GuestNetwork
		}
		if guestEnabled {
			natEnabled := "0"
			if mode == "BRIDGE" {
				natEnabled = "1"
			}
			set("firewall", "nethera_guest_bridge_nat", "enabled", natEnabled)
			if mode == "BRIDGE" {
				set("firewall", "nethera_guest_wan", "dest", "lan")
			} else {
				set("firewall", "nethera_guest_wan", "dest", "wan")
			}
		}
		set("nethera_settings", "policy", "mode", mode)
	}
	return nil
}

// Stable ordering makes scoped rollback tests and review straightforward.
func settingsPlanPackages(p settingsPlan) []string {
	set := map[string]bool{}
	for _, e := range p.Edits {
		set[e.Package] = true
	}
	out := []string{}
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func (p settingsPlan) operations(reverse bool) string {
	edits := append([]settingsEdit(nil), p.Edits...)
	if reverse {
		for i, j := 0, len(edits)-1; i < j; i, j = i+1, j-1 {
			edits[i], edits[j] = edits[j], edits[i]
		}
	}
	out := []map[string]any{}
	for _, e := range edits {
		v := e.After
		if reverse {
			v = e.Before
		}
		out = append(out, map[string]any{"package": e.Package, "section": e.Section, "option": e.Option, "value": v})
	}
	data, _ := json.Marshal(out)
	return string(data)
}

func settingsOwned(s settingsSnapshot, pkg, section, kind string) bool {
	sec := settingsSection(s.Packages[pkg], section)
	if settingsText(sec[".type"]) != kind {
		return false
	}
	if pkg == "firewall" {
		return settingsHas(settingsList(settingsSection(s.Packages["nethera_settings"], "policy")["owned_sections"]), pkg+"."+section+":"+kind)
	}
	return settingsText(sec["nethera_owner"]) == settingsOwner
}

func settingsSubnet(address, mask string) *net.IPNet {
	if _, sub, err := net.ParseCIDR(address); err == nil {
		return sub
	}
	ip := net.ParseIP(address)
	if ip == nil || ip.To4() == nil {
		return nil
	}
	if mask == "" {
		mask = "255.255.255.0"
	}
	m := net.ParseIP(mask).To4()
	if m == nil {
		return nil
	}
	bits := net.IPMask(m)
	if _, size := bits.Size(); size != 32 {
		return nil
	}
	return &net.IPNet{IP: ip.Mask(bits), Mask: bits}
}
