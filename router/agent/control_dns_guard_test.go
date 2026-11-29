package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDNSGuardScopeAndLifecycle(t *testing.T) {
	for _, c := range []dnsControl{{Network: []string{"blocked.example"}}, {Adblock: true}, {Devices: map[string][]string{"02:00:00:00:00:01": {"blocked.example"}}}} {
		src, commands := controlSources(t, true)
		nft := guardNFTConfig(c, "br-test")
		for _, want := range []string{`iifname "br-test"`, "th dport 53 counter redirect to :53", "th dport 853 counter reject", "ip daddr @nethera_dns_guard4", "ip6 daddr @nethera_dns_guard6"} {
			if !strings.Contains(nft, want) {
				t.Fatalf("missing %q", want)
			}
		}
		if len(c.Devices) > 0 && !strings.Contains(nft, "ether saddr 02:00:00:00:00:01") {
			t.Fatal("lost per-device scope")
		}
		if len(c.Devices) == 0 && strings.Contains(nft, "ether saddr") {
			t.Fatal("network filter narrowed to one device")
		}
		for _, d := range guardCanaries {
			if !strings.Contains(guardDNSConfig(c), "local=/"+d+"/") {
				t.Fatal("missing all-type canary", d)
			}
		}
		if err := applyDNSGuard(src, c); err != nil {
			t.Fatal(err)
		}
		if !ran(*commands, "fw4 check") || !ran(*commands, "fw4 reload") {
			t.Fatal("missing check/reload")
		}
		*commands = nil
		if err := applyDNSGuard(src, c); err != nil {
			t.Fatal(err)
		}
		if ran(*commands, "fw4 reload") || ran(*commands, "/etc/init.d/dnsmasq restart") {
			t.Fatalf("unchanged rules triggered activation: %v", *commands)
		}
		if err := applyDNSGuard(src, dnsControl{}); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(src.NftDir, guardNFTFile)); !os.IsNotExist(err) {
			t.Fatal("guard firewall not removed")
		}
		dir, _ := dnsmasqDir(src.DnsmasqDirGlob)
		if _, err := os.Stat(filepath.Join(dir, guardDNSFile)); !os.IsNotExist(err) {
			t.Fatal("guard DNS not removed")
		}
	}
	if guardDNSConfig(dnsControl{}) != "" || guardNFTConfig(dnsControl{}, "br-lan") != "" {
		t.Fatal("inactive guard generated rules")
	}
}

func TestDNSGuardRestoresBothIncludesOnFailure(t *testing.T) {
	for _, failure := range []string{"dnsmasq --test", "fw4 check", "fw4 reload", "/etc/init.d/dnsmasq restart"} {
		t.Run(failure, func(t *testing.T) {
			src, _ := controlSources(t, true)
			c := dnsControl{Network: []string{"blocked.example"}}
			if err := applyDNSGuard(src, c); err != nil {
				t.Fatal(err)
			}
			dir, _ := dnsmasqDir(src.DnsmasqDirGlob)
			paths := []string{filepath.Join(dir, guardDNSFile), filepath.Join(src.NftDir, guardNFTFile)}
			before := map[string]string{}
			for _, path := range paths {
				data, _ := os.ReadFile(path)
				before[path] = string(data)
			}
			run := src.Run
			src.Run = func(name string, args ...string) ([]byte, error) {
				if strings.HasPrefix(strings.Join(append([]string{name}, args...), " "), failure) {
					return nil, errors.New("injected failure")
				}
				return run(name, args...)
			}
			// Change scope so the candidate differs from the previous valid rules.
			next := dnsControl{Devices: map[string][]string{"02:00:00:00:00:01": {"blocked.example"}}}
			if failure == "/etc/init.d/dnsmasq restart" {
				next = dnsControl{}
			}
			err := applyDNSGuard(src, next)
			if err == nil {
				t.Fatal("failure acknowledged as applied")
			}
			for _, path := range paths {
				data, _ := os.ReadFile(path)
				if string(data) != before[path] {
					t.Fatal("failed to restore", path)
				}
			}
		})
	}
}

