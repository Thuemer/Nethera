package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const settingsStateFile = "/etc/nethera/settings-control.json"
const settingsOwner = "nethera-settings-v1"
const settingsRollbackSeconds = 120

var settingsRequestID = regexp.MustCompile(`^[a-zA-Z0-9_-]{12,80}$`)
var settingsName = regexp.MustCompile(`^[a-zA-Z0-9_]{1,63}$`)
var settingsHostname = regexp.MustCompile(`^[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)

type settingsWiFiChange struct {
	Section  string  `json:"section"`
	SSID     *string `json:"ssid,omitempty"`
	Hidden   *bool   `json:"hidden,omitempty"`
	Password *string `json:"password,omitempty"`
}
type settingsChanges struct {
	ForgetDevice   *string              `json:"forgetDevice,omitempty"`
	RouterName     *string              `json:"routerName,omitempty"`
	Mode           *string              `json:"mode,omitempty"`
	Updates        *bool                `json:"updates,omitempty"`
	LanIP          *string              `json:"lanIp,omitempty"`
	GatewayIP      *string              `json:"gatewayIp,omitempty"`
	GuestNetwork   *bool                `json:"guestNetwork,omitempty"`
	GuestSSID      *string              `json:"guestSsid,omitempty"`
	GuestPassword  *string              `json:"guestPassword,omitempty"`
	Profiling      *bool                `json:"profiling,omitempty"`
	UplinkSSID     *string              `json:"uplinkSsid,omitempty"`
	UplinkPassword *string              `json:"uplinkPassword,omitempty"`
	UplinkRadio    *string              `json:"uplinkRadio,omitempty"`
	WiFi           []settingsWiFiChange `json:"wifi,omitempty"`
}
type settingsCommand struct {
	V            int             `json:"v"`
	Version      int64           `json:"version"`
	RequestID    string          `json:"requestId"`
	BaseRevision string          `json:"baseRevision"`
	IssuedAt     int64           `json:"issuedAt"`
	ExpiresAt    int64           `json:"expiresAt"`
	Action       string          `json:"action"`
	Changes      settingsChanges `json:"changes"`
}
type settingsWiFi struct {
	Section    string `json:"section"`
	SSID       string `json:"ssid"`
	Radio      string `json:"radio"`
	Encryption string `json:"encryption"`
	Active     bool   `json:"active"`
	Hidden     bool   `json:"hidden"`
}
type settingsMetrics struct {
	Load          float64 `json:"load"`
	AvailableMB   int64   `json:"availableMb"`
	UptimeSeconds int64   `json:"uptimeSeconds"`
}
type settingsValues struct {
	RouterName      string           `json:"routerName"`
	Model           string           `json:"model"`
	Kernel          string           `json:"kernel"`
	WANIP           string           `json:"wanIp"`
	WANProtocol     string           `json:"wanProtocol"`
	WANUp           *bool            `json:"wanUp,omitempty"`
	DHCPEnabled     *bool            `json:"dhcpEnabled,omitempty"`
	DHCPLease       string           `json:"dhcpLease"`
	Mode            string           `json:"mode"`
	Updates         bool             `json:"updates"`
	LanIP           string           `json:"lanIp"`
	Netmask         string           `json:"netmask"`
	GatewayIP       string           `json:"gatewayIp"`
	GatewayOverride string           `json:"gatewayOverride"`
	GuestNetwork    bool             `json:"guestNetwork"`
	GuestSSID       string           `json:"guestSsid"`
	GuestIP         string           `json:"guestIp"`
	Profiling       bool             `json:"profiling"`
	UplinkSSID      string           `json:"uplinkSsid"`
	UplinkRadio     string           `json:"uplinkRadio"`
	Firmware        string           `json:"firmware"`
	Timezone        string           `json:"timezone"`
	DNSBlocking     *bool            `json:"dnsBlocking,omitempty"`
	WiFi            []settingsWiFi   `json:"wifi"`
	Metrics         *settingsMetrics `json:"metrics,omitempty"`
}
type settingsCapabilities struct {
	RouterName   bool     `json:"routerName"`
	LAN          bool     `json:"lanIp"`
	Gateway      bool     `json:"gatewayIp"`
	Guest        bool     `json:"guestNetwork"`
	WiFi         bool     `json:"wifi"`
	Repeater     bool     `json:"repeater"`
	Bridge       bool     `json:"bridge"`
	Updates      bool     `json:"updates"`
	Profiling    bool     `json:"profiling"`
	Radios       []string `json:"radios"`
	UplinkRadios []string `json:"uplinkRadios"`
	Error        string   `json:"error,omitempty"`
}
type settingsMaintenance struct {
	State     string `json:"state"`
	Day       string `json:"day,omitempty"`
	CheckedAt int64  `json:"checkedAt,omitempty"`
	Error     string `json:"error,omitempty"`
}
type settingsReport struct {
	ReconnectedDevices []string             `json:"reconnectedDevices,omitempty"`
	V                  int                  `json:"v"`
	TS                 int64                `json:"ts"`
	Version            int64                `json:"version"`
	RequestID          string               `json:"requestId,omitempty"`
	State              string               `json:"state"`
	Revision           string               `json:"revision"`
	Values             settingsValues       `json:"values"`
	Capabilities       settingsCapabilities `json:"capabilities"`
	PendingUntil       int64                `json:"pendingUntil,omitempty"`
	Error              string               `json:"error,omitempty"`
	Maintenance        settingsMaintenance  `json:"maintenance"`
}

func parseSettings(data []byte, now time.Time) (settingsCommand, error) {
	var c settingsCommand
	if len(data) > 16384 {
		return c, errors.New("settings command too large")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&c); err != nil {
		return c, errors.New("invalid settings payload")
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return c, errors.New("trailing settings payload")
	}
	if c.V != 1 || c.Version <= 0 || !settingsRequestID.MatchString(c.RequestID) || len(c.BaseRevision) != 64 {
		return c, errors.New("invalid settings envelope")
	}
	if _, err := hex.DecodeString(c.BaseRevision); err != nil {
		return c, errors.New("invalid revision")
	}
	if c.IssuedAt > now.Unix()+30 || c.IssuedAt < now.Unix()-180 || c.ExpiresAt <= now.Unix() || c.ExpiresAt > c.IssuedAt+180 {
		return c, errors.New("settings command expired or has invalid time")
	}
	if c.Action != "apply" && c.Action != "confirm" && c.Action != "rollback" && c.Action != "refresh" {
		return c, errors.New("invalid settings action")
	}
	if c.Action != "apply" && !c.Changes.empty() {
		return c, errors.New("only apply can contain changes")
	}
	if c.Action == "apply" && c.Changes.empty() {
		return c, errors.New("no settings changes")
	}
	if err := c.Changes.validate(); err != nil {
		return c, err
	}
	return c, nil
}
func (c settingsChanges) empty() bool { data, _ := json.Marshal(c); return string(data) == "{}" }
func (c settingsChanges) validate() error {
	if c.ForgetDevice != nil {
		mac, err := net.ParseMAC(*c.ForgetDevice)
		if err != nil || len(mac) != 6 || mac[0]&1 != 0 || mac.String() == "00:00:00:00:00:00" {
			return errors.New("invalid device MAC")
		}
		copy := c
		copy.ForgetDevice = nil
		if !copy.empty() {
			return errors.New("device removal cannot be mixed with router settings")
		}
	}

	if c.RouterName != nil && !settingsHostname.MatchString(*c.RouterName) {
		return errors.New("routerName must be a hostname with 1..63 letters, digits or hyphens")
	}
	if c.Mode != nil && *c.Mode != "GATEWAY" && *c.Mode != "REPEATER" && *c.Mode != "BRIDGE" {
		return errors.New("invalid operating mode")
	}
	for field, value := range map[string]*string{"lanIp": c.LanIP, "gatewayIp": c.GatewayIP} {
		if value != nil && !(field == "gatewayIp" && *value == "") && !settingsIPv4(*value) {
			return fmt.Errorf("invalid %s", field)
		}
	}
	for _, value := range []*string{c.GuestSSID, c.UplinkSSID} {
		if value != nil && !settingsSSID(*value) {
			return errors.New("SSID must contain 1..32 UTF-8 bytes without control characters")
		}
	}
	for _, value := range []*string{c.GuestPassword, c.UplinkPassword} {
		if value != nil && !settingsPassword(*value) {
			return errors.New("password must contain 8..63 printable ASCII characters or 64 hexadecimal characters")
		}
	}
	if c.UplinkRadio != nil && !settingsName.MatchString(*c.UplinkRadio) {
		return errors.New("invalid uplink radio")
	}
	if len(c.WiFi) > 8 {
		return errors.New("too many WLAN changes")
	}
	seen := map[string]bool{}
	for _, wifi := range c.WiFi {
		if !settingsName.MatchString(wifi.Section) || seen[wifi.Section] || (wifi.SSID == nil && wifi.Password == nil && wifi.Hidden == nil) {
			return errors.New("invalid or duplicate WLAN section")
		}
		seen[wifi.Section] = true
		if wifi.SSID != nil && !settingsSSID(*wifi.SSID) {
			return errors.New("invalid WLAN SSID")
		}
		if wifi.Password != nil && !settingsPassword(*wifi.Password) {
			return errors.New("invalid WLAN password")
		}
	}
	return nil
}
func settingsIPv4(s string) bool {
	ip := net.ParseIP(s)
	return ip != nil && ip.To4() != nil && ip.IsGlobalUnicast() && !ip.IsLoopback() && s == ip.String()
}
func settingsSSID(s string) bool {
	return utf8.ValidString(s) && len(s) > 0 && len(s) <= 32 && strings.TrimSpace(s) != "" && strings.IndexFunc(s, unicode.IsControl) < 0
}
func settingsPassword(s string) bool {
	if len(s) == 64 {
		_, err := hex.DecodeString(s)
		return err == nil
	}
	if len(s) < 8 || len(s) > 63 {
		return false
	}
	for _, c := range []byte(s) {
		if c < 32 || c > 126 {
			return false
		}
	}
	return true
}
func settingsHash(v any) string {
	data, _ := json.Marshal(v)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
