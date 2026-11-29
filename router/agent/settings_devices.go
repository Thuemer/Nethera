package main

import (
	"errors"
	"strings"
)

// Only main-LAN APs and the settings-owned guest AP are managed. Never issue
// hostapd commands to another service's radio or to the wireless uplink.
func settingsClients(rpc settingsRPC) (map[string]string, error) {
	s, err := discoverSettings(rpc)
	if err != nil {
		return nil, err
	}
	allowed := map[string]bool{}
	for _, w := range s.Values.WiFi {
		allowed[w.Section] = true
	}
	if settingsText(settingsSection(s.Packages["wireless"], "nethera_guest")["nethera_owner"]) == settingsOwner {
		allowed["nethera_guest"] = true
	}
	status, err := rpc.Call("network.wireless", "status", map[string]any{})
	if err != nil {
		return nil, errors.New("WLAN status unavailable; device was not removed")
	}
	clients := map[string]string{}
	for _, raw := range status {
		radio, _ := raw.(map[string]any)
		interfaces, _ := radio["interfaces"].([]any)
		for _, raw := range interfaces {
			iface, _ := raw.(map[string]any)
			if !allowed[settingsText(iface["section"])] {
				continue
			}
			name := settingsText(iface["ifname"])
			if !interfacePattern.MatchString(name) {
				return nil, errors.New("invalid WLAN interface")
			}
			data, err := rpc.Call("hostapd."+name, "get_clients", map[string]any{})
			if err != nil {
				return nil, errors.New("WLAN clients unavailable; device was not removed")
			}
			connected, _ := data["clients"].(map[string]any)
			for mac, rawClient := range connected {
				if client, ok := rawClient.(map[string]any); ok {
					if associated, present := client["assoc"]; present && associated != true {
						continue
					}
				}
				mac = strings.ToLower(mac)
				if macPattern.MatchString(mac) {
					clients[mac] = "hostapd." + name
				}
			}
		}
	}
	return clients, nil
}
func (w *settingsWorker) forgetDevice(mac string) error {
	mac = strings.ToLower(mac)
	clients, err := settingsClients(w.rpc)
	if err != nil {
		return err
	}
	if object, ok := clients[mac]; ok {
		if _, err = w.rpc.Call(object, "del_client", map[string]any{"addr": mac, "reason": 1, "deauth": true, "ban_time": 5000}); err != nil {
			return errors.New("router could not disconnect the device")
		}
		check, err := settingsClients(w.rpc)
		if err != nil {
			return err
		}
		if _, stillConnected := check[mac]; stillConnected {
			return errors.New("device is still connected; removal was not confirmed")
		}
	}
	if w.saved.Forgotten == nil {
		w.saved.Forgotten = map[string]int64{}
	}
	if len(w.saved.Forgotten) >= 128 {
		return errors.New("too many pending removed devices")
	}
	w.saved.Forgotten[mac] = w.now().Unix()
	filtered := []string{}
	for _, m := range w.saved.Reconnected {
		if m != mac {
			filtered = append(filtered, m)
		}
	}
	w.saved.Reconnected = filtered
	w.saved.State = "deviceForgotten"
	w.saved.Error = ""
	return w.persist()
}
func (w *settingsWorker) checkReconnections() {
	if len(w.saved.Forgotten) == 0 {
		return
	}
	clients, err := settingsClients(w.rpc)
	if err != nil {
		return
	}
	changed := false
	for mac := range w.saved.Forgotten {
		if _, ok := clients[mac]; ok {
			w.saved.Reconnected = append(w.saved.Reconnected, mac)
			delete(w.saved.Forgotten, mac)
			changed = true
		}
	}
	if len(w.saved.Reconnected) > 128 {
		w.saved.Reconnected = w.saved.Reconnected[len(w.saved.Reconnected)-128:]
	}
	if changed {
		_ = w.persist()
	}
}
