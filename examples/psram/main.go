// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

//go:build esp32s31

// Command psram brings up the ESP32-S31's in-package PSRAM (the
// runtime does, at start-up, because this program defines
// s31_psram_config) and shows it works:
//
//   - what the bring-up found: size, clock, the PSRAM's mode registers,
//     and the boot memtest over the whole PSRAM (one word per 32 bytes,
//     run before the heap moved there);
//   - a pattern test over the PSRAM above the heap: three patterns
//     (address, ~address, 0x55/0xAA), every word, written, then written
//     back and dropped from the cache, then read from the chip; errors
//     and write/read throughput;
//   - a few MB of Go slices: on the heap, which is now in PSRAM.
//
// Then it repeats the pattern test and the allocations every 10 s.
//
//	./build.sh examples/psram out/psram       # 80 MHz
//	S31_LDFLAGS='-X main.speed=200' ./build.sh examples/psram out/psram
//
// (all in SRAM; TARGET=esp32s31-xip for code in flash).
package main

import (
	"runtime"
	"time"
	"unsafe"
)

// speed is the PSRAM clock in MHz (20, 80 or 200); -X main.speed=200.
var speed = "80"

// heapMB is how much of the PSRAM becomes the heap; the rest is for the
// pattern test.
const heapMB = 8

// psramConfig asks the runtime for the PSRAM (runtime.PSRAMConfig):
// speed, an 8 MB heap, and the boot memtest. It runs before the heap and
// package initialisation: the -X string is a constant in the binary, so
// reading it here is fine; parsing it must not allocate.
//
//export s31_psram_config
func psramConfig() uint32 {
	mhz := uint32(0)
	for i := 0; i < len(speed); i++ {
		mhz = mhz*10 + uint32(speed[i]-'0')
	}
	return mhz | heapMB<<16 | 1<<31
}

func main() {
	time.Sleep(2 * time.Second) // time to open the terminal
	for round := 1; ; round++ {
		println("\r\npsram round", round)
		report()
		patterns()
		allocate()
		time.Sleep(10 * time.Second)
	}
}

func report() {
	base, size, mhz, status, mr := runtime.PSRAMInfo()
	hs, he := runtime.HeapBounds()
	print("psram: base 0x", hex(uint32(base)), " size ", uint32(size>>20), " MB, ", mhz, " MHz\r\n")
	if status != "" {
		print("psram: OFF: ", status, "\r\n")
	}
	print("psram: MR0-9")
	for _, v := range mr {
		print(" ", hex8(v))
	}
	print(" (MR1 vendor 0x0d = AP Memory; MR2&7 density 5 = 128 Mbit)\r\n")
	print("flash clock (HP_SYS_CLKRST.FLASH_CTRL0): 0x", hex(runtime.PSRAMFlashClock()), "\r\n")
	errs, bad := runtime.PSRAMMemtest()
	if errs == ^uint32(0) {
		print("boot memtest: not run\r\n")
	} else {
		print("boot memtest (whole PSRAM, 1 word/32 B): ", errs, " errors")
		if errs != 0 {
			print(", first at 0x", hex(uint32(bad)))
		}
		print("\r\n")
	}
	print("heap: 0x", hex(uint32(hs)), "-0x", hex(uint32(he)), " (", (he-hs)>>10, " KB)")
	if hs >= base && hs < base+size {
		print(" in PSRAM\r\n")
	} else {
		print(" in SRAM\r\n")
	}
	if s, e := runtime.SpareSRAM(); e > s {
		print("spare SRAM: 0x", hex(uint32(s)), "-0x", hex(uint32(e)), " (", (e-s)>>10, " KB)\r\n")
	}
}

