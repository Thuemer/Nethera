package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

type settingsRPC interface {
	Call(string, string, map[string]any) (map[string]any, error)
	Stage(string, string) error
	ReadFile(string) ([]byte, error)
	Exists(string) bool
	WriteRuntime(string, string) error
}
type settingsSystemRPC struct{}

func (settingsSystemRPC) Call(object, method string, payload map[string]any) (map[string]any, error) {
	data, _ := json.Marshal(payload)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	// Caller supplies only sanitized identifiers; raw command output may contain
	// credentials and is intentionally never included in errors or logs.
	raw, err := exec.CommandContext(ctx, "ubus", "call", object, method, string(data)).Output()
	if err != nil {
		return nil, errors.New("OpenWrt RPC operation failed: " + object + "/" + method)
	}
	result := map[string]any{}
	if len(strings.TrimSpace(string(raw))) > 0 && json.Unmarshal(raw, &result) != nil {
		return nil, errors.New("invalid OpenWrt RPC response")
	}
	return result, nil
}

// Use the public RPC API, not rpcd's private staging directory layout.
// JSON goes through stdin; SSIDs/passwords never become process arguments.
const settingsStageScript = `
let fs = require("fs"), u = require("ubus"), c = u.connect();
if (!c) exit(1);
let input = json(fs.readfile("/dev/stdin"));
function call(method, payload) {
 payload.ubus_rpc_session = input.session;
 let result = c.call("uci", method, payload);
 if (u.error()) exit(1);
 return result;
}
for (let e in input.edits) {
 let p = {config:e.package, section:e.section};
 if (!e.option) {
  if (e.value == null) call("delete", p);
  else call("add", {config:e.package, name:e.section, type:e.value});
 } else {
  if (e.value == null) {
   let found = c.call("uci", "get", {config:e.package, section:e.section, option:e.option, ubus_rpc_session:input.session});
   let error = u.error(true);
   if (!error) { p.option=e.option; call("delete", p); }
   else if (error != 4) exit(1);
  } else {
   p.values = {}; p.values[e.option] = e.value;
   call("set", p);
  }
 }
}
`

func (settingsSystemRPC) Stage(session, operations string) error {
	if !regexp.MustCompile(`^[a-f0-9]{32}$`).MatchString(session) {
		return errors.New("invalid local UCI session")
	}
	var edits any
	if json.Unmarshal([]byte(operations), &edits) != nil {
		return errors.New("invalid local settings plan")
	}
	data, _ := json.Marshal(map[string]any{"session": session, "edits": edits})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ucode", "-e", settingsStageScript)
	cmd.Stdin = strings.NewReader(string(data))
	if err := cmd.Run(); err != nil {
		return errors.New("UCI staging rejected the settings")
	}
	return nil
}
func (settingsSystemRPC) ReadFile(path string) ([]byte, error) { return os.ReadFile(path) }
func (settingsSystemRPC) Exists(path string) bool              { _, err := os.Stat(path); return err == nil }
func settingsQuote(value string) string                        { return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'" }
func settingsText(v any) string                                { s, _ := v.(string); return s }
func settingsBool(v any) bool                                  { return settingsText(v) == "1" || v == true }
func settingsList(v any) []string {
	switch value := v.(type) {
	case string:
		return strings.Fields(value)
	case []any:
		out := []string{}
		for _, item := range value {
			out = append(out, settingsText(item))
		}
		return out
	case []string:
		return value
	}
	return nil
}
func settingsHas(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}
func settingsSection(raw map[string]any, key string) map[string]any {
	section, _ := raw[key].(map[string]any)
	return section
}
func settingsConfig(rpc settingsRPC, name string) (map[string]any, error) {
	raw, err := rpc.Call("uci", "get", map[string]any{"config": name})
	if err != nil {
		return nil, err
	}
	values, _ := raw["values"].(map[string]any)
	if values == nil {
		return nil, errors.New("missing UCI package " + name)
	}
	return values, nil
}
func settingsOptionalConfig(rpc settingsRPC, name string) map[string]any {
	v, err := settingsConfig(rpc, name)
	if err != nil {
		return map[string]any{}
	}
	return v
}
func settingsSession(rpc settingsRPC) (string, error) {
	raw, err := rpc.Call("session", "create", map[string]any{"timeout": 300})
	if err != nil {
		return "", err
	}
	sid := settingsText(raw["ubus_rpc_session"])
	if !regexp.MustCompile(`^[a-f0-9]{32}$`).MatchString(sid) {
		return "", errors.New("invalid local RPC session")
	}
	objects := []any{}
	for _, name := range []string{"system", "network", "wireless", "firewall", "dhcp", "nethera_settings"} {
		objects = append(objects, []string{name, "read"}, []string{name, "write"})
	}
	if _, err = rpc.Call("session", "grant", map[string]any{"ubus_rpc_session": sid, "scope": "uci", "objects": objects}); err != nil {
		_, _ = rpc.Call("session", "destroy", map[string]any{"ubus_rpc_session": sid})
		return "", err
	}
	return sid, nil
}

const settingsBridgeSysctlFile = "/etc/sysctl.d/99-nethera-settings-bridge.conf"

func settingsBridgeSysctlConfig(v4, v6 string) string {
	return "# Nethera settings bridge\nnet.bridge.bridge-nf-call-iptables=" + v4 + "\nnet.bridge.bridge-nf-call-ip6tables=" + v6 + "\n"
}
func (settingsSystemRPC) WriteRuntime(path, value string) error {
	if path == settingsBridgeSysctlFile {
		if old, err := os.ReadFile(path); err == nil && !strings.HasPrefix(string(old), "# Nethera settings bridge") {
			return errors.New("foreign bridge sysctl file")
		}
		if value == "" {
			err := os.Remove(path)
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		valid := false
		for _, v4 := range []string{"0", "1"} {
			for _, v6 := range []string{"0", "1"} {
				valid = valid || value == settingsBridgeSysctlConfig(v4, v6)
			}
		}
		if !valid {
			return errors.New("invalid bridge sysctl plan")
		}
		if err := os.MkdirAll("/etc/sysctl.d", 0755); err != nil {
			return err
		}
		return os.WriteFile(path, []byte(value), 0600)
	}

	if (path != "/proc/sys/net/bridge/bridge-nf-call-iptables" && path != "/proc/sys/net/bridge/bridge-nf-call-ip6tables") || (value != "0" && value != "1") {
		return errors.New("invalid settings runtime option")
	}
	return os.WriteFile(path, []byte(value+"\n"), 0600)
}
