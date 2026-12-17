// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

//go:build esp32s31

package main

// lneto on the S31's station, as on a Pico W with the CYW43439 (netif.Device
// has cyw43439.Device's methods).

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"runtime"
	"sync"
	"time"

	"github.com/soypat/lneto"
	"github.com/soypat/lneto/tcp"
	"github.com/soypat/lneto/tcp/rto"
	"github.com/soypat/lneto/x/xnet"

	"github.com/wieoapps/tinygo-esp32s31/netif"
)

type netStack struct {
	dev     *netif.Device
	mu      sync.Mutex // the stack, against the packet loop
	s       xnet.StackAsync
	sendbuf []byte
	running bool
}

// wifiIn, wifiRounds: packets in and loop rounds.
var wifiIn, wifiRounds uint32

// backoff is how the stack waits for the network: short.
func backoff(n uint) time.Duration {
	d := 100 * time.Microsecond << min(n, 10)
	return min(d, 5*time.Millisecond)
}

func newBackoff() lneto.BackoffStrategy { return backoff }

func newNetStack(dev *netif.Device) *netStack {
	ns := &netStack{dev: dev, sendbuf: make([]byte, netif.MaxFrameSize)}
	// Called from PollOne, in the loop, which holds mu.
	dev.RecvEthHandle(func(pkt []byte) {
		wifiIn++
		_ = ns.s.IngressEthernet(pkt)
	})
	return ns
}

// reset sets the stack up afresh, and starts the loop the first time.
func (ns *netStack) reset(hostname string, static [4]byte) error {
	mac, err := ns.dev.HardwareAddr6()
	if err != nil {
		return err
	}
	ns.mu.Lock()
	err = ns.s.Reset(xnet.StackConfig{
		StaticAddress4:      static,
		Hostname:            hostname,
		MaxActiveTCPPorts:   2,
		MaxActiveUDPPorts:   3,
		RandSeed:            time.Now().UnixNano(),
		HardwareAddress:     mac,
		MTU:                 1500,
		PassivePeers:        6,
		ICMPQueueLimit:      2,
		AcceptIPv4Broadcast: true,
	})
	if err == nil {
		err = ns.s.EnableICMP(true)
	}
	start := !ns.running
	ns.running = true
	ns.mu.Unlock()
	if err != nil {
		return err
	}
	if start {
		go ns.loop()
	}
	return nil
}

// joinWiFi joins the network and sets up IP with DHCP.
func joinWiFi(ns *netStack, ssid, pass, hostname string) (*xnet.DHCPResults, error) {
	if ssid == "" {
		return nil, errors.New("no Wi-Fi network set")
	}
	var err error
	for i := 0; i < 5; i++ {
		if err = ns.dev.Join(ssid, netif.JoinOptions{Passphrase: pass}); err == nil {
			break
		}
		println("wifi: joining", ssid, "failed:", err.Error())
		if netif.JoinNoNetwork(err) {
			time.Sleep(300 * time.Millisecond)
			continue
		}
		time.Sleep(2 * time.Second)
	}
	if err != nil {
		return nil, err
	}
	if err := ns.reset(hostname, [4]byte{}); err != nil {
		return nil, err
	}
	rs := ns.s.StackRetrying(backoff)
	dhcp, err := rs.DoDHCPv4([4]byte{}, 3*time.Second, 5)
	if err != nil {
		return nil, err
	}
	ns.mu.Lock()
	err = ns.s.AssimilateDHCPResults(dhcp)
	ns.mu.Unlock()
	if err != nil {
		return nil, err
	}
	gw, err := rs.DoResolveHardwareAddress6(dhcp.Router, 500*time.Millisecond, 4)
	if err != nil {
		return nil, err
	}
	ns.mu.Lock()
	ns.s.SetGatewayHardwareAddr(gw)
	ns.mu.Unlock()
	return dhcp, nil
}

// loop moves packets between core 1's rings and the stack.
func (ns *netStack) loop() {
	var sendErrs uint32
	for {
		ns.mu.Lock()
		got, _ := ns.dev.PollOne()
		n, err := ns.s.EgressEthernet(ns.sendbuf)
		if err == nil && n > 0 {
			if err := ns.dev.SendEth(ns.sendbuf[:n]); err != nil {
				if sendErrs++; sendErrs&(sendErrs-1) == 0 { // 1st, 2nd, 4th, 8th...
					println("wifi: sending failed", sendErrs, "times:", err.Error())
				}
			}
		}
		ns.mu.Unlock()
		wifiRounds++
		if !got && n == 0 {
			time.Sleep(time.Millisecond)
		} else {
			runtime.Gosched()
		}
	}
}

// newRetransmitTimer is a socket's retransmission timer (RFC 6298).
func newRetransmitTimer() tcp.Policy {
	t := new(rto.Timer)
	t.Configure(nanotime)
	return t
}

var boot = time.Now()

// nanotime is monotonic time in nanoseconds, for the TCP stack.
func nanotime() int64 { return int64(time.Since(boot)) }

// dialer dials with one connection, its buffers made once.
type dialer struct {
	ns     *netStack
	conn   tcp.Conn
	rx, tx []byte
	port   uint16
}

func (ns *netStack) dialer(rx, tx int) *dialer {
	return &dialer{ns: ns, rx: make([]byte, rx), tx: make([]byte, tx),
		port: uint16(49152 + time.Now().UnixNano()%8192)}
}

// dial connects to addr, ending the connection dialled before.
func (d *dialer) dial(ctx context.Context, addr netip.AddrPort) (net.Conn, error) {
	d.conn.Abort()
	err := d.conn.Configure(tcp.ConnConfig{
		TxBuf:             d.tx,
		RxBuf:             d.rx,
		TxPacketQueueSize: 4,
		RWBackoff:         backoff,
		Policy:            newRetransmitTimer(),
	})
	if err != nil {
		return nil, err
	}
	d.port++
	if d.port < 49152 {
		d.port = 49152
	}
	err = d.ns.s.StackRetrying(backoff).DoDialTCP(ctx, &d.conn, d.port, addr, 3*time.Second, 2)
	if err != nil {
		return nil, err
	}
	return tcpConn{d.conn.HandleWith(nil)}, nil
}

// tcpConn is a dialled connection as a net.Conn.
type tcpConn struct{ tcp.ConnHandle }

func (c tcpConn) LocalAddr() net.Addr {
	return &net.TCPAddr{Port: int(c.ConnHandle.LocalPort())}
}

func (c tcpConn) RemoteAddr() net.Addr {
	return net.TCPAddrFromAddrPort(c.ConnHandle.RemoteAddrPort())
}
