// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

//go:build esp32s31

package kernel

import (
	"device/riscv"
	"unsafe"
)

// Forever is the timeout that never ends (FreeRTOS portMAX_DELAY).
const Forever = 0xFFFFFFFF

// TakeFor is Take with FreeRTOS's meaning of the timeout: 0 doesn't
// wait, Forever waits for ever, else that many ticks.
func (s *Sem) TakeFor(ticks uint32) bool {
	switch ticks {
	case 0:
		return s.TryTake()
	case Forever:
		return s.Take(0)
	}
	return s.Take(ticks)
}

// Count is the semaphore's count.
func (s *Sem) Count() uint32 { return s.count }

// Mutex is a recursive mutex: its owner may lock it again.
type Mutex struct {
	sem   Sem
	owner int // thread number + 1, 0: free
	depth uint32
}

func (m *Mutex) Init() { m.sem.Init(1, 1); m.owner, m.depth = 0, 0 }

func (m *Mutex) Lock(ticks uint32) bool {
	me := cur + 1
	if m.owner == me {
		m.depth++
		return true
	}
	if !m.sem.TakeFor(ticks) {
		return false
	}
	m.owner, m.depth = me, 1
	return true
}

func (m *Mutex) Unlock() bool {
	if m.owner != cur+1 {
		return false
	}
	if m.depth--; m.depth > 0 {
		return true
	}
	m.owner = 0
	m.sem.Give()
	return true
}

// Queue holds fixed-size items in a buffer the caller provides (n*size
// bytes). Send from an interrupt handler with SendFromISR.
type Queue struct {
	buf          unsafe.Pointer
	size, n      uint32
	head, count  uint32
	items, space Sem
}

func (q *Queue) Init(buf unsafe.Pointer, n, size uint32) {
	q.buf, q.n, q.size, q.head, q.count = buf, n, size, 0, 0
	q.items.Init(0, n)
	q.space.Init(n, n)
}

func (q *Queue) slot(i uint32) unsafe.Pointer {
	return unsafe.Add(q.buf, uintptr((i%q.n)*q.size))
}

func (q *Queue) put(item unsafe.Pointer, front bool) {
	m := riscv.DisableInterrupts()
	var at uint32
	if front {
		q.head = (q.head + q.n - 1) % q.n
		at = q.head
	} else {
		at = q.head + q.count
	}
	copyBytes(q.slot(at), item, q.size)
	q.count++
	riscv.EnableInterrupts(m)
	q.items.Give()
}

// Send copies item in, waiting up to ticks (TakeFor) for room.
func (q *Queue) Send(item unsafe.Pointer, ticks uint32, front bool) bool {
	if !q.space.TakeFor(ticks) {
		return false
	}
	q.put(item, front)
	return true
}

// SendFromISR copies item in if there is room.
func (q *Queue) SendFromISR(item unsafe.Pointer) bool {
	if !q.space.TryTake() {
		return false
	}
	q.put(item, false)
	return true
}

// Recv copies the oldest item out, waiting up to ticks (TakeFor).
func (q *Queue) Recv(item unsafe.Pointer, ticks uint32) bool {
	if !q.items.TakeFor(ticks) {
		return false
	}
	m := riscv.DisableInterrupts()
	copyBytes(item, q.slot(q.head), q.size)
	q.head = (q.head + 1) % q.n
	q.count--
	riscv.EnableInterrupts(m)
	q.space.Give()
	return true
}

// Waiting is the number of items in the queue.
func (q *Queue) Waiting() uint32 { return q.count }

func copyBytes(dst, src unsafe.Pointer, n uint32) {
	d := unsafe.Slice((*byte)(dst), n)
	s := unsafe.Slice((*byte)(src), n)
	copy(d, s)
}

// EventGroup is FreeRTOS's event group: bits that threads wait for.
type EventGroup struct {
	bits    uint32
	changed Sem
	waiters uint32
}

func (e *EventGroup) Init() { e.bits, e.waiters = 0, 0; e.changed.Init(0, 0) }

// Set sets bits and wakes the waiters to look again; it returns the bits.
func (e *EventGroup) Set(bits uint32) uint32 {
	m := riscv.DisableInterrupts()
	e.bits |= bits
	r, w := e.bits, e.waiters
	riscv.EnableInterrupts(m)
	for ; w > 0; w-- {
		e.changed.Give()
	}
	return r
}

// Clear clears bits and returns the bits before.
func (e *EventGroup) Clear(bits uint32) uint32 {
	m := riscv.DisableInterrupts()
	r := e.bits
	e.bits &^= bits
	riscv.EnableInterrupts(m)
	return r
}

// Wait waits up to ticks (TakeFor) for any (or all) of bits; it returns
// the bits seen, cleared from the group if clear.
func (e *EventGroup) Wait(bits uint32, clear, all bool, ticks uint32) uint32 {
	end := ticks
	if ticks != 0 && ticks != Forever {
		end = Ticks() + ticks
	}
	for {
		m := riscv.DisableInterrupts()
		got := e.bits & bits
		if (all && got == bits) || (!all && got != 0) {
			r := e.bits
			if clear {
				e.bits &^= bits
			}
			riscv.EnableInterrupts(m)
			return r
		}
		if ticks == 0 {
			r := e.bits
			riscv.EnableInterrupts(m)
			return r
		}
		e.waiters++
		riscv.EnableInterrupts(m)
		wait := uint32(Forever)
		if ticks != Forever {
			left := int32(end - Ticks())
			if left <= 0 {
				m = riscv.DisableInterrupts()
				e.waiters--
				r := e.bits
				riscv.EnableInterrupts(m)
				return r
			}
			wait = uint32(left)
		}
		woke := e.changed.TakeFor(wait)
		m = riscv.DisableInterrupts()
		e.waiters--
		riscv.EnableInterrupts(m)
		_ = woke
	}
}
