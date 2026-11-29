package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"sync"
	"time"
)

// tcpProbeConfig accepts the bounded fping invocation emitted by cake-autorate.
// No DNS, TLS credentials, payloads or shell commands are involved: it measures
// a TCP connect to a configured public reflector on port 443, then closes it.
type tcpProbeConfig struct {
	Interface                string
	Hosts                    []string
	Period, Spacing, Timeout time.Duration
}

func parseTCPProbeArgs(args []string) (tcpProbeConfig, error) {
	c := tcpProbeConfig{Timeout: time.Second}
	if len(args) == 0 || args[0] != "fping" {
		return c, errors.New("expected fping-compatible probe arguments")
	}
	for i := 1; i < len(args); i++ {
		option := args[i]
		switch option {
		case "--timestamp", "--loop":
		case "-I", "--period", "--interval", "--timeout":
			i++
			if i >= len(args) {
				return c, errors.New("missing TCP probe option value")
			}
			if option == "-I" {
				c.Interface = args[i]
				continue
			}
			value, err := strconv.Atoi(args[i])
			if err != nil || value < 1 || value > 10000 {
				return c, errors.New("invalid TCP probe timing")
			}
			d := time.Duration(value) * time.Millisecond
			switch option {
			case "--period":
				c.Period = d
			case "--interval":
				c.Spacing = d
			case "--timeout":
				c.Timeout = min(d, time.Second)
			}
		default:
			ip := net.ParseIP(option)
			if ip == nil || ip.To4() == nil || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() {
				return c, errors.New("TCP reflectors must be public IPv4 addresses")
			}
			c.Hosts = append(c.Hosts, ip.String())
		}
	}
	if !interfacePattern.MatchString(c.Interface) || c.Period < 100*time.Millisecond || c.Spacing < 25*time.Millisecond || c.Spacing > c.Period || len(c.Hosts) < 2 || len(c.Hosts) > 6 {
		return c, errors.New("invalid TCP probe interface, rate or reflector count")
	}
	seen := map[string]bool{}
	for _, host := range c.Hosts {
		if seen[host] {
			return c, errors.New("duplicate TCP probe reflector")
		}
		seen[host] = true
	}
	return c, nil
}

func waitProbe(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(max(d, 0))
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

func formatTCPProbe(now time.Time, host string, seq int, rtt time.Duration) string {
	ms := float64(rtt) / float64(time.Millisecond)
	// The compatibility byte field is application payload: no data is sent.
	return fmt.Sprintf("[%d.%06d] %s : [%d], 0 bytes, %.3f ms (%.3f avg, 0%% loss)\n", now.Unix(), now.Nanosecond()/1000, host, seq, ms, ms)
}

type tcpProbeDial func(context.Context, string, string) (net.Conn, error)

func runTCPProbes(ctx context.Context, c tcpProbeConfig, out io.Writer, dial tcpProbeDial) error {
	var wg sync.WaitGroup
	var mu sync.Mutex
	var writeErr error
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	for index, host := range c.Hosts {
		wg.Add(1)
		go func(index int, host string) {
			defer wg.Done()
			if !waitProbe(ctx, time.Duration(index)*c.Spacing) {
				return
			}
			for seq := 0; ctx.Err() == nil; seq++ {
				start := time.Now()
				probeCtx, stop := context.WithTimeout(ctx, c.Timeout)
				conn, err := dial(probeCtx, "tcp4", net.JoinHostPort(host, "443"))
				stop()
				elapsed := time.Since(start)
				if err == nil {
					conn.Close()
					// Failed connections never become fake latency successes. The parent
					// controller must age out health when no reflectors respond.
					mu.Lock()
					if writeErr == nil {
						_, writeErr = io.WriteString(out, formatTCPProbe(time.Now(), host, seq, elapsed))
						if writeErr != nil {
							cancel()
						}
					}
					mu.Unlock()
				}
				if !waitProbe(ctx, c.Period-time.Since(start)) {
					return
				}
			}
		}(index, host)
	}
	wg.Wait()
	return writeErr
}

func tcpProbeCommand(ctx context.Context, args []string, out io.Writer) error {
	c, err := parseTCPProbeArgs(args)
	if err != nil {
		return err
	}
	if !tcpProbeSupported() {
		return errors.New("WAN-bound TCP probes require Linux")
	}
	// Binding the device (not merely its address) keeps probes on the same WAN
	// even when another route or VPN exists. Non-Linux hosts fail explicitly.
	d := net.Dialer{Timeout: c.Timeout, Control: tcpProbeInterfaceControl(c.Interface)}
	return runTCPProbes(ctx, c, out, d.DialContext)
}
