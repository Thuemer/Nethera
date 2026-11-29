package main

import (
	"context"
	"errors"
	"net"
	"os"
	"strings"
	"testing"
	"time"
)

func TestDNSGuardWebSeedsWithoutClientDNSAndRemovesOldDomains(t *testing.T) {
	dnsGuardMu.Lock()
	defer dnsGuardMu.Unlock()
	src, _ := controlSources(t, true)
	now := src.Now()
	src.Now = func() time.Time { return now }
	currentIP := "203.0.113.10"
	src.ResolveDNS = func(_ context.Context, host string) ([]net.IP, error) {
		if strings.HasPrefix(host, "www.") {
			return nil, &net.DNSError{Name: host, IsNotFound: true}
		}
		return []net.IP{net.ParseIP(currentIP), net.ParseIP("2001:db8::10"), net.ParseIP("192.168.1.1")}, nil
	}
	batches := []string{}
	src.Run = func(name string, args ...string) ([]byte, error) {
		if name == "nft" && args[0] == "-f" {
			data, err := os.ReadFile(args[1])
			batches = append(batches, string(data))
			return nil, err
		}
		return []byte(`{"nftables":[{"set":{"elem":[{"elem":{"val":"203.0.113.10","expires":120}}]}}]}`), nil
	}
	c := dnsControl{Network: []string{"blocked.example"}, Devices: map[string][]string{"02:00:00:00:00:01": {"child.example"}}}
	if err := refreshGuardWeb(src, c, false); err != nil {
		t.Fatal(err)
	}
	if len(batches) != 1 {
		t.Fatal("missing initial website seeds")
	}
	for _, text := range []string{"nethera_web_network_4", "nethera_web_network_6", "nethera_web_020000000001_4", "203.0.113.10 timeout 600s", "2001:db8::10 timeout 600s"} {
		if !strings.Contains(batches[0], text) {
			t.Fatalf("missing %s: %s", text, batches[0])
		}
	}
	if strings.Contains(batches[0], "192.168.1.1") || strings.Contains(batches[0], "flush ruleset") {
		t.Fatal("unsafe seed batch")
	}
	if err := refreshGuardWeb(src, c, false); err != nil {
		t.Fatal(err)
	}
	if len(batches) != 1 {
		t.Fatal("unchanged websites refreshed too soon")
	}
	currentIP = "203.0.113.11"
	now = now.Add(61 * time.Second)
	if err := refreshGuardWeb(src, c, false); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(batches[1], "203.0.113.10 timeout 120s") || !strings.Contains(batches[1], "203.0.113.11 timeout 600s") {
		t.Fatal("DNS rotation lost cached or new address")
	}
	c.Network = []string{"other.example"}
	if err := refreshGuardWeb(src, c, false); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(batches[2], "203.0.113.10") {
		t.Fatal("removed domain remained blocked through stale history")
	}
	nft := guardNFTConfig(c, "br-lan")
	if !strings.Contains(nft, `iifname "br-lan" ip daddr @nethera_web_network_4 counter reject`) || !strings.Contains(nft, `iifname "br-lan" ether saddr 02:00:00:00:00:01 ip6 daddr @nethera_web_020000000001_6 counter reject`) {
		t.Fatal("lost website scope")
	}
	if strings.Contains(guardNFTConfig(dnsControl{Adblock: true}, "br-lan"), "nethera_web_enforce") {
		t.Fatal("invented explicit website targets for adblock-only state")
	}
}

func TestDNSGuardWebResolutionFailurePreservesExistingSets(t *testing.T) {
	dnsGuardMu.Lock()
	defer dnsGuardMu.Unlock()
	src, commands := controlSources(t, true)
	src.ResolveDNS = func(context.Context, string) ([]net.IP, error) { return nil, errors.New("upstream unavailable") }
	if err := refreshGuardWeb(src, dnsControl{Network: []string{"blocked.example"}}, true); err == nil {
		t.Fatal("resolution failure acknowledged")
	}
	if len(*commands) != 0 {
		t.Fatalf("failure modified sets: %v", *commands)
	}
}