// patterns tests the PSRAM above the heap, every word.
func patterns() {
	base, size, _, _, _ := runtime.PSRAMInfo()
	_, he := runtime.HeapBounds()
	if size == 0 {
		return
	}
	start := base
	if he > base && he < base+size {
		start = he
	} else if he == base+size {
		print("patterns: the heap fills the PSRAM, nothing to test\r\n")
		return
	}
	end := base + size
	n := uint32(end - start)
	words := n / 4
	print("patterns: 0x", hex(uint32(start)), "-0x", hex(uint32(end)), " (", n>>20, " MB)\r\n")
	for p := 0; p < 3; p++ {
		t0 := runtime.Ticks()
		fill(start, words, p)
		runtime.PSRAMSync(start, n) // everything written to the chip, nothing cached
		t1 := runtime.Ticks()
		errs, first := check(start, words, p)
		t2 := runtime.Ticks()
		print("  pattern ", p, ": ", errs, " errors")
		if errs != 0 {
			print(" (first at 0x", hex(uint32(first)), ")")
		}
		print(", write ", mbps(n, t1-t0), " MB/s, read ", mbps(n, t2-t1), " MB/s\r\n")
	}
	// Read-only speed with the cache warm (a 32 KB block, 64 times).
	const blk = 32 << 10
	sum := uint32(0)
	t0 := runtime.Ticks()
	for i := 0; i < 64; i++ {
		for a := start; a < start+blk; a += 4 {
			sum += *(*uint32)(unsafe.Pointer(a))
		}
	}
	t1 := runtime.Ticks()
	print("  cached 32 KB reads: ", mbps(64*blk, t1-t0), " MB/s (sum ", hex(sum), ")\r\n")
}

func pattern(p int, a uintptr) uint32 {
	switch p {
	case 0:
		return uint32(a)
	case 1:
		return ^uint32(a)
	}
	if a&4 != 0 {
		return 0xAAAAAAAA
	}
	return 0x55555555
}

func fill(start uintptr, words uint32, p int) {
	for i := uint32(0); i < words; i++ {
		a := start + uintptr(i)*4
		*(*uint32)(unsafe.Pointer(a)) = pattern(p, a)
	}
}

func check(start uintptr, words uint32, p int) (errs uint32, first uintptr) {
	for i := uint32(0); i < words; i++ {
		a := start + uintptr(i)*4
		if *(*uint32)(unsafe.Pointer(a)) != pattern(p, a) {
			if errs == 0 {
				first = a
			}
			errs++
		}
	}
	return
}

// mbps: bytes in SYSTIMER ticks (16 MHz) as MB/s.
func mbps(bytes uint32, ticks uint64) uint32 {
	if ticks == 0 {
		return 0
	}
	return uint32(uint64(bytes) * 16 / ticks) // bytes/µs = MB/s
}

// allocate makes a few MB of slices on the heap, fills and checks them,
// and drops them again. The slices are made in allocateOnce, so no pointer to
// them is left in this frame when the collector scans the stack.
func allocate() {
	allocateOnce()
	runtime.GC()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	print("alloc: after GC heap ", uint32(ms.HeapSys>>10), " KB, in use ", uint32(ms.HeapInuse>>10), " KB, GCs ", ms.NumGC, "\r\n")
}

//go:noinline
func allocateOnce() {
	base, size, _, _, _ := runtime.PSRAMInfo()
	const n, each = 6, 1 << 20 // 6 MB in 1 MB slices
	var bufs [n][]byte
	inPSRAM := 0
	t0 := runtime.Ticks()
	for i := range bufs {
		b := make([]byte, each)
		for j := range b {
			b[j] = byte(i*31 + j)
		}
		bufs[i] = b
		a := uintptr(unsafe.Pointer(&b[0]))
		if a >= base && a < base+size {
			inPSRAM++
		}
	}
	bad := 0
	for i, b := range bufs {
		for j := range b {
			if b[j] != byte(i*31+j) {
				bad++
			}
		}
	}
	t1 := runtime.Ticks()
	print("alloc: ", n, " x 1 MB, ", inPSRAM, " in PSRAM, first at 0x", hex(uint32(uintptr(unsafe.Pointer(&bufs[0][0])))),
		", ", bad, " bad bytes, ", uint32((t1-t0)/16000), " ms\r\n")
	// Many small ones too (the GC's bookkeeping).
	var list [][]int32
	for i := 0; i < 2000; i++ {
		list = append(list, make([]int32, 64))
	}
	_ = list
}

func hex(v uint32) string {
	var b [8]byte
	for i := 7; i >= 0; i-- {
		b[i] = "0123456789abcdef"[v&0xF]
		v >>= 4
	}
	return string(b[:])
}

func hex8(v uint8) string {
	return hex(uint32(v))[6:]
}
