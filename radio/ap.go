// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

//go:build esp32s31

package radio

// The access point: an open network of the S31's own (e.g. for setting a
// device up from a phone), instead of the station. Started by core 0's
// StartAP through the station thread like the station's commands; its
// frames use the station's rings (only one of the two runs: s31_ap_start
// leaves the station and puts the blob in WIFI_MODE_AP), sent through
// WIFI_IF_AP once the blob says the access point started.

import (
	"sync/atomic"
	"unsafe"
)

const ifAP = 1 // WIFI_IF_AP

// Wi-Fi events of the access point (ESP-IDF wifi_event_t).
const (
	EventAPStart           = 12
	EventAPStop            = 13
	EventAPStaConnected    = 14 // wifi_event_ap_staconnected_t: mac first
	EventAPStaDisconnected = 15 // wifi_event_ap_stadisconnected_t: mac first
)

var (
	apMode     atomic.Bool   // StartAP was asked for: frames go to the AP
	apUp       atomic.Bool   // the blob's AP started (and the RX callback is in)
	apStarts   atomic.Uint32 // EventAPStart so far (the blob's thread)
	apStartErr atomic.Int32  // esp_err_t of the start command; APNotRun before
	apRxErr    atomic.Int32  // esp_err_t registering the RX callback
	apSeen     uint32        // core 1: apStarts the callback was registered for
	staTried   bool          // core 1: the station was asked to join (cmdConnect)
)

// APNotRun is APState's start error before core 1 ran the command.
const APNotRun = 0x7FFFFFFF

func init() { apStartErr.Store(APNotRun) }

// APClient is a phone joining or leaving the access point.
type APClient struct {
	MAC    [6]byte
	Joined bool
}

// The clients' comings and goings, a ring the blob's thread writes and
// core 0 reads (APClients).
var (
	apClients     [8]APClient
	apClientsHead atomic.Uint32
)

// noteAP follows the access point's events, on core 1 in the blob's
// thread.
func noteAP(id int32, data unsafe.Pointer, size uintptr) {
	switch id {
	case EventAPStart:
		apStarts.Add(1) // the station thread registers the RX callback
	case EventAPStop:
		apUp.Store(false)
	case EventAPStaConnected, EventAPStaDisconnected:
		if data == nil || size < 6 {
			return
		}
		n := apClientsHead.Load()
		c := &apClients[n%uint32(len(apClients))]
		copy(c.MAC[:], unsafe.Slice((*byte)(data), 6))
		c.Joined = id == EventAPStaConnected
		apClientsHead.Store(n + 1)
	}
}

// runStartAP is cmdStartAP on core 1: op, channel, len(ssid), ssid.
func runStartAP(c []byte) {
	if len(c) < 4 {
		apStartErr.Store(0x102) // ESP_ERR_INVALID_ARG
		return
	}
	ch, sl := c[1], int(c[2])
	ssid := c[3 : 3+sl]
	if staTried {
		staDisconnect() // stop the station's tries before the mode changes
	}
	apMode.Store(true)
	apUp.Store(false)
	apStartErr.Store(apStart(&ssid[0], int32(len(ssid)), ch))
}

// apRegister, in the station thread: once the access point has started,
// its frames come to the station's RX callback.
func apRegister() {
	if n := apStarts.Load(); n != apSeen {
		apSeen = n
		e := apRxRegister()
		apRxErr.Store(e)
		apUp.Store(e == 0)
	}
}

// Core 0's side.

// StartAP asks core 1 to make the radio an open access point named ssid
// on channel ch (the station is left). It returns false when the command
// didn't fit; APState says how it went.
func StartAP(ssid string, ch uint8) bool {
	if len(ssid) == 0 || len(ssid) > 32 {
		return false
	}
	var c [3 + 32]byte
	c[0], c[1], c[2] = cmdStartAP, ch, byte(len(ssid))
	n := 3 + copy(c[3:], ssid)
	return command(c[:n])
}

// APState is the access point's state: started (beaconing, frames
// flowing), the start command's error (APNotRun: not run yet) and the RX
// callback's registration error.
func APState() (up bool, startErr, rxErr int32) {
	return apUp.Load(), apStartErr.Load(), apRxErr.Load()
}

// APMode reports whether the radio is (to be) an access point.
func APMode() bool { return apMode.Load() }

// APClients copies the clients' comings and goings since *seen into fn
// (core 0); events lost to the ring's size are skipped.
func APClients(seen *uint32, fn func(APClient)) {
	h := apClientsHead.Load()
	if h-*seen > uint32(len(apClients)) {
		*seen = h - uint32(len(apClients))
	}
	for ; *seen < h; *seen++ {
		fn(apClients[*seen%uint32(len(apClients))])
	}
}
