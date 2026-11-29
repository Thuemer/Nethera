package main

// Bridged frames bypass a bridge master's egress queue. Shape downloads on a
// dedicated software link at the physical uplink ingress instead. Tin selection happens
// before redirection, using the destination station MAC (also covers IPv6).
import (
	"encoding/json"
	"errors"
	"net"
	"os"
	"regexp"
	"strconv"
	"strings"
)

const priorityBridgeIFB = "nth-down"
const priorityBridgePeer = "nth-lan"
const priorityBridgeAlias = "nethera-priority-bridge-v2"
const priorityBridgeStateFile = "/etc/nethera/priority-bridge.json"
const priorityBridgeMarker = "/var/run/nethera-priority-bridge-v2"

type priorityBridgeState struct {
	WAN    string `json:"wan"`
	LAN    string `json:"lan"`
	Digest string `json:"digest"`
}

func bridgeIPCommand() string {
	if _, err := os.Stat("/usr/libexec/ip-full"); err == nil {
		return "/usr/libexec/ip-full"
	}
	return "ip"
}
func (w priorityWorker) bridgeStatePath() string {
	if w.bridgePath != "" {
		return w.bridgePath
	}
	return priorityBridgeStateFile
}
func (w priorityWorker) bridgeTopology() (wan, lan string, enabled bool, err error) {
	read := w.read
	if read == nil {
		read = os.ReadFile
	}
	raw, e := read("/etc/config/nethera_settings")
	if e != nil {
		return "", "", false, nil
	}
	option := func(name string) string {
		r := regexp.MustCompile(`(?m)^\s*option\s+` + name + `\s+['"]?([a-zA-Z0-9_.:-]+)['"]?\s*$`)
		match := r.FindSubmatch(raw)
		if len(match) > 1 {
			return string(match[1])
		}
		return ""
	}
	if option("mode") != "BRIDGE" {
		return "", "", false, nil
	}
	wan = option("original_wan_device")
	if !interfacePattern.MatchString(wan) {
		return "", "", true, errors.New("bridge priority has no safe uplink device")
	}
	data, e := w.run("ubus", "call", "network.interface.lan", "status")
	if e != nil {
		return "", "", true, e
	}
	var status struct {
		Up           bool   `json:"up"`
		ConfigDevice string `json:"device"`
		Device       string `json:"l3_device"`
	}
	if json.Unmarshal(data, &status) != nil {
		return "", "", true, errors.New("invalid bridge status")
	}
	if status.Device == "" {
		status.Device = status.ConfigDevice
	}
	if !interfacePattern.MatchString(status.Device) {
		return "", "", true, errors.New("bridge uplink is not ready")
	}
	return wan, status.Device, true, nil
}
func bridgePriorityFilters(c priorityControl, wan string) [][]string {
	commands := [][]string{}
	pref := 40000
	for _, mac := range sortedPriorityMACs(c) {
		if c.Devices[mac] != "high" {
			continue
		}
		commands = append(commands, []string{"filter", "add", "dev", wan, "parent", "ffff:", "protocol", "all", "pref", fmtInt(pref), "flower", "skip_hw", "dst_mac", mac, "action", "skbedit", "priority", "0x7d000002", "action", "mirred", "egress", "redirect", "dev", priorityBridgeIFB})
		pref++
	}
	commands = append(commands, []string{"filter", "add", "dev", wan, "parent", "ffff:", "protocol", "all", "pref", "40999", "matchall", "skip_hw", "action", "skbedit", "priority", "0x7d000001", "action", "mirred", "egress", "redirect", "dev", priorityBridgeIFB})
	return commands
}
func fmtInt(value int) string { // no shell interpolation, only typed tc arguments
	return strconv.Itoa(value)
}
func (w priorityWorker) readBridgeState() (*priorityBridgeState, error) {
	raw, err := os.ReadFile(w.bridgeStatePath())
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var state priorityBridgeState
	if json.Unmarshal(raw, &state) != nil || !interfacePattern.MatchString(state.WAN) {
		return nil, errors.New("invalid bridge priority ownership record")
	}
	return &state, nil
}
func (w priorityWorker) bridgeFilters(wan string) ([]int, error) {
	data, err := w.run("tc", "-j", "filter", "show", "dev", wan, "parent", "ffff:")
	if err != nil {
		return nil, err
	}
	var filters []struct {
		Pref int `json:"pref"`
	}
	if json.Unmarshal(data, &filters) != nil {
		return nil, errors.New("invalid ingress filter readback")
	}
	prefs := []int{}
	for _, f := range filters {
		if f.Pref < 40000 || f.Pref > 40999 {
			return nil, errors.New("foreign uplink ingress filter; left unchanged")
		}
		found := false
		for _, p := range prefs {
			found = found || p == f.Pref
		}
		if !found {
			prefs = append(prefs, f.Pref)
		}
	}
	return prefs, nil
}
func (w priorityWorker) prepareBridgePriority(c priorityControl, wan, lan string, rate int) error {
	state, err := w.readBridgeState()
	if err != nil {
		return err
	}
	if state != nil && (state.WAN != wan || state.LAN != lan) {
		return errors.New("bridge uplink changed; clean up the previous owned ingress first")
	}
	qdisc, err := w.qdisc(wan)
	if err != nil {
		return err
	}
	if !ownsPriorityQueue(qdisc) && !freePriorityQueue(qdisc) {
		return errors.New("foreign uplink root qdisc; left unchanged")
	}
	ingress := strings.Contains(qdisc, " ingress ") || strings.Contains(qdisc, " clsact ")
	if ingress && state == nil {
		return errors.New("foreign uplink ingress qdisc; left unchanged")
	}
	if strings.Contains(qdisc, " clsact ") {
		return errors.New("foreign clsact qdisc; left unchanged")
	}
	link, linkErr := w.run(bridgeIPCommand(), "-j", "link", "show", "dev", priorityBridgeIFB)
	if linkErr == nil {
		var links []struct {
			Alias string `json:"ifalias"`
		}
		if json.Unmarshal(link, &links) != nil || len(links) != 1 || links[0].Alias != priorityBridgeAlias {
			return errors.New("foreign software uplink; left unchanged")
		}
	}
	if linkErr == nil {
		root, e := w.qdisc(priorityBridgeIFB)
		if e != nil {
			return e
		}
		if !ownsPriorityQueue(root) && !defaultBridgeQueue(root) {
			return errors.New("foreign software uplink root qdisc; left unchanged")
		}
	}
	prefs := []int{}
	if ingress {
		prefs, err = w.bridgeFilters(wan)
		if err != nil {
			return err
		}
	}
	digest := settingsHash(c.Devices)
	if state == nil {
		state = &priorityBridgeState{WAN: wan, LAN: lan}
	}
	data, _ := json.Marshal(state)
	if err = saveControl(w.bridgeStatePath(), data); err != nil {
		return err
	}
	if linkErr != nil {
		if err = w.command(bridgeIPCommand(), "link", "add", priorityBridgeIFB, "type", "veth", "peer", "name", priorityBridgePeer); err != nil {
			return err
		}
		if err = w.command(bridgeIPCommand(), "link", "set", "dev", priorityBridgeIFB, "alias", priorityBridgeAlias); err != nil {
			return err
		}
		if err = w.command(bridgeIPCommand(), "link", "set", "dev", priorityBridgePeer, "alias", priorityBridgeAlias); err != nil {
			return err
		}
	}
	root, err := w.qdisc(priorityBridgeIFB)
	if err != nil {
		return err
	}
	if rate > 0 && !ownsPriorityQueue(root) {
		if !defaultBridgeQueue(root) {
			return errors.New("foreign software uplink root qdisc; left unchanged")
		}
		if err = w.command("tc", cakeQueueArgs("replace", priorityBridgeIFB, rate, true)...); err != nil {
			return err
		}
	}
	if err = w.command(bridgeIPCommand(), "link", "set", "dev", priorityBridgeIFB, "up"); err != nil {
		return err
	}
	// The physical switch port stays outside br-lan. The veth hop forces every
	// WAN/LAN frame through software, including on DSA hardware switches.
	if !interfacePattern.MatchString(lan) {
		return errors.New("invalid bridge LAN")
	}
	if err = w.command(bridgeIPCommand(), "link", "set", "dev", priorityBridgePeer, "master", lan); err != nil {
		return err
	}
	if err = w.command(bridgeIPCommand(), "link", "set", "dev", priorityBridgePeer, "up"); err != nil {
		return err
	}
	uploadQdisc, err := w.qdisc(priorityBridgeIFB)
	if err != nil {
		return err
	}
	if strings.Contains(uploadQdisc, " clsact ") {
		return errors.New("foreign virtual ingress; left unchanged")
	}
	if !strings.Contains(uploadQdisc, " ingress ") {
		if err = w.command("tc", "qdisc", "add", "dev", priorityBridgeIFB, "handle", "ffff:", "ingress"); err != nil {
			return err
		}
		if err = w.command("tc", "filter", "add", "dev", priorityBridgeIFB, "parent", "ffff:", "protocol", "all", "pref", "49999", "matchall", "skip_hw", "action", "mirred", "egress", "redirect", "dev", wan); err != nil {
			return err
		}
	}
	if !ingress {
		if err = w.command("tc", "qdisc", "add", "dev", wan, "handle", "ffff:", "ingress"); err != nil {
			return err
		}
	}
	expected := bridgePriorityFilters(c, wan)
	if state.Digest != digest || len(prefs) != len(expected) {
		for _, pref := range prefs {
			if err = w.command("tc", "filter", "del", "dev", wan, "parent", "ffff:", "pref", fmtInt(pref)); err != nil {
				return err
			}
		}
		for _, args := range expected {
			if err = w.command("tc", args...); err != nil {
				return err
			}
		}
	}
	state.Digest = digest
	data, _ = json.Marshal(state)
	return saveControl(w.bridgeStatePath(), data)
}
func (w priorityWorker) cleanupBridgePriority() error {
	state, err := w.readBridgeState()
	if err != nil || state == nil {
		return err
	}
	link, linkErr := w.run(bridgeIPCommand(), "-j", "link", "show", "dev", priorityBridgeIFB)
	if linkErr == nil {
		var links []struct {
			Alias string `json:"ifalias"`
		}
		if json.Unmarshal(link, &links) != nil || len(links) != 1 || links[0].Alias != priorityBridgeAlias {
			return errors.New("IFB ownership changed; no resources removed")
		}
	}
	qdisc, err := w.qdisc(state.WAN)
	if err != nil {
		return err
	}
	if strings.Contains(qdisc, " clsact ") {
		return errors.New("foreign clsact qdisc; left unchanged")
	}
	if strings.Contains(qdisc, " ingress ") {
		if _, err = w.bridgeFilters(state.WAN); err != nil {
			return err
		}
		if err = w.command("tc", "qdisc", "del", "dev", state.WAN, "handle", "ffff:", "ingress"); err != nil {
			return err
		}
	}
	if linkErr == nil {
		root, e := w.qdisc(priorityBridgeIFB)
		if e != nil {
			return e
		}
		if !ownsPriorityQueue(root) && !defaultBridgeQueue(root) {
			return errors.New("foreign software uplink queue; owned interface left unchanged")
		}
		if err = w.deleteOwnedQueue(priorityBridgeIFB); err != nil {
			return err
		}
		if err = w.command(bridgeIPCommand(), "link", "del", "dev", priorityBridgeIFB); err != nil {
			return err
		}
	}
	return os.Remove(w.bridgeStatePath())
}

