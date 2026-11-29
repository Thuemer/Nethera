package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	mqtt "github.com/eclipse/paho.mqtt.golang"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

type settingsSaved struct {
	Forgotten       map[string]int64    `json:"forgotten,omitempty"`
	Reconnected     []string            `json:"reconnected,omitempty"`
	AppliedRevision string              `json:"appliedRevision,omitempty"`
	Version         int64               `json:"version"`
	RequestID       string              `json:"requestId"`
	Digest          string              `json:"digest"`
	State           string              `json:"state"`
	Error           string              `json:"error,omitempty"`
	Session         string              `json:"session,omitempty"`
	PendingUntil    int64               `json:"pendingUntil,omitempty"`
	Plan            *settingsPlan       `json:"plan,omitempty"`
	Maintenance     settingsMaintenance `json:"maintenance"`
}
type settingsWorker struct {
	fatal bool
	rpc   settingsRPC
	path  string
	saved settingsSaved
	now   func() time.Time
}

func newSettingsWorker(rpc settingsRPC, path string) *settingsWorker {
	w := &settingsWorker{rpc: rpc, path: path, now: time.Now}
	if raw, err := os.ReadFile(path); err == nil {
		if json.Unmarshal(raw, &w.saved) != nil {
			w.saved.State = "error"
			w.saved.Error = "invalid settings recovery journal"
			w.fatal = true
		}
	}
	if w.saved.Maintenance.State == "running" {
		w.saved.Maintenance.State = "interrupted"
		w.saved.Maintenance.Error = "router restarted during firmware maintenance; check installed firmware"
		_ = w.persist()
	}
	return w
}
func (w *settingsWorker) persist() error {
	if err := os.MkdirAll(filepath.Dir(w.path), 0700); err != nil {
		return err
	}
	data, _ := json.Marshal(w.saved)
	tmp := w.path + ".new"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if err = f.Chmod(0600); err != nil {
		f.Close()
		return err
	}
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = os.Rename(tmp, w.path); err != nil {
		return err
	}
	dir, err := os.Open(filepath.Dir(w.path))
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}
func (w *settingsWorker) report() settingsReport {
	w.expire()
	w.checkReconnections()
	s, err := discoverSettings(w.rpc)
	state := w.saved.State
	if state == "applied" && w.saved.AppliedRevision != "" && w.saved.AppliedRevision != s.Revision {
		state = "ready"
	}
	if state == "" {
		state = "ready"
	}
	report := settingsReport{ReconnectedDevices: w.saved.Reconnected, V: 1, TS: w.now().Unix(), Version: w.saved.Version, RequestID: w.saved.RequestID, State: state, Revision: s.Revision, Values: s.Values, Capabilities: s.Caps, PendingUntil: w.saved.PendingUntil, Error: w.saved.Error, Maintenance: w.saved.Maintenance}
	if err != nil {
		report.State = "error"
		report.Error = err.Error()
	}
	return report
}
func (w *settingsWorker) expire() {
	if w.saved.Plan != nil && w.saved.PendingUntil <= w.now().Unix() {
		_ = w.rollback()
	}
}
func (w *settingsWorker) rollback() error {
	if w.saved.Plan == nil {
		return errors.New("no pending settings")
	}
	if _, err := w.rpc.Call("uci", "rollback", map[string]any{"ubus_rpc_session": w.saved.Session}); err != nil {
		// rpcd's watchdog does not survive a reboot. Restore only options which
		// still equal our candidate; independent changes made later are preserved.
		s, readErr := discoverSettings(w.rpc)
		if readErr != nil {
			return readErr
		}
		undo := settingsPlan{}
		for _, edit := range w.saved.Plan.Edits {
			sec := settingsSection(s.Packages[edit.Package], edit.Section)
			if edit.Option == "" {
				if sec != nil && settingsOwned(s, edit.Package, edit.Section, settingsText(edit.After)) {
					undo.Edits = append(undo.Edits, edit)
				}
				continue
			}
			if settingsHash(sec[edit.Option]) == settingsHash(edit.After) {
				undo.Edits = append(undo.Edits, edit)
			}
		}
		if len(undo.Edits) > 0 {
			sid, err := settingsSession(w.rpc)
			if err != nil {
				return err
			}
			defer w.rpc.Call("session", "destroy", map[string]any{"ubus_rpc_session": sid})
			if err = w.rpc.Stage(sid, undo.operations(true)); err != nil {
				return err
			}
			if _, err = w.rpc.Call("uci", "apply", map[string]any{"ubus_rpc_session": sid, "rollback": true, "timeout": 30}); err != nil {
				return err
			}
			if _, err = w.rpc.Call("uci", "confirm", map[string]any{"ubus_rpc_session": sid}); err != nil {
				return err
			}
		}
	}
	for _, e := range w.saved.Plan.Runtime {
		if current, err := w.rpc.ReadFile(e.Path); err == nil && strings.TrimSpace(string(current)) == e.After {
			if err = w.rpc.WriteRuntime(e.Path, e.Before); err != nil {
				return err
			}
		}
	}
	_, _ = w.rpc.Call("session", "destroy", map[string]any{"ubus_rpc_session": w.saved.Session})
	w.saved.Plan = nil
	w.saved.Session = ""
	w.saved.PendingUntil = 0
	_, _ = w.rpc.Call("service", "signal", map[string]any{"name": "nethera-priority", "signal": int(syscall.SIGUSR1)})
	w.saved.State = "rolledBack"
	w.saved.Error = ""
	return w.persist()
}
func (w *settingsWorker) handle(data []byte, retained bool) error {
	if w.fatal {
		return errors.New("settings recovery journal requires repair before further changes")
	}
	if retained {
		return errors.New("retained settings commands are never applied")
	}
	c, err := parseSettings(data, w.now())
	if err != nil {
		return err
	}
	w.expire()
	digest := settingsHash(c)
	if c.Version == w.saved.Version && c.RequestID == w.saved.RequestID && digest == w.saved.Digest {
		return nil
	}
	if c.Version <= w.saved.Version {
		return errors.New("stale or conflicting settings command")
	}
	reject := func(err error) error {
		w.saved.Version = c.Version
		w.saved.RequestID = c.RequestID
		w.saved.Digest = digest
		w.saved.Error = err.Error()
		if w.saved.Plan == nil {
			w.saved.State = "rejected"
		} else {
			w.saved.State = "pendingConfirmation"
		}
		if e := w.persist(); e != nil {
			return errors.New("cannot persist settings rejection")
		}
		return err
	}
	s, err := discoverSettings(w.rpc)
	if err != nil {
		return reject(err)
	}
	if c.BaseRevision != s.Revision {
		return reject(errors.New("router settings changed; refresh before applying"))
	}
	if w.saved.Maintenance.State == "running" {
		return reject(errors.New("firmware maintenance is running"))
	}
	if c.Action == "apply" && w.saved.Plan != nil {
		return reject(errors.New("confirm or roll back the previous settings first"))
	}
	if (c.Action == "confirm" || c.Action == "rollback") && w.saved.Plan == nil {
		return reject(errors.New("no pending settings"))
	}
	// Persist the replay barrier before any system side effect, without secrets.
	w.saved.Version = c.Version
	w.saved.RequestID = c.RequestID
	w.saved.Digest = digest
	w.saved.Error = ""
	if err = w.persist(); err != nil {
		return errors.New("cannot persist settings replay barrier")
	}
	switch c.Action {
	case "refresh":
		return nil
	case "rollback":
		return w.rollback()
	case "confirm":
		if err := verifySettings(w.rpc, s, *w.saved.Plan); err != nil {
			return err
		}
		w.saved.AppliedRevision = s.Revision
		if _, err = w.rpc.Call("uci", "confirm", map[string]any{"ubus_rpc_session": w.saved.Session}); err != nil {
			return errors.New("confirmation expired; settings must be restored")
		}
		_, _ = w.rpc.Call("session", "destroy", map[string]any{"ubus_rpc_session": w.saved.Session})
		w.saved.Plan = nil
		w.saved.Session = ""
		w.saved.PendingUntil = 0
		w.saved.State = "applied"
		return w.persist()
	}
	if c.Changes.ForgetDevice != nil {
		err := w.forgetDevice(*c.Changes.ForgetDevice)
		if err != nil {
			w.saved.State = "rejected"
			w.saved.Error = err.Error()
			_ = w.persist()
		}
		return err
	}
	plan, err := buildSettingsPlan(s, c.Changes)
	if err != nil {
		w.saved.State = "rejected"
		w.saved.Error = err.Error()
		_ = w.persist()
		return err
	}
	if len(plan.Edits) == 0 && len(plan.Runtime) == 0 {
		w.saved.State = "applied"
		return w.persist()
	}
	sid, err := settingsSession(w.rpc)
	if err != nil {
		return err
	}
	w.saved.Session = sid
	w.saved.Plan = &plan
	w.saved.PendingUntil = w.now().Unix() + settingsRollbackSeconds
	w.saved.State = "pendingConfirmation"
	if err = w.persist(); err != nil {
		return errors.New("cannot persist settings recovery journal")
	}
	if err = w.rpc.Stage(sid, plan.operations(false)); err != nil {
		_, _ = w.rpc.Call("session", "destroy", map[string]any{"ubus_rpc_session": sid})
		w.saved.Session = ""
		w.saved.Plan = nil
		w.saved.PendingUntil = 0
		w.saved.State = "rejected"
		w.saved.Error = err.Error()
		_ = w.persist()
		return err
	}
	for _, e := range plan.Runtime {
		if err = w.rpc.WriteRuntime(e.Path, e.After); err != nil {
			return errors.New("cannot prepare bridge netfilter; rollback remains armed")
		}
	}
	if _, err = w.rpc.Call("uci", "apply", map[string]any{"ubus_rpc_session": sid, "rollback": true, "timeout": settingsRollbackSeconds}); err != nil {
		w.saved.State = "pendingConfirmation"
		w.saved.Error = "settings apply failed; recovery remains armed"
		_ = w.persist()
		return err
	}
	if c.Changes.Mode != nil {
		_, _ = w.rpc.Call("service", "signal", map[string]any{"name": "nethera-priority", "signal": int(syscall.SIGUSR1)})
	}
	return nil
}

