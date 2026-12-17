// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

//go:build esp32s31

// Package btcoex tells the S31's Wi-Fi and Bluetooth coexistence when
// the A2DP streams of a tinygo-bluetooth-classic host start and stop
// (radio.A2DPStream), so that a program needn't: libcoexist gives
// Bluetooth the radio more often while audio streams.
//
//	src := a2dp.NewSource(h)
//	btcoex.WatchSource(src)
//
// Call it before the host starts streams. Hooks already set on the end
// points are kept and still called.
package btcoex

import (
	"unsafe"

	"github.com/wieoapps/tinygo-bluetooth-classic/a2dp"
	"github.com/wieoapps/tinygo-bluetooth-classic/avdtp"

	"github.com/wieoapps/tinygo-esp32s31/radio"
)

// WatchSource watches an A2DP source's end points (SBC and AAC).
func WatchSource(s *a2dp.Source) { Watch(s.EP, s.EPAAC) }

// WatchSink watches an A2DP sink's end points.
func WatchSink(s *a2dp.Sink) { Watch(s.EPs...) }

// Watch watches streams on the end points eps: each start, stop and end
// goes to radio.A2DPStream.
func Watch(eps ...*avdtp.Endpoint) {
	for _, ep := range eps {
		if ep == nil {
			continue
		}
		start, stop := ep.OnStart, ep.OnStop
		ep.OnStart = func(st *avdtp.Stream) {
			tell(st)
			st.OnDone(func() { tell(st) })
			if start != nil {
				start(st)
			}
		}
		ep.OnStop = func(st *avdtp.Stream) {
			tell(st)
			if stop != nil {
				stop(st)
			}
		}
	}
}

// tell passes on the stream's state now, whichever hook called: the
// hooks run in goroutines of their own, which may run out of order.
func tell(st *avdtp.Stream) {
	state := uint8(radio.A2DPPaused)
	select {
	case <-st.Done():
		state = radio.A2DPIdle
	default:
		if st.Streaming() {
			state = radio.A2DPStreaming
		}
	}
	radio.A2DPStream(uintptr(unsafe.Pointer(st)), state)
}
