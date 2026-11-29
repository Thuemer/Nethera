package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func validTCPProbeArgs() []string {
	return []string{"fping", "-I", "wan", "--timestamp", "--loop", "--period", "300", "--interval", "100", "--timeout", "10000", "1.1.1.1", "9.9.9.9", "8.8.8.8"}
}
func TestTCPProbeArgumentsAreBoundedAndPublic(t *testing.T) {
	c, err := parseTCPProbeArgs(validTCPProbeArgs())
	if err != nil {
		t.Fatal(err)
	}
	if c.Timeout != time.Second || c.Period != 300*time.Millisecond || len(c.Hosts) != 3 {
		t.Fatal(c)
	}
	for _, bad := range []string{"192.168.1.1", "127.0.0.1", "224.0.0.1", "1.1.1.1;reboot", "--unknown"} {
		args := validTCPProbeArgs()
		args[len(args)-1] = bad
		if _, err := parseTCPProbeArgs(args); err == nil {
			t.Fatal("accepted", bad)
		}
	}
	args := validTCPProbeArgs()
	args[6] = "1"
	if _, err := parseTCPProbeArgs(args); err == nil {
		t.Fatal("unbounded probe frequency")
	}
	args = validTCPProbeArgs()
	args[len(args)-1] = args[len(args)-2]
	if _, err := parseTCPProbeArgs(args); err == nil {
		t.Fatal("duplicate reflector")
	}
}
func TestTCPProbeOutputMatchesParentParser(t *testing.T) {
	text := formatTCPProbe(time.Unix(1000, 123456000), "1.1.1.1", 7, 12500*time.Microsecond)
	fields := strings.FieldsFunc(text, func(r rune) bool { return r == ' ' || r == ',' || r == '\n' })
	if len(fields) != 12 || fields[0] != "[1000.123456]" || fields[1] != "1.1.1.1" || fields[3] != "[7]" || fields[4] != "0" || fields[6] != "12.500" {
		t.Fatal(fields)
	}
}
func TestFailedTCPConnectionsNeverProduceHealthySamples(t *testing.T) {
	c, _ := parseTCPProbeArgs(validTCPProbeArgs())
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	var out bytes.Buffer
	err := runTCPProbes(ctx, c, &out, func(context.Context, string, string) (net.Conn, error) { return nil, errors.New("unreachable") })
	if err != nil || out.Len() != 0 {
		t.Fatal(err, out.String())
	}
}
func TestTCPProbeCancellationAndNoApplicationPayload(t *testing.T) {
	c, _ := parseTCPProbeArgs(validTCPProbeArgs())
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	var calls atomic.Int32
	var out bytes.Buffer
	err := runTCPProbes(ctx, c, &out, func(ctx context.Context, network, address string) (net.Conn, error) {
		calls.Add(1)
		if network != "tcp4" || address != "1.1.1.1:443" {
			t.Errorf("unexpected probe destination %s %s", network, address)
			return nil, errors.New("unexpected test destination")
		}
		client, server := net.Pipe()
		go func() {
			defer server.Close()
			buf := make([]byte, 1)
			n, err := server.Read(buf)
			if n != 0 || err != io.EOF {
				t.Errorf("unexpected application payload %d %v", n, err)
			}
		}()
		return client, nil
	})
	if err != nil || calls.Load() != 1 || !strings.Contains(out.String(), "1.1.1.1") {
		t.Fatal(err, calls.Load(), out.String())
	}
}
func TestTCPProbeProfileIsExplicitAndSafe(t *testing.T) {
	p := adaptiveFixture()
	p.ProbeTransport = "tcp"
	cfg, err := renderAdaptive(p, priorityBandwidth{Enabled: true, DownloadKbit: 1000000, UploadKbit: 10000}, "wan", "br-lan")
	if err != nil || !strings.Contains(string(cfg), "ping_prefix_string='/usr/bin/nethera-priority --priority-tcp-probe'") {
		t.Fatal(err, string(cfg))
	}
	p.ProbeTransport = "tcp;reboot"
	if p.validate(1000000) == nil {
		t.Fatal("unsafe transport")
	}
}
