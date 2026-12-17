// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

//go:build esp32s31

// Command wifiscan brings Wi-Fi up on core 1 and checks the radio both
// ways without joining anything: a scan (the access points it hears, with
// their signal), then one second of promiscuous listening on each channel
// (frames heard and the strongest signal).
//
//	tools/radiobuild.sh examples/wifiscan out/wifiscan
package main

import (
	"runtime"
	"sync/atomic"
	"time"

	"github.com/wieoapps/tinygo-esp32s31/kernel"
	"github.com/wieoapps/tinygo-esp32s31/radio"
)

var (
	stack    [8192]byte
	stage    atomic.Uint32 // 1 starting, 2 scanned, 3 listened, 99 failed
	failStep string
	failErr  int32
	aps      [24]radio.AP
	nAPs     int
	heard    [14]uint32
	best     [14]int32
)

// wifiThread does all the blob calls, on core 1.
func wifiThread(uintptr) {
	stage.Store(1)
	if failStep, failErr = radio.Start(); failErr != 0 {
		stage.Store(99)
		idle()
	}
	seen := radio.EventsHead.Load()
	if err := radio.Scan(); err != 0 {
		failStep, failErr = "esp_wifi_scan_start", err
		stage.Store(99)
		idle()
	}
	for i := 0; i < 100; i++ {
		kernel.Sleep(100)
		done := false
		for h := radio.EventsHead.Load(); seen < h; seen++ {
			if radio.Events[seen%uint32(len(radio.Events))].ID == radio.EventScanDone {
				done = true
			}
		}
		if done {
			break
		}
	}
	nAPs = radio.ScanResults(aps[:])
	stage.Store(2)
	if err := radio.Listen(); err != 0 {
		failStep, failErr = "promiscuous", err
		stage.Store(99)
		idle()
	}
	for ch := uint8(1); ch <= 13; ch++ {
		radio.ListenOn(ch)
		kernel.Sleep(50)
		f0, _ := radio.Heard()
		kernel.Sleep(1000)
		f1, b := radio.Heard()
		heard[ch], best[ch] = f1-f0, b
	}
	stage.Store(3)
	idle()
}

func idle() {
	for {
		kernel.Sleep(1000)
	}
}

func main() {
	time.Sleep(2 * time.Second)
	runtime.StartCore1(func() {
		kernel.Run(func() { kernel.Spawn(wifiThread, 0, stack[:], 20) })
	})
	var logSeen uint32
	shown := uint32(0)
	for {
		for h := radio.LogsHead.Load(); logSeen < h; logSeen++ {
			l := &radio.Logs[logSeen%uint32(len(radio.Logs))]
			println("blob:", l.Tick, string(l.Text[:l.Len]))
		}
		switch s := stage.Load(); {
		case s == 99 && shown != 99:
			println("wifiscan: FAILED at", failStep, "error", failErr)
			shown = 99
		case s >= 2 && shown < 2:
			off, how := radio.WiFiConfigLayout()
			println("wifiscan: init config magic at", off, "("+how+")")
			println("wifiscan: networks:", nAPs)
			for _, a := range aps[:nAPs] {
				l := 0
				for l < len(a.SSID) && a.SSID[l] != 0 {
					l++
				}
				println("  ", string(a.SSID[:l]), "rssi", a.RSSI, "ch", a.Channel, "auth", a.Auth)
			}
			shown = 2
		case s == 3 && shown < 3:
			for ch := 1; ch <= 13; ch++ {
				println("wifiscan: ch", ch, "frames", heard[ch], "best rssi", best[ch])
			}
			shown = 3
		}
		time.Sleep(50 * time.Millisecond)
	}
}
