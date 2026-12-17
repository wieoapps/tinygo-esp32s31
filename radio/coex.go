// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

//go:build esp32s31

package radio

import (
	"sync"
	"sync/atomic"
)

// Coexistence of Wi-Fi and Bluetooth: Espressif's libcoexist, wired into
// both blobs' adapters (coexosi.go, btosi.go) as ESP-IDF with
// CONFIG_SW_COEXIST_ENABLE and esp-radio with its "coex" feature do.

// Coex turns coexistence on (the default). Off, both adapters behave as
// before it was wired (no libcoexist calls): for comparing on the board.
// Set it before Start or StartBT.
var Coex = true

var coexDone bool

// initCoex is esp-radio's coex_initialize (lib.rs init, before either
// radio): the coexistence clock, the adapter (esp_coex_adapter_register),
// coex_pre_init. Once; the modem must be on its clocks (initClocks). It
// returns the step that failed and libcoexist's error, or "" and 0.
func initCoex() (string, int32) {
	if coexDone {
		return "", 0
	}
	coexDone = true
	if !Coex {
		coexOn = 0
		return "", 0
	}
	coexOn = 1
	// MODEM_LPCON clk_coex_en (ESP-IDF COEXIST_CLOCK_DEPS): the Wi-Fi and
	// BT clock paths turn it on too, later; coex_pre_init already sets
	// the coexistence timer up.
	reg(lpconClkConf).SetBits(1 << 1)
	switch coexInitialize() {
	case 0:
		return "", 0
	case 1:
		return "esp_coex_adapter_register", coexErr
	default:
		return "coex_pre_init", coexErr
	}
}

// CoexVersion is libcoexist's version string ("" with Coex off).
func CoexVersion() string {
	if !Coex {
		return ""
	}
	p := coexVersion()
	if p == nil {
		return ""
	}
	return string(cstr(p))
}

// The A2DP stream's state, as Bluedroid tells libcoexist (btc_av.c with
// esp_coex_status_bit_set): ESP_COEX_ST_TYPE_BT and the
// ESP_COEX_BT_ST_A2DP_* bits (esp_coexist.h). With a Go host nothing tells
// it unless the host does (A2DPStream; package btcoex does it for
// tinygo-bluetooth-classic): without, the scheme doesn't know audio is
// streaming, and Bluetooth sends now and then took 100-180 ms while Wi-Fi
// had the radio (enough for a speaker to drop the stream every few
// minutes).
const (
	coexTypeBT        = 2
	coexA2DPStreaming = 0x10
	coexA2DPPaused    = 0x20
)

// A2DP states for A2DPState.
const (
	A2DPIdle      = 0 // no stream
	A2DPPaused    = 1 // a stream, no music
	A2DPStreaming = 2 // music
)

var a2dpState uint8 = 0xff

// A2DPChanges counts the states told to coexistence.
var A2DPChanges atomic.Uint32

// A2DPState tells coexistence (on core 1, through the command ring) what
// the A2DP stream does; a state already told is not sent again. A host
// with more than one stream calls A2DPStream instead.
func A2DPState(st uint8) bool {
	return command([]byte{cmdA2DP, st})
}

// The streams A2DPStream knows of and their states (core 0).
var (
	a2dpMu      sync.Mutex
	a2dpIDs     [8]uintptr
	a2dpStates  [8]uint8
	a2dpSummary uint8 = 0xff
)

// A2DPStream is the hook a Bluetooth host calls, on core 0, whenever one
// of its A2DP streams changes: stream is any value unique to the stream
// while it lives (its pointer, say), st its state now: A2DPStreaming
// when it starts, A2DPPaused when it is suspended, A2DPIdle when it
// closes. Coexistence is told the busiest state of all the streams
// (A2DPState), when that changes. Up to 8 streams are tracked; more
// count as the last one.
func A2DPStream(stream uintptr, st uint8) {
	a2dpMu.Lock()
	slot, free := -1, -1
	for i, id := range a2dpIDs {
		if id == stream && a2dpStates[i] != A2DPIdle {
			slot = i
			break
		}
		if free < 0 && a2dpStates[i] == A2DPIdle {
			free = i
		}
	}
	if slot < 0 {
		slot = free
	}
	if slot < 0 {
		slot = len(a2dpIDs) - 1
	}
	a2dpIDs[slot], a2dpStates[slot] = stream, st
	sum := uint8(A2DPIdle)
	for _, s := range a2dpStates {
		sum = max(sum, s)
	}
	changed := sum != a2dpSummary
	a2dpSummary = sum
	a2dpMu.Unlock()
	if changed {
		A2DPState(sum)
	}
}

// setA2DP is core 1's side.
func setA2DP(st uint8) {
	if st == a2dpState || !Coex || !coexDone {
		return
	}
	a2dpState = st
	// One bit a call, the old one first: libcoexist calls both at once
	// wrong ("Incorrect coexistence BT status: 48" = 0x30).
	switch st {
	case A2DPStreaming:
		coexStatusBitClear(coexTypeBT, coexA2DPPaused)
		coexStatusBitSet(coexTypeBT, coexA2DPStreaming)
	case A2DPPaused:
		coexStatusBitClear(coexTypeBT, coexA2DPStreaming)
		coexStatusBitSet(coexTypeBT, coexA2DPPaused)
	default:
		coexStatusBitClear(coexTypeBT, coexA2DPStreaming)
		coexStatusBitClear(coexTypeBT, coexA2DPPaused)
	}
	A2DPChanges.Add(1)
}