func defaultBridgeQueue(output string) bool {
	for _, line := range strings.Split(output, "\n") {
		if strings.Contains(" "+strings.TrimSpace(line)+" ", " root ") && !strings.HasPrefix(line, "qdisc noqueue 0:") && !strings.HasPrefix(line, "qdisc pfifo_fast 0:") && !strings.HasPrefix(line, "qdisc fq_codel 0:") {
			return false
		}
	}
	return true
}

// Guest IPv4 NAT hides a guest station's destination MAC at uplink ingress.
// Never acknowledge per-guest download priority on this L2 classification path.
func (w priorityWorker) bridgeGuestPriorityError(c priorityControl) error {
	read := w.read
	if read == nil {
		read = os.ReadFile
	}
	raw, err := read("/etc/config/nethera_settings")
	if err != nil {
		return nil
	}
	if !regexp.MustCompile(`(?m)^\s*option\s+guest_network\s+['"]?1['"]?\s*$`).Match(raw) {
		return nil
	}
	match := regexp.MustCompile(`(?m)^\s*option\s+guest_subnet\s+['"]?([0-9./]+)['"]?\s*$`).FindSubmatch(raw)
	if len(match) < 2 {
		return nil
	}
	_, subnet, err := net.ParseCIDR(string(match[1]))
	if err != nil {
		return errors.New("invalid guest subnet for bridge priority")
	}
	addresses, err := w.addresses()
	if err != nil {
		return err
	}
	for mac, mode := range c.Devices {
		if mode != "high" {
			continue
		}
		for _, address := range addresses[mac] {
			if subnet.Contains(net.ParseIP(address)) {
				return errors.New("Priorisierung von Gastgeräten ist im Bridge-Modus nicht verfügbar; Hauptnetzgeräte bleiben auswählbar")
			}
		}
	}
	return nil
}
