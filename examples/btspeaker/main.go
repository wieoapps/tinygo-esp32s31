// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

//go:build esp32s31

// Command btspeaker runs a Go Bluetooth host
// (github.com/wieoapps/tinygo-bluetooth-classic) on the S31's controller:
// it brings the host up, lists the devices an inquiry finds, stays
// discoverable, and with speaker set connects, pairs and plays a tone
// over A2DP, as that module's examples/picow-speaker does on a Pico W.
//
//	S31_LDFLAGS="-X main.speaker=AA:BB:CC:DD:EE:FF" \
//	  tools/radiobuild.sh examples/btspeaker out/btspeaker
package main

import (
	"math"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/wieoapps/tinygo-bluetooth-classic/a2dp"
	"github.com/wieoapps/tinygo-bluetooth-classic/avdtp"
	"github.com/wieoapps/tinygo-bluetooth-classic/hci"
	"github.com/wieoapps/tinygo-bluetooth-classic/sbc"

	"github.com/wieoapps/tinygo-esp32s31/btcoex"
	"github.com/wieoapps/tinygo-esp32s31/kernel"
	"github.com/wieoapps/tinygo-esp32s31/radio"
)

var speaker string

const toneHz = 440

var (
	stack     [8192]byte
	pumpStack [4096]byte
	stage     atomic.Uint32
	failStep  string
	failErr   int32
)

func btThread(uintptr) {
	stage.Store(1)
	// One speaker needs one Classic link; the defaults (2 links, 4
	// send buffers) are spelled out here to show where they go.
	failStep, failErr = radio.StartBTConfig(radio.BTConfig{
		Mode:             radio.BTModeDual,
		ClassicLinks:     2,
		ClassicTxBuffers: 4,
	})
	if failErr != 0 || failStep != "" {
		stage.Store(99)
	} else {
		stage.Store(2)
	}
	for {
		kernel.Sleep(1000)
	}
}

func main() {
	time.Sleep(2 * time.Second)
	runtime.StartCore1(func() {
		kernel.Run(func() {
			kernel.Spawn(btThread, 0, stack[:], 10)
			kernel.Spawn(radio.BTPump, 0, pumpStack[:], 9)
		})
	})
	for stage.Load() < 2 {
		time.Sleep(50 * time.Millisecond)
	}
	if stage.Load() == 99 {
		fail("StartBT "+failStep, nil)
	}
	h := hci.New(radio.HCI{}, hci.MemKeys{})
	h.Name = "ESP32-S31"
	src := a2dp.NewSource(h)
	btcoex.WatchSource(src) // coexistence knows when audio streams (with Wi-Fi up too)
	if err := h.Init(); err != nil {
		fail("bluetooth", err)
	}
	println("btspeaker: host up:", h.Addr().String())
	if err := h.SetScan(true, true); err != nil {
		println("btspeaker: scan:", err.Error())
	}
	devs, err := h.Inquiry(10 * time.Second)
	if err != nil {
		println("btspeaker: inquiry:", err.Error())
	}
	for _, d := range devs {
		name, _ := h.RemoteName(d)
		println("btspeaker: found", d.Addr.String(), name)
	}
	if speaker == "" {
		println("btspeaker: no speaker set; discoverable as", h.Name)
		for {
			time.Sleep(time.Hour)
		}
	}
	addr, err := hci.ParseAddr(speaker)
	if err != nil {
		fail("speaker", err)
	}
	for {
		println("btspeaker: connecting to", addr.String())
		st, err := src.Connect(addr)
		if err != nil {
			println("btspeaker:   failed:", err.Error())
			time.Sleep(5 * time.Second)
			continue
		}
		println("btspeaker: streaming a", toneHz, "Hz tone")
		if err := play(st); err != nil {
			println("btspeaker: stream ended:", err.Error())
		}
		st.Close()
		time.Sleep(2 * time.Second)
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
	per := st.MediaRoom() / fl // frames to a packet
	if per > 15 {
		per = 15
	}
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
		if err := st.Send(pkt, per, ts); err != nil {
			return err
		}
		ts += uint32(per * fs)
	}
}

// toneLoop encodes n frames of a sine near toneHz that has a whole
// number of periods in them, so they can be played round and round.
// The frames are encoded twice, keeping the second pass, so the
// encoder's history at the start is the loop's own end.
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

func fail(what string, err error) {
	for {
		if err != nil {
			println("btspeaker:", what+":", err.Error())
		} else {
			println("btspeaker:", what)
		}
		time.Sleep(5 * time.Second)
	}
}
