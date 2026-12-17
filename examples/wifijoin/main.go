// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

//go:build esp32s31

// Command wifijoin joins a Wi-Fi network (WPA2) and gets an address with
// DHCP: lneto on core 0 over the blob on core 1. With dial set
// ("host:port") it also opens a TCP connection there; with tput set
// ("host:port") it measures TCP throughput both ways (tput.go). With
// speaker set (a Bluetooth address) it also plays a tone to that speaker
// over A2DP and reports how long the sends take (bt.go). It then stays
// up, so the S31 answers ping.
//
//	S31_LDFLAGS="-X 'main.ssid=MyWiFi' -X 'main.pass=secret'" \
//	  tools/radiobuild.sh examples/wifijoin out/wifijoin
//
// The password goes into the image: keep out/ to yourself.
package main

import (
	"context"
	"net/netip"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/wieoapps/tinygo-esp32s31/kernel"
	"github.com/wieoapps/tinygo-esp32s31/netif"
	"github.com/wieoapps/tinygo-esp32s31/radio"
)

// Set with -ldflags -X.
var ssid, pass, dial string

var (
	stack    [8192]byte
	started  atomic.Uint32 // 1: Wi-Fi up, 2: failed
	failStep string
	failErr  int32
)

// wifiThread brings Wi-Fi up on core 1 and then idles: from here on the
// station thread (radio.StartStation) serves core 0.
func wifiThread(uintptr) {
	if failStep, failErr = radio.Start(); failErr == 0 {
		if e := radio.StartStation(); e != 0 {
			failStep, failErr = "station", e
		}
	}
	if failErr == 0 && speaker != "" {
		startBT()
	}
	if failErr != 0 {
		started.Store(2)
	} else {
		started.Store(1)
	}
	for {
		kernel.Sleep(1000)
	}
}

func main() {
	time.Sleep(2 * time.Second)
	m := radio.MAC()
	println("wifijoin: mac", macString(m), "cpu", runtime.CPUMHz, "MHz")
	runtime.StartCore1(func() {
		kernel.Run(func() {
			kernel.Spawn(wifiThread, 0, stack[:], 20)
			spawnPump()
		})
	})
	go logLoop()
	for started.Load() == 0 {
		time.Sleep(50 * time.Millisecond)
	}
	if started.Load() == 2 {
		println("wifijoin: Wi-Fi start FAILED at", failStep, "err", failErr)
		idle()
	}
	println("wifijoin: Wi-Fi up, joining", ssid)

	ns := newNetStack(netif.New())
	t0 := time.Now()
	dhcp, err := joinWiFi(ns, ssid, pass, "esp32s31")
	if err != nil {
		println("wifijoin: FAILED:", err.Error())
		idle()
	}
	radio.GotIP()
	l := radio.StationLink()
	println("wifijoin: joined", ssid, "bssid", macString(l.BSSID), "channel", l.Channel)
	println("wifijoin: ip", netip.AddrFrom4(dhcp.AssignedAddr4).String(), "router", dhcp.Router.String(),
		"in", time.Since(t0).Milliseconds(), "ms")

	if dial != "" {
		dialTCP(ns)
	}
	if speaker != "" {
		go speakerLoop()
	}
	if tput != "" {
		throughput(ns)
		for speaker != "" {
			throughput(ns) // Wi-Fi traffic while the speaker plays
		}
	}
	idle()
}

// dialTCP opens a TCP connection to dial and closes it again.
func dialTCP(ns *netStack) {
	addr, err := netip.ParseAddrPort(dial)
	if err != nil {
		println("wifijoin: bad address", dial)
		return
	}
	d := ns.dialer(2048, 2048)
	t0 := time.Now()
	c, err := d.dial(context.Background(), addr)
	if err != nil {
		println("wifijoin: dial", dial, "FAILED:", err.Error())
		return
	}
	println("wifijoin: dial", dial, "connected in", time.Since(t0).Milliseconds(), "ms")
	c.Close()
}

// idle prints the station's counters every 10 s, for ever.
func idle() {
	for {
		time.Sleep(10 * time.Second)
		l := radio.StationLink()
		println("wifijoin: up", l.Up, "reason", l.Reason, "rx", radio.RxFrames.Load(), "dropped", radio.RxDropped.Load(),
			"tx", radio.TxFrames.Load(), "dropped", radio.TxDropped.Load(), "txerr", radio.TxErr.Load(),
			"in", wifiIn, "rounds", wifiRounds, "arena free", radio.Arena.Available())
	}
}

// logLoop prints the blob's log and events.
func logLoop() {
	var logSeen, evSeen uint32
	for {
		time.Sleep(50 * time.Millisecond)
		for h := radio.LogsHead.Load(); logSeen < h; logSeen++ {
			l := &radio.Logs[logSeen%uint32(len(radio.Logs))]
			println("blob:", l.Tick, string(l.Text[:l.Len]))
		}
		for h := radio.EventsHead.Load(); evSeen < h; evSeen++ {
			e := &radio.Events[evSeen%uint32(len(radio.Events))]
			println("wifijoin: event", e.ID, "len", e.Len)
		}
	}
}

func macString(m [6]byte) string {
	const hex = "0123456789abcdef"
	b := make([]byte, 0, 17)
	for i, c := range m {
		if i > 0 {
			b = append(b, ':')
		}
		b = append(b, hex[c>>4], hex[c&15])
	}
	return string(b)
}
