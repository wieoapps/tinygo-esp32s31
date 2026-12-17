// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

//go:build esp32s31

package radio

// The blob's timers (ETSTimer, ESP-IDF ets_sys.h): it owns the structs,
// we keep the armed ones in a list (their own next field) and run their
// functions in a kernel thread when due. Resolution: the kernel tick.

import (
	"unsafe"

	"github.com/wieoapps/tinygo-esp32s31/kernel"
)

type etsTimer struct {
	next   *etsTimer
	expire uint32 // kernel tick it is due at
	period uint32 // ticks; 0: one shot
	fn     unsafe.Pointer
	arg    unsafe.Pointer
}

var (
	timers     *etsTimer // armed, in no particular order
	timerWake  kernel.Sem
	timerStack [4096]byte
)

var timersStarted bool

// startTimers starts the timer thread, once (Wi-Fi and Bluetooth share it).
func startTimers() {
	if timersStarted {
		return
	}
	timersStarted = true
	timerWake.Init(0, 1)
	kernel.Spawn(timerThread, 0, timerStack[:], MaxPrio+2)
}

func unlinkTimer(t *etsTimer) {
	p := &timers
	for *p != nil {
		if *p == t {
			*p = t.next
			t.next = nil
			return
		}
		p = &(*p).next
	}
}

func armed(t *etsTimer) bool {
	for x := timers; x != nil; x = x.next {
		if x == t {
			return true
		}
	}
	return false
}

func timerThread(uintptr) {
	for {
		m := disable()
		now := kernel.Ticks()
		var due *etsTimer
		wait := uint32(kernel.Forever)
		for t := timers; t != nil; t = t.next {
			if left := int32(t.expire - now); left <= 0 {
				due = t
				break
			} else if uint32(left) < wait {
				wait = uint32(left)
			}
		}
		if due != nil {
			unlinkTimer(due)
			if due.period != 0 {
				due.expire = now + due.period
				due.next, timers = timers, due
			}
			fn, arg := due.fn, due.arg
			enable(m)
			if fn != nil {
				call1(fn, arg)
			}
			continue
		}
		enable(m)
		timerWake.TakeFor(wait)
	}
}

func timerSetfn(p, fn, arg unsafe.Pointer) {
	t := (*etsTimer)(p)
	m := disable()
	unlinkTimer(t)
	t.fn, t.arg, t.period = fn, arg, 0
	enable(m)
}

func timerArmUs(p unsafe.Pointer, us uint32, repeat bool) {
	ticks := (us + 999) / 1000
	if ticks == 0 {
		ticks = 1
	}
	t := (*etsTimer)(p)
	m := disable()
	unlinkTimer(t)
	t.expire = kernel.Ticks() + ticks
	t.period = 0
	if repeat {
		t.period = ticks
	}
	t.next, timers = timers, t
	enable(m)
	timerWake.Give()
}

func timerArm(p unsafe.Pointer, ms uint32, repeat bool) { timerArmUs(p, ms*1000, repeat) }

func timerDisarm(p unsafe.Pointer) {
	m := disable()
	unlinkTimer((*etsTimer)(p))
	enable(m)
}

func timerDone(p unsafe.Pointer) { timerDisarm(p) }
