// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

//go:build esp32s31

package kernel

import "device/riscv"

// Sem is a counting semaphore. Give may be called from an interrupt
// handler; Take only from a thread. The zero value is a semaphore with
// count 0. Waiters are woken highest priority first.
type Sem struct {
	count   uint32
	max     uint32 // 0: no limit
	waiting uint16 // bit i: thread i waits
}

// Init sets the semaphore's count and limit (0: no limit).
func (s *Sem) Init(count, max uint32) { s.count, s.max, s.waiting = count, max, 0 }

func (s *Sem) unlink(i int) { s.waiting &^= 1 << i }

// Take waits up to timeout ticks (0: for ever) for the count to be
// above 0, takes one and reports true; false on timeout.
func (s *Sem) Take(timeout uint32) bool {
	m := riscv.DisableInterrupts()
	if s.count > 0 {
		s.count--
		riscv.EnableInterrupts(m)
		return true
	}
	t := &threads[cur]
	t.state, t.sem, t.got = blocked, s, false
	t.wake = 0
	if timeout != 0 {
		t.wake = ticks + timeout
		if t.wake == 0 {
			t.wake = 1
		}
	}
	s.waiting |= 1 << cur
	riscv.Asm("ecall")
	got := t.got
	t.sem = nil
	riscv.EnableInterrupts(m)
	return got
}

// TryTake takes one if the count is above 0, without waiting.
func (s *Sem) TryTake() bool {
	m := riscv.DisableInterrupts()
	ok := s.count > 0
	if ok {
		s.count--
	}
	riscv.EnableInterrupts(m)
	return ok
}

// Give adds one, or hands it straight to the highest waiting thread. From
// a thread, a woken thread of higher priority runs at once; from an
// interrupt handler, when the trap returns.
func (s *Sem) Give() bool {
	m := riscv.DisableInterrupts()
	ok := true
	if s.waiting != 0 {
		best, bp := -1, -1
		for i := 1; i < MaxThreads; i++ {
			if s.waiting&(1<<i) != 0 && int(threads[i].prio) > bp {
				best, bp = i, int(threads[i].prio)
			}
		}
		s.unlink(best)
		w := &threads[best]
		w.got, w.wake, w.state = true, 0, ready
		if !InTrap && w.prio > threads[cur].prio {
			riscv.Asm("ecall")
		}
	} else if s.max != 0 && s.count >= s.max {
		ok = false
	} else {
		s.count++
	}
	riscv.EnableInterrupts(m)
	return ok
}
