// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

//go:build esp32s31

// Command hello is the first program to try on a board: it says hello on
// the USB Serial/JTAG once a second, toggles GPIO54 (the Waveshare
// ESP32-S31-Zero's unfitted indicator pad: put an LED or a meter on it)
// and steps the onboard WS2812 (GPIO60) through red, green, blue, off.
//
// It also reports how fast the CPU runs (cycle counter against SYSTIMER)
// and that floating point works (the target is ilp32f).
//
//	./build.sh examples/hello out/hello
package main

import (
	"machine"
	"runtime"
	"time"

	"device/riscv"
)

// mcycle is the standard RISC-V cycle counter; the S31's core has it (it
// lacks the older Espressif cores' custom counter: ESP-IDF soc_caps.h has
// no SOC_CPU_HAS_CSR_PC for it).
const mcycle = riscv.CSR(0xB00)

const indicator = machine.GPIO54

func main() {
	println("esp32s31 hello")
	mhz := cpuMHz()
	println("cpu MHz (want", runtime.CPUMHz, "):", mhz)
	println("float check: 1.5*2.25 =", int(f(1.5, 2.25)*1000), "/1000 (want 3375)")

	indicator.Configure(machine.PinConfig{Mode: machine.PinOutput})
	led := newPixel(machine.WS2812, mhz)

	colours := [...][3]uint8{{32, 0, 0}, {0, 32, 0}, {0, 0, 32}, {0, 0, 0}}
	start := time.Now()
	for n := 0; ; n++ {
		indicator.Set(n%2 == 0)
		c := colours[n%len(colours)]
		led.set(c[0], c[1], c[2])
		println("hello", n, "uptime ms", int(time.Since(start)/time.Millisecond))
		if n == 2 {
			println("cpu MHz now:", cpuMHz(), "timer interrupts", runtime.TimerInterrupts)
		}
		time.Sleep(time.Second)
	}
}

// f is kept out of line so the compiler can't fold the float maths away.
//
//go:noinline
func f(a, b float32) float32 { return a * b }

// cpuMHz counts CPU cycles over 10 ms of SYSTIMER time.
func cpuMHz() uint32 {
	c0 := uint32(mcycle.Get())
	t0 := time.Now()
	for time.Since(t0) < 10*time.Millisecond {
	}
	c1 := uint32(mcycle.Get())
	return (c1 - c0) / 10000
}
