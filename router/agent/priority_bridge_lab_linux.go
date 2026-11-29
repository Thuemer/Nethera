//go:build linux

package main

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
)

// Isolated veth traffic only: no real LAN/WAN interface, addresses or routes are
// touched. This proves the production classifier selects separate CAKE tins.
func runPriorityBridgeLab() (map[string]any, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	original, err := os.Open("/proc/self/ns/net")
	if err != nil {
		return nil, err
	}
	defer original.Close()
	if err = syscall.Unshare(syscall.CLONE_NEWNET); err != nil {
		return nil, err
	}
	defer syscall.RawSyscall(syscall.SYS_SETNS, original.Fd(), uintptr(syscall.CLONE_NEWNET), 0)
	w := newPriorityWorker()
	ip := bridgeIPCommand()
	for _, name := range []string{"ntb-wan", "ntb-src", priorityBridgeIFB, priorityBridgePeer, "ntb-br"} {
		if _, err := w.run(ip, "link", "show", "dev", name); err == nil {
			return nil, errors.New("bridge lab interface already exists; left unchanged")
		}
	}
	if err := w.command(ip, "link", "add", "ntb-br", "type", "bridge"); err != nil {
		return nil, err
	}
	defer w.command(ip, "link", "del", "dev", "ntb-br")
	if err := w.command(ip, "link", "set", "dev", "ntb-br", "up"); err != nil {
		return nil, err
	}
	if err := w.command(ip, "link", "add", "ntb-wan", "type", "veth", "peer", "name", "ntb-src"); err != nil {
		return nil, err
	}
	defer w.command(ip, "link", "del", "dev", "ntb-wan")
	for _, dev := range []string{"ntb-wan", "ntb-src"} {
		if err := w.command(ip, "link", "set", "dev", dev, "up"); err != nil {
			return nil, err
		}
	}
	dir, err := os.MkdirTemp("/tmp", "nethera-bridge-lab-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	w.bridgePath = filepath.Join(dir, "ownership.json")
	defer w.cleanupBridgePriority()
	high := "02:91:00:00:00:01"
	normal := "02:91:00:00:00:02"
	c := priorityControl{V: 1, Version: 1, Devices: map[string]string{high: "high", normal: "normal"}}
	if err = w.prepareBridgePriority(c, "ntb-wan", "ntb-br", 10000); err != nil {
		return nil, err
	}
	if err = w.ensureShapedQueue(priorityBridgeIFB, 10000, true); err != nil {
		return nil, err
	}
	iface, err := net.InterfaceByName("ntb-src")
	if err != nil {
		return nil, err
	}
	fd, err := syscall.Socket(syscall.AF_PACKET, syscall.SOCK_RAW, int(htonsBridge(0x0800)))
	if err != nil {
		return nil, err
	}
	defer syscall.Close(fd)
	for i := 0; i < 200; i++ {
		mac := normal
		if i%2 == 0 {
			mac = high
		}
		frame := make([]byte, 1014)
		dst, _ := net.ParseMAC(mac)
		copy(frame[:6], dst)
		copy(frame[6:12], []byte{2, 145, 0, 0, 0, 3})
		binary.BigEndian.PutUint16(frame[12:14], 0x0800)
		h := frame[14:34]
		h[0] = 0x45
		binary.BigEndian.PutUint16(h[2:4], 1000)
		h[8] = 64
		h[9] = 17
		copy(h[12:16], []byte{198, 18, 0, 1})
		copy(h[16:20], []byte{198, 18, 0, 24})
		sum := uint32(0)
		for j := 0; j < 20; j += 2 {
			sum += uint32(binary.BigEndian.Uint16(h[j : j+2]))
		}
		for sum>>16 != 0 {
			sum = (sum & 65535) + (sum >> 16)
		}
		binary.BigEndian.PutUint16(h[10:12], ^uint16(sum))
		binary.BigEndian.PutUint16(frame[34:36], 20000)
		binary.BigEndian.PutUint16(frame[36:38], 20001)
		binary.BigEndian.PutUint16(frame[38:40], 980)
		target := &syscall.SockaddrLinklayer{Ifindex: iface.Index, Protocol: htonsBridge(0x0800), Halen: 6}
		copy(target.Addr[:], dst)
		if err = syscall.Sendto(fd, frame, 0, target); err != nil {
			return nil, err
		}
		time.Sleep(time.Millisecond)
	}
	time.Sleep(time.Second)
	raw, err := w.run("tc", "-s", "-j", "qdisc", "show", "dev", priorityBridgeIFB)
	if err != nil {
		return nil, err
	}
	var qdiscs []map[string]any
	if json.Unmarshal(raw, &qdiscs) != nil {
		return nil, errors.New("invalid bridge CAKE readback")
	}
	for _, q := range qdiscs {
		if settingsText(q["kind"]) != "cake" {
			continue
		}
		tins, _ := q["tins"].([]any)
		if len(tins) < 2 {
			if options, ok := q["options"].(map[string]any); ok {
				tins, _ = options["tins"].([]any)
			}
		}
		if len(tins) < 2 {
			return nil, fmt.Errorf("missing CAKE tins")
		}
		first, _ := tins[0].(map[string]any)
		second, _ := tins[1].(map[string]any)
		normalPackets, _ := first["sent_packets"].(float64)
		highPackets, _ := second["sent_packets"].(float64)
		if normalPackets < 90 || highPackets < 90 {
			return nil, fmt.Errorf("bridge classification failed: normal %.0f preferred %.0f", normalPackets, highPackets)
		}
		return map[string]any{"normalPackets": normalPackets, "preferredPackets": highPackets, "existingInterfacesChanged": false}, nil
	}
	return nil, errors.New("bridge CAKE queue missing")
}
func htonsBridge(v uint16) uint16 { return (v << 8) | (v >> 8) }
