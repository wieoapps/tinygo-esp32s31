// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

//go:build esp32s31 && !s31nobt

package main

// Wi-Fi and Bluetooth at once: with speaker set (-X main.speaker=ADDR),
// wifijoin also brings the Bluetooth controller up, connects to that
// speaker and plays a tone over A2DP while Wi-Fi works (with tput set,
// the throughput test runs round and round). Every 10 s it prints how
// long the A2DP sends took: a send that waits long means the speaker's
// buffer drains while Wi-Fi has the radio.
//
// Package btcoex tells coexistence when the stream starts and stops;
// -X main.nohook=1 leaves it out, for comparing. Built with S31_BT=0
// (build tag s31nobt), wifijoin has no Bluetooth (bt_off.go).

import (
	"math"
	"time"

	"github.com/wieoapps/tinygo-bluetooth-classic/a2dp"
	"github.com/wieoapps/tinygo-bluetooth-classic/avdtp"
	"github.com/wieoapps/tinygo-bluetooth-classic/hci"
	"github.com/wieoapps/tinygo-bluetooth-classic/sbc"

	"github.com/wieoapps/tinygo-esp32s31/btcoex"
	"github.com/wieoapps/tinygo-esp32s31/kernel"
	_ "github.com/wieoapps/tinygo-esp32s31/psramheap" // Wi-Fi, TCP and the Bluetooth host don't fit the heap in SRAM
	"github.com/wieoapps/tinygo-esp32s31/radio"
)

// Set with -ldflags -X.
var speaker, nohook string

const toneHz = 440

var (
	pumpStack [4096]byte
	btStep    string
	btErr     int32
)

// startBT brings the controller up on core 1 (wifiThread, after Wi-Fi).
func startBT() {
	btStep, btErr = radio.StartBTConfig(radio.BTConfig{Mode: radio.BTModeDual})
}

// btPump is spawned with the other core 1 threads when speaker is set.
func spawnPump() {
	if speaker != "" {
		kernel.Spawn(radio.BTPump, 0, pumpStack[:], 9)
	}
}

// speakerLoop runs the Bluetooth host on core 0 and plays to speaker,
// reconnecting when the stream ends.
func speakerLoop() {
	if btErr != 0 || btStep != "" {
		println("bt: StartBT FAILED at", btStep, "err", btErr)
		return
	}
	h := hci.New(radio.HCI{}, hci.MemKeys{})
	h.Name = "ESP32-S31"
	src := a2dp.NewSource(h)
	if nohook == "" {
		btcoex.WatchSource(src)
	}
	if err := h.Init(); err != nil {
		println("bt: host:", err.Error())
		return
	}
	addr, err := hci.ParseAddr(speaker)
	if err != nil {
		println("bt: speaker:", err.Error())
		return
	}
	println("bt: host up", h.Addr().String(), "coexistence hook", nohook == "")
	go sendStats()
	for {
		println("bt: connecting to", addr.String())
		st, err := src.Connect(addr)
		if err != nil {
			println("bt:   failed:", err.Error())
			time.Sleep(5 * time.Second)
			continue
		}
		println("bt: streaming a", toneHz, "Hz tone")
		if err := play(st); err != nil {
			println("bt: stream ended:", err.Error())
		}
		st.Close()
		time.Sleep(2 * time.Second)
	}
}

// Send times, for sendStats.
var (
	sends, over20, over50, over100 int
	maxSend                        time.Duration
	totalSends, total50            int
)

func sendStats() {
	for {
		time.Sleep(10 * time.Second)
		total50 += over50
		println("bt: sends", sends, ">20ms", over20, ">50ms", over50, ">100ms", over100,
			"max", maxSend.Milliseconds(), "ms; >50ms so far", total50, "of", totalSends,
			"a2dp states told", radio.A2DPChanges.Load())
		sends, over20, over50, over100, maxSend = 0, 0, 0, 0, 0
	}
}

func play(st *avdtp.Stream) error {
	cfg := st.Config.Codec(a2dp.MaxBitpool)
	loop, err := toneLoop(cfg, 25)
	if err != nil {
		return err
	}
	fl, fs := cfg.FrameLen(), cfg.FrameSamples()
	frames := len(loop) / fl
	per := min(st.MediaRoom()/fl, 15) // frames to a packet
	pkt := make([]byte, per*fl)
	lead := 50 * time.Millisecond
	start := time.Now().Add(lead)
	var ts uint32 // in samples
	for f := 0; ; {
		for i := 0; i < per; i++ {
			copy(pkt[i*fl:], loop[f*fl:(f+1)*fl])
			f = (f + 1) % frames
		}
		due := start.Add(time.Duration(ts)*time.Second/time.Duration(cfg.SampleRate) - lead)
		time.Sleep(time.Until(due))
		t0 := time.Now()
		if err := st.Send(pkt, per, ts); err != nil {
			return err
		}
		d := time.Since(t0)
		sends++
		totalSends++
		if d > 20*time.Millisecond {
			over20++
		}
		if d > 50*time.Millisecond {
			over50++
		}
		if d > 100*time.Millisecond {
			over100++
		}
		maxSend = max(maxSend, d)
		ts += uint32(per * fs)
	}
}

// toneLoop encodes n frames of a sine near toneHz that has a whole
// number of periods in them, so they can be played round and round (as
// examples/btspeaker does).
func toneLoop(cfg sbc.Config, n int) ([]byte, error) {
	enc, err := sbc.NewEncoder(cfg)
	if err != nil {
		return nil, err
	}
	ch, fs, fl := cfg.Channels(), cfg.FrameSamples(), cfg.FrameLen()
	total := n * fs
	periods := math.Round(float64(total) * toneHz / float64(cfg.SampleRate))
	pcm := make([]int16, fs*ch)
	out := make([]byte, n*fl)
	for pass := 0; pass < 2; pass++ {
		for f := 0; f < n; f++ {
			for k := 0; k < fs; k++ {
				v := int16(8000 * math.Sin(2*math.Pi*periods*float64(f*fs+k)/float64(total)))
				for c := 0; c < ch; c++ {
					pcm[k*ch+c] = v
				}
			}
			if _, err := enc.Encode(pcm, out[f*fl:]); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}
