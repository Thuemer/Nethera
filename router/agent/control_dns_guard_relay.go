package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

var dnsGuardMu sync.Mutex
var guardRelayRefresh = map[string]time.Time{}

// Resolve via a router-originated connection, not the local filtering resolver.
// This does not alter client DNS settings or forward client requests elsewhere.
func lookupGuardRelay(ctx context.Context, host string) ([]net.IP, error) {
	var last error
	for _, address := range []string{"1.1.1.1:53", "9.9.9.9:53"} {
		resolver := &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 2 * time.Second}).DialContext(ctx, network, address)
		}}
		ips, err := resolver.LookupIP(ctx, "ip", host)
		if err == nil && len(ips) > 0 {
			return ips, nil
		}
		last = err
	}
	return nil, fmt.Errorf("resolve Private Relay endpoint: %v", last)
}

// Caller holds dnsGuardMu. Changes only our own endpoint sets, preserving every
// other DNS/time set and queue. Timeouts avoid retaining obsolete destinations.
func refreshGuardRelays(src Sources, force bool) error {
	if src.ResolveDNS == nil {
		return nil
	} // deterministic offline unit sources
	if !force && src.Now().Before(guardRelayRefresh[src.NftDir].Add(time.Minute)) {
		populated := false
		for _, name := range []string{"nethera_dns_relay4", "nethera_dns_relay6"} {
			raw, err := src.Run("nft", "-j", "list", "set", "inet", "fw4", name)
			var data struct {
				Nftables []struct {
					Set struct {
						Elem []json.RawMessage `json:"elem"`
					} `json:"set"`
				} `json:"nftables"`
			}
			if err == nil && json.Unmarshal(raw, &data) == nil {
				for _, item := range data.Nftables {
					populated = populated || len(item.Set.Elem) > 0
				}
			}
		}
		if populated {
			return nil
		}
	}
	sets := map[int]map[string]int{4: {}, 6: {}}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	for _, host := range []string{"mask.icloud.com", "mask-h2.icloud.com"} {
		ips, err := src.ResolveDNS(ctx, host)
		if err != nil {
			return err
		}
		for _, ip := range ips {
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
	count := len(sets[4]) + len(sets[6])
	if count == 0 || count > 256 {
		return fmt.Errorf("unexpected Private Relay address count %d", count)
	}
	// Retain previously resolved destinations until their original timeout: a
	// client's cached relay address must not become usable when DNS rotates.
	for _, family := range []int{4, 6} {
		raw, e := src.Run("nft", "-j", "list", "set", "inet", "fw4", fmt.Sprintf("nethera_dns_relay%d", family))
		if e != nil {
			return fmt.Errorf("read relay history: %w", e)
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
					if ip == nil || !ip.IsGlobalUnicast() || ip.IsPrivate() || ttl <= 0 {
						continue
					}
					if (ip.To4() != nil) != (family == 4) {
						continue
					}
					if ttl > 600 {
						ttl = 600
					}
					if _, renewed := sets[family][ip.String()]; !renewed {
						sets[family][ip.String()] = ttl
					}
				}
			}
		}
		if len(sets[family]) > 512 {
			return fmt.Errorf("too many cached relay addresses")
		}
	}
	var batch strings.Builder
	for _, family := range []int{4, 6} {
		fmt.Fprintf(&batch, "flush set inet fw4 nethera_dns_relay%d\n", family)
		entries := []string{}
		for ip, ttl := range sets[family] {
			entries = append(entries, fmt.Sprintf("%s timeout %ds", ip, ttl))
		}
		sort.Strings(entries)
		if len(entries) > 0 {
			fmt.Fprintf(&batch, "add element inet fw4 nethera_dns_relay%d { %s }\n", family, strings.Join(entries, ", "))
		}
	}
	// The command runner accepts argv, so use a private temporary batch file,
	// never shell interpolation of addresses or paths.
	file, err := os.CreateTemp("", ".nethera-dns-relay-*.nft")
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
		return fmt.Errorf("refresh Private Relay sets: %w", err)
	}
	guardRelayRefresh[src.NftDir] = src.Now()
	return nil
}

func runGuardRelayRefresh(ctx context.Context, src Sources) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		dnsGuardMu.Lock()
		// DNS application owns activation/removal; this loop only refreshes live sets.
		if data, err := os.ReadFile(filepath.Join(src.NftDir, guardNFTFile)); err == nil && len(data) > 0 {
			if err := refreshGuardRelays(src, false); err != nil {
				log.Printf("DNS guard relay refresh: %v", err)
			}
		}
		dnsGuardMu.Unlock()
	}
}
