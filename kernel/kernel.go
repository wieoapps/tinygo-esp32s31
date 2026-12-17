// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

//go:build esp32s31

// Package kernel is the radio core's preemptive kernel: threads with fixed
// priorities, a 1 ms tick, semaphores and interrupt handlers on core 1,
// where Espressif's radio blobs run. Core 0 keeps TinyGo's cooperative scheduler and talks to
// core 1 through rings (package ring) and a cross-core interrupt.
//
// Everything here runs on core 1 and must stay off the GC heap and the
// TinyGo scheduler: no allocation, goroutines, channels, defer, maps,
// time or println. Threads and their stacks are static.
//
// All switching happens in one trap entry (s31_k_trap in
// esp32s31-start.S): it saves the thread on its own stack and calls
// s31_k_switch, which returns the stack of the thread to run next. A
// thread gives up the CPU with ecall; an interrupt that wakes a higher
// thread switches on its way out.
package kernel

import (
	"device/esp"
	"device/riscv"
	"runtime/volatile"
	"sync/atomic"
	"unsafe"
)

const (
	MaxThreads = 12
	frameSize  = 272 // bytes, see esp32s31-start.S
	frameWords = frameSize / 4

	// Frame word indexes.
	fA0      = 10
	fMEPC    = 65
	fMSTATUS = 66
	fMCAUSE  = 67

	// CLIC (core-local: each core sees its own at the same address).
	clicConfig = 0x10800000
	clicCtrl   = 0x10801000 // + 4*line
	// Core 1's interrupt matrix: a register per source, the line it goes to.
	intMatrixCore1 = 0x20585800

	srcSystimerTarget1 = 34
	srcFromCPU0        = 65 // HP_SYS.HP_CPU_INT_FROM_CPU_0 (core 0 -> core 1)

	tickLine  = 16 // external lines start at 16
	crossLine = 17
	// Lines 18.. are free for drivers (Attach).
	firstFreeLine = 18
	maxLines      = 48

	TickHz = 1000
)

const mintthresh = riscv.CSR(0x347)

type state uint8

const (
	unused state = iota
	ready
	blocked // on a semaphore or sleeping, until wake (0: no timeout)
)

type thread struct {
	sp    uintptr
	fn    func(arg uintptr)
	arg   uintptr
	prio  uint8
	state state
	wake  uint32 // tick to wake at, 0 = never
	sem   *Sem   // waited on, nil if sleeping
	got   bool   // the semaphore was given to this thread
}

var (
	threads [MaxThreads]thread
	cur     int // running thread; 0 is idle (core 1's own stack)
	ticks   uint32

	handlers [maxLines]func(arg uintptr)
	harg     [maxLines]uintptr

	// Counters for core 0 to read (bring-up).
	Stats struct {
		Ticks, Switches, Ecalls, Cross, Spurious atomic.Uint32
		Exception                                atomic.Uint32 // mcause of the last unexpected exception
		ExceptionPC                              atomic.Uint32
		PC, RA                                   atomic.Uint32 // where the tick found the running thread (sampling)
	}
)

//go:extern s31_k_trap
var trapEntry [0]uintptr

//go:extern s31_k_entry
var threadEntry [0]uintptr

func reg(a uintptr) *volatile.Register32 { return (*volatile.Register32)(unsafe.Pointer(a)) }

// Run makes the calling code (on core 1, from runtime.StartCore1) the
// idle thread and starts the kernel: init, which creates the first
// threads, runs before interrupts are on. Run never returns.
func Run(init func()) {
	threads[0] = thread{state: ready, prio: 0}
	cur = 0
	init()

	riscv.MTVEC.Set(uintptr(unsafe.Pointer(&trapEntry)))
	cfg := reg(clicConfig)
	cfg.Set(cfg.Get()&^(0xF<<1) | 3<<1) // 3 level bits
	mintthresh.Set(0)

	// The tick: SYSTIMER comparator 1, periodic, 1 ms, on counter unit
	// 0 (a comparator follows the counter itself; only reading it takes
	// core 0's snapshot register, which core 1 leaves alone).
	t := esp.SYSTIMER
	t.CONF.ClearBits(esp.SYSTIMER_CONF_TARGET1_WORK_EN)
	t.TARGET1_CONF.Set(1<<30 | 16_000_000/TickHz)
	t.COMP1_LOAD.Set(1)
	t.INT_CLR.Set(esp.SYSTIMER_INT_ENA_TARGET1_INT_ENA)
	t.INT_ENA.SetBits(esp.SYSTIMER_INT_ENA_TARGET1_INT_ENA)
	t.CONF.SetBits(esp.SYSTIMER_CONF_TARGET1_WORK_EN)
	route(srcSystimerTarget1, tickLine)
	route(srcFromCPU0, crossLine)

	riscv.MSTATUS.SetBits(1 << 3) // MIE
	for {
		if IdleWFI {
			riscv.Asm("wfi")
		}
	}
}

