// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

//go:build esp32s31

package machine

// Watchdog is TIMG0's watchdog (MWDT): if it isn't fed within the timeout
// the whole chip resets. Its clock is the 40 MHz crystal (HP_SYS_CLKRST
// TIMERGRP0_CTRL0: wdt_clk_en, source 0), divided to 1 kHz.

const (
	wdtConfig0 = 0x20580048
	wdtConfig1 = 0x2058004c
	wdtConfig2 = 0x20580050
	wdtFeed    = 0x20580060
	wdtProtect = 0x20580064
	wdtKey     = 0x50D83AA1
	timg0Ctrl  = 0x20587114 // HP_SYS_CLKRST TIMERGRP0_CTRL0
)

type WatchdogConfig struct {
	TimeoutMillis uint32
}

type watchdogImpl struct{ timeout uint32 }

var Watchdog = &watchdogImpl{}

const WatchdogMaxTimeout = 0xFFFFFFFF

func (w *watchdogImpl) Configure(c WatchdogConfig) error {
	w.timeout = c.TimeoutMillis
	return nil
}

func (w *watchdogImpl) Start() error {
	reg32(timg0Ctrl).SetBits(1<<0 | 1<<11) // apb clock, wdt clock
	reg32(wdtProtect).Set(wdtKey)
	reg32(wdtConfig0).Set(0)
	reg32(wdtConfig1).Set(40000<<16 | 1) // 1 ms ticks, divider reset
	reg32(wdtConfig2).Set(w.timeout)
	// Stage 0 resets the system; reset pulses 3.2 µs; then latch the
	// configuration.
	reg32(wdtConfig0).Set(1<<31 | 3<<29 | 1<<21 | 7<<15 | 7<<18 | 1<<12 | 1<<13)
	reg32(wdtConfig0).SetBits(1 << 22)
	reg32(wdtFeed).Set(1)
	reg32(wdtProtect).Set(0)
	return nil
}

func (w *watchdogImpl) Update() {
	reg32(wdtProtect).Set(wdtKey)
	reg32(wdtFeed).Set(1)
	reg32(wdtProtect).Set(0)
}
