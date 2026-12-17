// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

//go:build esp32s31

package main

import (
	"machine"
	"runtime/interrupt"
	"runtime/volatile"

	"device/riscv"
)

// pixel drives one WS2812 by bit-banging the pin, timed with the cycle
// counter (there is no RMT driver yet). WS2812B timing: a 0 is 0.4 us high,
// a 1 is 0.8 us high, each bit 1.25 us; tolerance about 150 ns. The code
// runs from SRAM, so there is no flash cache to stall it.
type pixel struct {
	set1, clr1 *uint32
	mask       uint32
	t0h, t1h   uint32 // cycles
	period     uint32
	latch      uint32
}

func newPixel(p machine.Pin, mhz uint32) *pixel {
	if mhz == 0 {
		mhz = 40
	}
	p.Configure(machine.PinConfig{Mode: machine.PinOutput})
	p.Set(false)
	s, mask := p.PortMaskSet()
	c, _ := p.PortMaskClear()
	return &pixel{
		set1: s, clr1: c, mask: mask,
		t0h:    mhz * 400 / 1000,
		t1h:    mhz * 800 / 1000,
		period: mhz * 1250 / 1000,
		latch:  mhz * 300,
	}
}

// set sends one colour (the WS2812 wants green, red, blue, MSB first).
func (px *pixel) set(r, g, b uint8) {
	bits := uint32(g)<<16 | uint32(r)<<8 | uint32(b)
	st := interrupt.Disable()
	for i := 23; i >= 0; i-- {
		high := px.t0h
		if bits&(1<<i) != 0 {
			high = px.t1h
		}
		start := uint32(riscv.CSR(0xB00).Get())
		volatile.StoreUint32(px.set1, px.mask)
		for uint32(riscv.CSR(0xB00).Get())-start < high {
		}
		volatile.StoreUint32(px.clr1, px.mask)
		for uint32(riscv.CSR(0xB00).Get())-start < px.period {
		}
	}
	interrupt.Restore(st)
	// Latch: low for more than 50 us (newer parts want 280 us).
	start := uint32(riscv.CSR(0xB00).Get())
	for uint32(riscv.CSR(0xB00).Get())-start < px.latch {
	}
}