// route sends an interrupt source to a CLIC line on core 1, level
// triggered, enabled, at the highest level (no nesting: a trap runs with
// interrupts off).
func route(source, line uint32) {
	// The interrupt matrix of the core the kernel runs on (core 0's at
	// 0x20585000, core 1's 0x800 above).
	hart := uintptr(riscv.CSR(0xF14).Get()) // mhartid
	reg(intMatrixCore1 - 0x800 + 0x800*hart + 4*uintptr(source)).Set(line)
	reg(clicCtrl + 4*uintptr(line)).Set(1<<8 | 3<<22 | 0xFF<<24)
}

// Attach sends interrupt source to handler, on a line of its own, and
// returns the line (0 if none is left). handler runs in the trap with
// interrupts off; it may Give semaphores.
func Attach(source uint32, handler func(arg uintptr), arg uintptr) uint32 {
	m := riscv.DisableInterrupts()
	line := uint32(0)
	for l := firstFreeLine; l < maxLines; l++ {
		if handlers[l] == nil {
			handlers[l], harg[l] = handler, arg
			route(source, uint32(l))
			line = uint32(l)
			break
		}
	}
	riscv.EnableInterrupts(m)
	return line
}

// Spawn creates a thread running fn(arg) on stack, at priority prio
// (higher runs first; 0 is the idle thread's). It returns the thread's
// number, or -1 if all are taken. fn must not return.
func Spawn(fn func(arg uintptr), arg uintptr, stack []byte, prio uint8) int {
	m := riscv.DisableInterrupts()
	n := -1
	for i := 1; i < MaxThreads; i++ {
		if threads[i].state != unused {
			continue
		}
		top := (uintptr(unsafe.Pointer(&stack[0])) + uintptr(len(stack))) &^ 15
		sp := top - frameSize
		f := (*[frameWords]uint32)(unsafe.Pointer(sp))
		*f = [frameWords]uint32{}
		f[fMEPC] = uint32(uintptr(unsafe.Pointer(&threadEntry)))
		// Machine mode, interrupts on after mret, FPU on (Initial).
		f[fMSTATUS] = 3<<11 | 1<<7 | 1<<13
		f[fMCAUSE] = 3<<28 | 1<<27
		threads[i] = thread{sp: sp, fn: fn, arg: arg, prio: prio, state: ready}
		n = i
		break
	}
	riscv.EnableInterrupts(m)
	return n
}

//export s31_k_thread_main
func threadMain() {
	t := &threads[cur]
	t.fn(t.arg)
}

// Yield lets other threads of the same priority run.
func Yield() { riscv.Asm("ecall") }

// Ticks is the kernel's tick count (ms since Run).
func Ticks() uint32 { return volatile.LoadUint32(&ticks) }

// Sleep blocks the calling thread for n ticks.
func Sleep(n uint32) {
	if n == 0 {
		Yield()
		return
	}
	m := riscv.DisableInterrupts()
	t := &threads[cur]
	t.state, t.sem, t.wake = blocked, nil, ticks+n
	riscv.Asm("ecall")
	riscv.EnableInterrupts(m)
}

