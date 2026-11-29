//go:build linux

package main

import (
	"context"
	"net"
	"os"
	"testing"
	"time"
)

func TestTCPProbeBindsRequestedDeviceWithoutFallback(t *testing.T) {
	if os.Geteuid() != 0 || os.Getenv("NETHERA_NETLAB_BIND_TEST") != "1" {
		t.Skip("device binding integration needs NETHERA_NETLAB_BIND_TEST=1 and root in the disposable Linux lab")
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		c, e := listener.Accept()
		if e == nil {
			c.Close()
		}
	}()
	d := net.Dialer{Timeout: time.Second, Control: tcpProbeInterfaceControl("lo")}
	c, err := d.DialContext(context.Background(), "tcp4", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
	d.Control = tcpProbeInterfaceControl("nethera-noif")
	if c, err = d.DialContext(context.Background(), "tcp4", listener.Addr().String()); err == nil {
		c.Close()
		t.Fatal("probe silently used another device")
	}
}
