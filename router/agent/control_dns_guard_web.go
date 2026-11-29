package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

type guardWebTarget struct {
	name, mac string
	domains   []string
}

func (t guardWebTarget) set(family int) string {
	return fmt.Sprintf("nethera_web_%s_%d", t.name, family)
}
func guardWebTargets(c dnsControl) []guardWebTarget {
	targets := []guardWebTarget{}
	if len(c.Network) > 0 {
		targets = append(targets, guardWebTarget{name: "network", domains: c.Network})
	}
	for _, mac := range sortedMACs(c.Devices) {
		targets = append(targets, guardWebTarget{name: strings.ReplaceAll(mac, ":", ""), mac: mac, domains: c.Devices[mac]})
	}
	return targets
}
func appendGuardWebRules(b *strings.Builder, c dnsControl, lan string, additional ...string) {
	targets := guardWebTargets(c)
	if len(targets) == 0 {
		return
	}
	for _, target := range targets {
		fmt.Fprintf(b, "set %s { type ipv4_addr; flags timeout; timeout 10m; }\n", target.set(4))
		fmt.Fprintf(b, "set %s { type ipv6_addr; flags timeout; timeout 10m; }\n", target.set(6))
	}
	b.WriteString("chain nethera_web_enforce {\n type filter hook forward priority filter - 11; policy accept;\n")
	for _, target := range targets {
		for _, lan := range append([]string{lan}, additional...) {
			scope := fmt.Sprintf("iifname %q", lan)
			if target.mac != "" {
				scope += " ether saddr " + target.mac
			}
			fmt.Fprintf(b, " %s ip daddr @%s counter reject\n", scope, target.set(4))
			fmt.Fprintf(b, " %s ip6 daddr @%s counter reject\n", scope, target.set(6))
		}
	}
	b.WriteString("}\n")
}

type guardWebStamp struct {
	key   string
	epoch int64
	at    time.Time
}

var guardWebRefresh = map[string]guardWebStamp{}
var guardRelayEpoch = map[string]int64{}

// Caller holds dnsGuardMu. Proactive address resolution covers clients which
// bypass router DNS (Safari private ODoH) or already cached a website address.
func refreshGuardWeb(src Sources, c dnsControl, force bool) error {
	if src.ResolveDNS == nil {
		return nil
	}
	targets := guardWebTargets(c)
	if len(targets) == 0 {
		return nil
	}
	encoded, _ := json.Marshal(targetsKey(c))
	key := string(encoded)
	previous := guardWebRefresh[src.NftDir]
	if !force && previous.key == key && previous.epoch == guardRelayEpoch[src.NftDir] && src.Now().Before(previous.at.Add(time.Minute)) {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	jobs := map[string]bool{}
	for _, target := range targets {
		for _, domain := range target.domains {
			jobs[domain] = true
			if !strings.HasPrefix(domain, "www.") {
				jobs["www."+domain] = true
			}
		}
	}
	type answer struct {
		host string
		ips  []net.IP
		err  error
	}
	queue := make(chan string, len(jobs))
	answers := make(chan answer, len(jobs))
	for host := range jobs {
		queue <- host
	}
	close(queue)
	var workers sync.WaitGroup
	for i := 0; i < 4; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for host := range queue {
				ips, err := src.ResolveDNS(ctx, host)
				answers <- answer{host, ips, err}
			}
		}()
	}
	workers.Wait()
	close(answers)
	resolved := map[string][]net.IP{}
	for result := range answers {
		if result.err != nil {
			var dnsErr *net.DNSError
			if !errors.As(result.err, &dnsErr) || !dnsErr.IsNotFound {
				return fmt.Errorf("resolve website %s: %w", result.host, result.err)
			}
		}
		resolved[result.host] = result.ips
	}
	var batch strings.Builder
	for _, target := range targets {
		sets := map[int]map[string]int{4: {}, 6: {}}
		for _, domain := range target.domains {
			for _, host := range []string{domain, "www." + domain} {
				for _, ip := range resolved[host] {
					if !ip.IsGlobalUnicast() || ip.IsPrivate() {
						continue
					}
					family := 6
					if ip.To4() != nil {
						family = 4
					}
					sets[family][ip.String()] = 600
				}
			}
		}
		for _, family := range []int{4, 6} {
			name := target.set(family)
			if previous.key == key {
				if err := guardRetainSet(src, name, family, sets[family], 4096); err != nil {
					return err
				}
			}
			if len(sets[family]) > 4096 {
				return fmt.Errorf("too many website addresses in %s", name)
			}
			fmt.Fprintf(&batch, "flush set inet fw4 %s\n", name)
			entries := []string{}
			for ip, ttl := range sets[family] {
				entries = append(entries, fmt.Sprintf("%s timeout %ds", ip, ttl))
			}
			sort.Strings(entries)
			if len(entries) > 0 {
				fmt.Fprintf(&batch, "add element inet fw4 %s { %s }\n", name, strings.Join(entries, ", "))
			}
		}
	}
	file, err := os.CreateTemp("", ".nethera-web-addresses-*.nft")
	if err != nil {
		return err
	}
	path := file.Name()
	defer os.Remove(path)
	if _, err = file.WriteString(batch.String()); err != nil {
		file.Close()
		return err
	}
	if err = file.Close(); err != nil {
		return err
	}
	if _, err = src.Run("nft", "-f", path); err != nil {
		return fmt.Errorf("apply website address sets: %w", err)
	}
	guardWebRefresh[src.NftDir] = guardWebStamp{key, guardRelayEpoch[src.NftDir], src.Now()}
	return nil
}
func targetsKey(c dnsControl) any {
	return struct {
		Network []string
		Devices map[string][]string
	}{c.Network, c.Devices}
}

// Retain rotating destinations for their remaining TTL without extending stale
// addresses indefinitely or admitting private/router addresses into a web set.
func guardRetainSet(src Sources, name string, family int, addresses map[string]int, limit int) error {
	raw, err := src.Run("nft", "-j", "list", "set", "inet", "fw4", name)
	if err != nil {
		return fmt.Errorf("read address history: %w", err)
	}
	var previous struct {
		Nftables []struct {
			Set struct {
				Elem []struct {
					Elem struct {
						Val     string `json:"val"`
						Expires int    `json:"expires"`
					} `json:"elem"`
				} `json:"elem"`
			} `json:"set"`
		} `json:"nftables"`
	}
	if json.Unmarshal(raw, &previous) == nil {
		for _, item := range previous.Nftables {
			for _, entry := range item.Set.Elem {
				ip := net.ParseIP(entry.Elem.Val)
				ttl := entry.Elem.Expires
				if ip == nil || !ip.IsGlobalUnicast() || ip.IsPrivate() || ttl <= 0 || (ip.To4() != nil) != (family == 4) {
					continue
				}
				if ttl > 600 {
					ttl = 600
				}
				if _, renewed := addresses[ip.String()]; !renewed {
					addresses[ip.String()] = ttl
				}
			}
		}
	}
	if len(addresses) > limit {
		return fmt.Errorf("too many cached addresses in %s", name)
	}
	return nil
}
func refreshGuardRuntime(src Sources, c dnsControl, force bool) error {
	if err := refreshGuardRelays(src, force); err != nil {
		return err
	}
	return refreshGuardWeb(src, c, force)
}