// s31_k_switch is called by the trap entry with the interrupted thread's
// frame and mcause; it returns the frame to resume.
//
//export s31_k_switch
func trap(sp uintptr, cause uint32) uintptr {
	InTrap = true
	threads[cur].sp = sp
	if cause&(1<<31) == 0 {
		code := cause & 0xfff
		f := (*[frameWords]uint32)(unsafe.Pointer(sp))
		if code == 11 { // ecall from M-mode: a yield or a block
			Stats.Ecalls.Add(1)
			f[fMEPC] += 4
		} else {
			// A fault on core 1: note it and stop that thread.
			Stats.Exception.Store(cause)
			Stats.ExceptionPC.Store(f[fMEPC])
			if cur == 0 {
				for {
				}
			}
			threads[cur].state = unused
		}
	} else {
		switch line := cause & 0xfff; line {
		case tickLine:
			esp.SYSTIMER.INT_CLR.Set(esp.SYSTIMER_INT_ENA_TARGET1_INT_ENA)
			f := (*[frameWords]uint32)(unsafe.Pointer(sp))
			Stats.PC.Store(f[fMEPC])
			Stats.RA.Store(f[1])

			ticks++
			Stats.Ticks.Add(1)
			if h := TickHook; h != nil {
				h()
			}
			for i := 1; i < MaxThreads; i++ {
				t := &threads[i]
				if t.state == blocked && t.wake != 0 && int32(ticks-t.wake) >= 0 {
					t.wake = 0
					if t.sem != nil {
						t.sem.unlink(i)
					}
					t.state = ready
				}
			}
		case crossLine:
			esp.HP_SYS.HP_CPU_INT_FROM_CPU_0.Set(0)
			Stats.Cross.Add(1)
			if h := ParkHook; h != nil {
				h()
			}
			if h := crossHandler; h != nil {
				h()
			}
		default:
			if line < maxLines && handlers[line] != nil {
				handlers[line](harg[line])
			} else {
				Stats.Spurious.Add(1)
			}
		}
	}
	InTrap = false
	next := pick()
	if next != cur {
		Stats.Switches.Add(1)
		cur = next
	}
	// mret puts the interrupt level back (from mcause.mpil) only for a
	// frame that says it came from an interrupt: a thread that last left
	// by ecall, or never ran, would otherwise go on at the handler's
	// level 255, deaf to every interrupt. No trap nests
	// here, so every frame's mpil is the threads' level, 0.
	f := (*[frameWords]uint32)(unsafe.Pointer(threads[cur].sp))
	f[fMCAUSE] = f[fMCAUSE]&^(0xFF<<16) | 1<<31
	return threads[cur].sp
}

// pick returns the highest-priority ready thread, the next after the
// current one among equals (round robin).
func pick() int {
	best, bestPrio := 0, -1
	for k := 1; k <= MaxThreads; k++ {
		i := (cur + k) % MaxThreads
		t := &threads[i]
		if t.state == ready && int(t.prio) > bestPrio {
			best, bestPrio = i, int(t.prio)
		}
	}
	return best
}

// IdleWFI: the idle thread waits with wfi, else it spins. Off: once the
// PMU applies its clock-gate settings (which the PHY's calibration needs),
// both cores in wfi at once leave core 0's timer unable to wake it (a
// PMU low-power state, not understood yet).
var IdleWFI = false

// InTrap is true while the trap entry runs (an interrupt handler).
var InTrap bool

// TickHook, if set, runs at every tick, in the trap (bring-up sampling).
var TickHook func()

var crossHandler func()

// ParkHook, if set, runs first in the cross-core interrupt: package flash
// parks core 1 there in an SRAM loop while core 0 writes the flash.
var ParkHook func()

// OnCrossCore sets the handler for core 0's cross-core interrupt (Kick).
// It runs in the trap with interrupts off; it may Give semaphores.
func OnCrossCore(h func()) { crossHandler = h }

// Kick, on core 0, interrupts core 1 (OnCrossCore's handler).
func Kick() { esp.HP_SYS.HP_CPU_INT_FROM_CPU_0.Set(1) }

// Current is the running thread's number (0: idle or before Run).
func Current() int { return cur }

// Exit ends the calling thread.
func Exit() {
	riscv.DisableInterrupts()
	threads[cur].state = unused
	riscv.Asm("ecall")
	for {
	}
}

// Kill ends thread n (not the calling one; use Exit).
func Kill(n int) {
	if n <= 0 || n >= MaxThreads || n == cur {
		return
	}
	m := riscv.DisableInterrupts()
	t := &threads[n]
	if t.sem != nil {
		t.sem.unlink(n)
	}
	t.state = unused
	riscv.EnableInterrupts(m)
}

// Used reports whether thread slot n is taken.
func Used(n int) bool { return n > 0 && n < MaxThreads && threads[n].state != unused }

// Enable turns a CLIC line from Attach on or off.
func Enable(line uint32, on bool) {
	if line == 0 {
		return
	}
	if on {
		reg(clicCtrl + 4*uintptr(line)).SetBits(1 << 8)
	} else {
		reg(clicCtrl + 4*uintptr(line)).ClearBits(1 << 8)
	}
}