// Firmware upgrades are explicitly opt-in, once per local day at 04:00, and
// delegated to OpenWrt's attended upgrader without bypassing its safety checks.
func (w *settingsWorker) maintenance(run func() error) {
	s, err := discoverSettings(w.rpc)
	if err != nil || !s.Values.Updates || !s.Caps.Updates || w.saved.Plan != nil {
		return
	}
	now := w.now()
	loc, err := time.LoadLocation(s.Values.Timezone)
	if err != nil {
		return
	}
	local := now.In(loc)
	day := local.Format("2006-01-02")
	if now.Year() < 2026 || local.Hour() != 4 || w.saved.Maintenance.Day == day {
		return
	}
	// NTP daemon must report synchronization, not merely a plausible RTC date.
	if !w.rpc.Exists("/var/run/nethera-ntp-synced") && !w.rpc.Exists("/var/state/dnsmasqsec") {
		return
	}
	w.saved.Maintenance = settingsMaintenance{State: "running", Day: day, CheckedAt: now.Unix()}
	if w.persist() != nil {
		return
	}
	err = run()
	w.saved.Maintenance.State = "checked"
	if err != nil {
		w.saved.Maintenance.State = "failed"
		w.saved.Maintenance.Error = "attended firmware upgrade failed; existing firmware retained"
	}
	_ = w.persist()
}
func runSettings(ctx context.Context, cfg Config) error {
	rpc := settingsSystemRPC{}
	// This private package has no defaults which modify existing network state.
	if !rpc.Exists("/etc/config/nethera_settings") {
		f, err := os.OpenFile("/etc/config/nethera_settings", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil && !os.IsExist(err) {
			return err
		}
		if f != nil {
			f.Close()
		}
	}
	w := newSettingsWorker(rpc, settingsStateFile)
	// A worker restart cannot safely confirm an earlier browser's transaction.
	if w.saved.Plan != nil {
		if err := w.rollback(); err != nil {
			return err
		}
	}
	if snapshot, err := discoverSettings(rpc); err == nil && snapshot.Values.Mode == "BRIDGE" {
		for _, name := range []string{"bridge-nf-call-iptables", "bridge-nf-call-ip6tables"} {
			if err = rpc.WriteRuntime("/proc/sys/net/bridge/"+name, "1"); err != nil {
				return err
			}
		}
	}
	messages := make(chan struct {
		data     []byte
		retained bool
	}, 8)
	options := mqtt.NewClientOptions().AddBroker(cfg.BrokerURL()).SetClientID(fmt.Sprintf("nethera-settings-%d", cfg.RouterID)).SetUsername(cfg.Username).SetPassword(cfg.Password).SetAutoReconnect(true).SetConnectRetry(true).SetConnectRetryInterval(10 * time.Second).SetKeepAlive(30 * time.Second).SetConnectTimeout(15 * time.Second).SetWriteTimeout(10 * time.Second).SetCleanSession(true)
	if cfg.Transport == TransportWSS {
		tls, err := newTLSConfig(cfg.TLSCA)
		if err != nil {
			return err
		}
		options.SetTLSConfig(tls)
	}
	ready := make(chan struct{}, 1)
	options.SetOnConnectHandler(func(client mqtt.Client) {
		token := client.Subscribe(cfg.Topic("config/settings"), 1, func(_ mqtt.Client, m mqtt.Message) {
			select {
			case messages <- struct {
				data     []byte
				retained bool
			}{append([]byte(nil), m.Payload()...), m.Retained()}:
			default:
			}
		})
		if token.WaitTimeout(10*time.Second) && token.Error() == nil {
			select {
			case ready <- struct{}{}:
			default:
			}
		}
	})
	client := mqtt.NewClient(options)
	client.Connect()
	defer client.Disconnect(250)
	publish := func() {
		report := w.report()
		data, _ := json.Marshal(report)
		if client.IsConnectionOpen() {
			client.Publish(cfg.Topic("telemetry/settings"), 1, true, data).WaitTimeout(5 * time.Second)
		}
	}
	tick := time.NewTicker(10 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ready:
			publish()
		case message := <-messages:
			if err := w.handle(message.data, message.retained); err != nil { // Never log raw commands or credentials.
				if !strings.Contains(err.Error(), "stale") {
					w.saved.Error = err.Error()
				}
			}
			publish()
		case <-tick.C:
			publish()
			w.maintenance(func() error { publish(); cmd := exec.CommandContext(ctx, "owut", "upgrade"); return cmd.Run() })
		}
	}
}
