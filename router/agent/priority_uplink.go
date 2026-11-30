package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Use the kernel's preferred default route, not a named UCI interface. This
// handles DHCP Ethernet, wireless STA, PPPoE and cellular netifd interfaces.
// Bridge mode has its own explicitly verified software forwarding path.
func (w priorityWorker) activeUplink(lan string) (string, error) {
	raw, err := w.run("ubus", "call", "network.interface", "dump")
	if err != nil {
		return "", fmt.Errorf("internet interface discovery failed: %w", err)
	}
	var dump struct {
		Interface []struct {
			Up       bool   `json:"up"`
			Device   string `json:"device"`
			L3Device string `json:"l3_device"`
		} `json:"interface"`
	}
	if err = json.Unmarshal(raw, &dump); err != nil {
		return "", errors.New("invalid internet interface status")
	}
	up := map[string]bool{}
	for _, iface := range dump.Interface {
		dev := iface.L3Device
		if dev == "" {
			dev = iface.Device
		}
		if iface.Up && interfacePattern.MatchString(dev) && dev != lan && dev != "lo" {
			up[dev] = true
		}
	}
	for _, family := range []string{"-4", "-6"} {
		routes, e := w.run("ip", family, "route", "show", "default")
		if e != nil {
			return "", fmt.Errorf("internet default route unavailable: %w", e)
		}
		if strings.TrimSpace(string(routes)) == "" {
			continue
		}
		return priorityRouteDevice(string(routes), up)
	}
	return "", errors.New("no active internet default route; waiting for uplink")
}

func priorityRouteDevice(routes string, up map[string]bool) (string, error) {
	selected := ""
	bestMetric := uint64(^uint64(0))
	ambiguous := false
	for _, line := range strings.Split(routes, "\n") {
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		if f[0] != "default" {
			return "", errors.New("unsupported internet default route")
		}
		dev := ""
		metric := uint64(0)
		for i := 1; i < len(f); i++ {
			switch f[i] {
			case "nexthop":
				return "", errors.New("multipath internet routes require per-uplink priority support")
			case "dev":
				i++
				if i >= len(f) || dev != "" {
					return "", errors.New("invalid default route device")
				}
				dev = f[i]
			case "metric":
				i++
				if i >= len(f) {
					return "", errors.New("invalid default route metric")
				}
				var err error
				metric, err = strconv.ParseUint(f[i], 10, 32)
				if err != nil {
					return "", errors.New("invalid default route metric")
				}
			}
		}
		if !interfacePattern.MatchString(dev) {
			return "", errors.New("invalid default route device")
		}
		if metric < bestMetric {
			selected, bestMetric, ambiguous = dev, metric, false
		} else if metric == bestMetric && dev != selected {
			ambiguous = true
		}
	}
	if selected == "" || !up[selected] {
		return "", errors.New("active internet uplink is not ready")
	}
	if ambiguous {
		return "", errors.New("equal-cost internet uplinks require per-uplink priority support")
	}
	return selected, nil
}