func TestDNSGuardRejectsUnsafeOrUnknownLAN(t *testing.T) {
	for _, raw := range []string{`{}`, `{"l3_device":"br-lan\nflush ruleset"}`, `not json`} {
		src, commands := controlSources(t, true)
		src.Run = func(string, ...string) ([]byte, error) { return []byte(raw), nil }
		if err := applyDNSGuard(src, dnsControl{Network: []string{"blocked.example"}}); err == nil {
			t.Fatal("accepted unsafe LAN", raw)
		}
		if len(*commands) != 0 {
			t.Fatal("commands after bad discovery")
		}
	}
}

func TestDNSGuardNewAgentDoesNotAcknowledgeFailure(t *testing.T) {
	src, _ := controlSources(t, true)
	run := src.Run
	src.Run = func(name string, args ...string) ([]byte, error) {
		if fmt.Sprint(name, " ", strings.Join(args, " ")) == "fw4 check" {
			return nil, errors.New("invalid firewall")
		}
		return run(name, args...)
	}
	result := applyDNSControl(src, dnsControl{Version: 9, Network: []string{"blocked.example"}})
	if result.Applied || !strings.Contains(result.Error, "DNS enforcement") {
		t.Fatalf("false success: %+v", result)
	}
}

func TestDNSGuardRelaySetsAreScopedAndRefreshAfterFirewallReload(t *testing.T) {
	src, _ := controlSources(t, true)
	resolves, updates, populated := 0, 0, false
	now := src.Now()
	src.Now = func() time.Time { return now }
	expectCached := false
	src.ResolveDNS = func(context.Context, string) ([]net.IP, error) {
		resolves++
		return []net.IP{net.ParseIP("172.224.51.7"), net.ParseIP("2a01:b740:a00:ec::1"), net.ParseIP("192.168.1.1")}, nil
	}
	run := src.Run
	src.Run = func(name string, args ...string) ([]byte, error) {
		if name == "nft" && len(args) > 1 && args[0] == "-f" {
			data, err := os.ReadFile(args[1])
			if err != nil {
				return nil, err
			}
			if !strings.Contains(string(data), "flush set inet fw4 nethera_dns_relay4") || strings.Contains(string(data), "192.168.1.1") || strings.Contains(string(data), "flush ruleset") {
				t.Fatalf("unsafe relay update: %s", data)
			}
			if expectCached && !strings.Contains(string(data), "172.224.51.8 timeout 120s") {
				t.Fatalf("lost cached relay destination: %s", data)
			}
			updates++
			populated = true
			return nil, nil
		}
		if name == "nft" && len(args) > 0 && args[0] == "-j" {
			if populated {
				return []byte(`{"nftables":[{"set":{"elem":[{"elem":{"val":"172.224.51.8","expires":120}}]}}]}`), nil
			}
			return []byte(`{"nftables":[{"set":{}}]}`), nil
		}
		return run(name, args...)
	}
	c := dnsControl{Adblock: true}
	if err := applyDNSGuard(src, c); err != nil {
		t.Fatal(err)
	}
	if updates != 1 || resolves != 2 {
		t.Fatalf("missing relay seeds: %d %d", updates, resolves)
	}
	if err := applyDNSGuard(src, c); err != nil {
		t.Fatal(err)
	}
	if updates != 1 {
		t.Fatal("unchanged sets reloaded")
	}
	now = now.Add(61 * time.Second)
	expectCached = true
	if err := applyDNSGuard(src, c); err != nil {
		t.Fatal(err)
	}
	if updates != 2 {
		t.Fatal("relay rotation was not refreshed")
	}
	expectCached = false
	populated = false // another fw4 reload cleared runtime elements
	if err := applyDNSGuard(src, c); err != nil {
		t.Fatal(err)
	}
	if updates != 3 {
		t.Fatal("empty relay sets were not recovered")
	}
}

func TestDNSGuardAlsoCoversOwnedGuestBridge(t *testing.T) {
	c := dnsControl{Network: []string{"blocked.example"}}
	rules := guardNFTConfig(c, "br-lan", "br-nethera-g")
	for _, want := range []string{`iifname "br-nethera-g" meta l4proto { tcp, udp } th dport 53`, `iifname "br-nethera-g" ip daddr @nethera_web_network_4`} {
		if !strings.Contains(rules, want) {
			t.Fatal(want)
		}
	}
}
