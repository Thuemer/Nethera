package main

import "errors"

// Confirmation requires committed readback plus operational interfaces. The
// dashboard must not turn a successful UCI write into a false success message.
func verifySettings(rpc settingsRPC, s settingsSnapshot, p settingsPlan) error {
	for _, e := range p.Edits {
		section := settingsSection(s.Packages[e.Package], e.Section)
		if e.Option == "" {
			if settingsText(section[".type"]) != settingsText(e.After) {
				return errors.New("settings readback differs from the requested section")
			}
			continue
		}
		if settingsHash(section[e.Option]) != settingsHash(e.After) {
			return errors.New("settings readback differs from the requested value")
		}
		if e.Package == "system" && e.Option == "hostname" {
			board, err := rpc.Call("system", "board", map[string]any{})
			if err != nil || settingsText(board["hostname"]) != settingsText(e.After) {
				return errors.New("router hostname has not become active yet")
			}
		}
	}
	networkChange, wifiChange := false, false
	for _, e := range p.Edits {
		networkChange = networkChange || e.Package == "network"
		wifiChange = wifiChange || e.Package == "wireless"
	}
	if networkChange {
		lan, err := rpc.Call("network.interface.lan", "status", map[string]any{})
		if err != nil || lan["up"] != true {
			return errors.New("LAN interface is not operational yet")
		}
		uplink := "wan"
		if s.Values.Mode == "BRIDGE" {
			uplink = "lan"
		}
		wan, err := rpc.Call("network.interface."+uplink, "status", map[string]any{})
		if err != nil || wan["up"] != true {
			return errors.New("internet uplink is not operational yet")
		}
	}
	if wifiChange {
		status, err := rpc.Call("network.wireless", "status", map[string]any{})
		if err != nil {
			return errors.New("WLAN operational status unavailable")
		}
		affected := map[string]bool{}
		for _, e := range p.Edits {
			if e.Package != "wireless" {
				continue
			}
			section := settingsSection(s.Packages["wireless"], e.Section)
			if settingsText(section[".type"]) == "wifi-iface" {
				affected[e.Section] = true
			} else {
				for name, raw := range s.Packages["wireless"] {
					iface, _ := raw.(map[string]any)
					if settingsText(iface["device"]) == e.Section {
						affected[name] = true
					}
				}
			}
		}
		for name := range affected {
			sec := settingsSection(s.Packages["wireless"], name)
			if settingsBool(sec["disabled"]) {
				continue
			}
			radio, _ := status[settingsText(sec["device"])].(map[string]any)
			found := false
			if radio["up"] == true && radio["pending"] != true {
				if interfaces, ok := radio["interfaces"].([]any); ok {
					for _, raw := range interfaces {
						iface, _ := raw.(map[string]any)
						if settingsText(iface["section"]) != name {
							continue
						}
						ifname := settingsText(iface["ifname"])
						if !interfacePattern.MatchString(ifname) {
							continue
						}
						actual, err := rpc.Call("iwinfo", "info", map[string]any{"device": ifname})
						if err == nil && settingsText(actual["ssid"]) == settingsText(sec["ssid"]) {
							found = true
						}
					}
				}
			}
			if !found {
				return errors.New("requested WLAN is not operational yet")
			}
		}
	}
	return nil
}
