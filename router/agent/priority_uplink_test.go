package main

import (
	"errors"
	"strings"
	"testing"
)

func TestPriorityActiveUplinkDoesNotAssumeInterfaceName(t *testing.T) {
	for _, dev := range []string{"wan", "phy0-sta0", "pppoe-wan", "wwan0", "usb0"} {
		t.Run(dev, func(t *testing.T) {
			w := priorityWorker{read: func(string) ([]byte, error) { return nil, errors.New("not bridge") }, run: func(name string, args ...string) ([]byte, error) {
				switch name + " " + strings.Join(args, " ") {
				case "ubus call network.interface.lan status":
					return []byte(`{"l3_device":"br-lan"}`), nil
				case "ubus call network.interface dump":
					return []byte(`{"interface":[{"up":false,"l3_device":"unused"},{"up":true,"l3_device":"br-lan"},{"up":true,"l3_device":"` + dev + `"}]}`), nil
				case "ip -4 route show default":
					return []byte("default via 10.0.0.1 dev " + dev + " metric 10\n"), nil
				default:
					t.Fatalf("unexpected command %s %v", name, args)
					return nil, nil
				}
			}}
			devices, _, err := w.discover()
			if err != nil || len(devices) != 2 || devices[0] != dev || devices[1] != "br-lan" {
				t.Fatalf("%v %v", devices, err)
			}
		})
	}
}
func TestPriorityPreferredRouteAndUnsafeTopologies(t *testing.T) {
	up := map[string]bool{"wan": true, "phy0-sta0": true}
	dev, err := priorityRouteDevice("default via 10.0.0.1 dev wan metric 20\ndefault via 10.1.0.1 dev phy0-sta0 metric 5", up)
	if err != nil || dev != "phy0-sta0" {
		t.Fatalf("wrong active route %s %v", dev, err)
	}
	for _, routes := range []string{
		"default dev br-lan", "default dev offline", "default dev wan metric invalid", "default dev wan;reboot",
		"default dev wan metric 10\ndefault dev phy0-sta0 metric 10",
		"default nexthop via 10.0.0.1 dev wan weight 1 nexthop via 10.1.0.1 dev phy0-sta0 weight 1",
		"unreachable default", "",
	} {
		if _, err := priorityRouteDevice(routes, up); err == nil {
			t.Fatalf("accepted %q", routes)
		}
	}
}
func TestPriorityIPv6OnlyAndUplinkChange(t *testing.T) {
	current := "wan"
	w := priorityWorker{run: func(name string, args ...string) ([]byte, error) {
		switch name + " " + strings.Join(args, " ") {
		case "ubus call network.interface dump":
			return []byte(`{"interface":[{"up":true,"l3_device":"wan"},{"up":true,"l3_device":"usb0"}]}`), nil
		case "ip -4 route show default":
			return nil, nil
		case "ip -6 route show default":
			return []byte("default via fe80::1 dev " + current + " proto ra metric 512"), nil
		default:
			return nil, errors.New("unexpected command")
		}
	}}
	for _, dev := range []string{"wan", "usb0"} {
		current = dev
		actual, err := w.activeUplink("br-lan")
		if err != nil || actual != dev {
			t.Fatalf("%s %v", actual, err)
		}
	}
}
