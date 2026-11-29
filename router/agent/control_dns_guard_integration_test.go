package main

import (
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

func TestDNSGuardExportFixtures(t *testing.T) {
	dir := os.Getenv("NETHERA_DNS_EXPORT")
	if dir == "" {
		t.Skip("fixture export is opt-in")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	network := dnsControl{Network: []string{"blocked.example"}}
	device := dnsControl{Devices: map[string][]string{"02:00:00:00:00:01": {"blocked.example"}}}
	names := map[string]map[int]string{}
	for mode, c := range map[string]dnsControl{"network": network, "device": device} {
		target := guardWebTargets(c)[0]
		names[mode] = map[int]string{4: target.set(4), 6: target.set(6)}
	}
	encoded, _ := json.Marshal(names)
	if err := os.WriteFile(filepath.Join(dir, "web-sets.json"), encoded, 0600); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{"network.nft": guardNFTConfig(network, "br-lan"), "device.nft": guardNFTConfig(device, "br-lan"), "dns.conf": guardDNSConfig(network) + dnsmasqConfig(network)} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDNSGuardRealResolverAllQueryTypes(t *testing.T) {
	if os.Getenv("NETHERA_DNS_INTEGRATION") != "1" {
		t.Skip("real resolver test is opt-in")
	}
	bin, err := exec.LookPath("dnsmasq")
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.LocalAddr().String()
	_, port, _ := net.SplitHostPort(address)
	listener.Close()
	config := filepath.Join(t.TempDir(), "guard.conf")
	c := dnsControl{Network: []string{"blocked.example"}}
	if err := os.WriteFile(config, []byte(guardDNSConfig(c)+dnsmasqConfig(c)+"address=/allowed.example/192.0.2.10\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "--no-daemon", "--no-hosts", "--no-resolv", "--bind-interfaces", "--listen-address=127.0.0.1", "--port="+port, "--conf-file="+config, "--pid-file=")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	query := func(domain string, typ dnsmessage.Type) (dnsmessage.Message, error) {
		msg := dnsmessage.Message{Header: dnsmessage.Header{ID: 9, RecursionDesired: true}, Questions: []dnsmessage.Question{{Name: dnsmessage.MustNewName(domain + "."), Type: typ, Class: dnsmessage.ClassINET}}}
		data, _ := msg.Pack()
		conn, e := net.DialTimeout("udp", address, time.Second)
		if e != nil {
			return dnsmessage.Message{}, e
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(time.Second))
		if _, e = conn.Write(data); e != nil {
			return dnsmessage.Message{}, e
		}
		buf := make([]byte, 4096)
		n, e := conn.Read(buf)
		if e != nil {
			return dnsmessage.Message{}, e
		}
		var answer dnsmessage.Message
		e = answer.Unpack(buf[:n])
		return answer, e
	}
	for tries := 0; tries < 20; tries++ {
		if _, err = query("allowed.example", dnsmessage.TypeA); err == nil {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	for _, domain := range append(append(append([]string{}, guardCanaries...), guardResolvers...), "blocked.example", "sub.blocked.example") {
		for _, typ := range []dnsmessage.Type{dnsmessage.TypeA, dnsmessage.TypeAAAA, dnsmessage.Type(65)} {
			answer, err := query(domain, typ)
			if err != nil {
				t.Fatal(err)
			}
			if answer.RCode != dnsmessage.RCodeNameError {
				t.Fatalf("%s type %d returned %v, answers=%v", domain, typ, answer.RCode, answer.Answers)
			}
		}
	}
	answer, err := query("allowed.example", dnsmessage.TypeA)
	if err != nil || answer.RCode != dnsmessage.RCodeSuccess || len(answer.Answers) != 1 {
		t.Fatalf("allowed website failed: %+v %v", answer, err)
	}
}
