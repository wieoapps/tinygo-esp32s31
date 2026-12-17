// Copyright (c) 2018-2026 The TinyGo Authors. All rights reserved.
// Changes Copyright (c) 2026, Wieo AB.
// SPDX-License-Identifier: BSD-3-Clause

// Copied from TinyGo 0.45.0 (BSD-3-Clause, licence in NOTICE) for the
// ESP32-S31 port. Change: In() uses InHandler, not mcause (see below).

//go:build tinygo.riscv && !tkey && !esp32p4

package interrupt

import "device/riscv"

// State represents the previous global interrupt state.
type State uintptr

// Disable disables all interrupts and returns the previous interrupt state. It
// can be used in a critical section like this:
//
//	state := interrupt.Disable()
//	// critical section
//	interrupt.Restore(state)
//
// Critical sections can be nested. Make sure to call Restore in the same order
// as you called Disable (this happens naturally with the pattern above).
func Disable() (state State) {
	return State(riscv.DisableInterrupts())
}

// Restore restores interrupts to what they were before. Give the previous state
// returned by Disable as a parameter. If interrupts were disabled before
// calling Disable, this will not re-enable interrupts, allowing for nested
// critical sections.
func Restore(state State) {
	riscv.EnableInterrupts(uintptr(state))
}

// In returns whether the system is currently in an interrupt.
func In() bool {
	// There is one exception that has the value 0 (instruction address
	// misaligned), but it's not very likely and even if it happens, it's not
	// really something that can be recovered from. Therefore I think it's safe
	// to ignore it. It's handled specially (in handleException).
	return InHandler != 0
}

// InHandler is set by the runtime's handleInterrupt while an interrupt is
// handled. On the ESP32-S31 the CLIC keeps the previous privilege, MIE
// and interrupt level in mcause for mret, so mcause can't be zeroed on the
// way out as the other RISC-V targets do, and stays non-zero after the
// handler returns: TinyGo's "mcause != 0" check then saw every later heap
// allocation as one in an interrupt.
var InHandler uint32
