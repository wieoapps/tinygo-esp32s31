// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

//go:build esp32s31

// Command flashtest checks package flash on the board: it erases, writes
// and reads back the last sector of the flash and, on a chip larger than
// 16 MB, sectors above 16 MB too, and checks that the sectors 16 MB
// below each (where a 3-byte address would wrap to) are untouched.
//
// It overwrites those sectors: the last one, and on a 32 MB chip the
// ones at 20 MB and 31 MB. The size is the one package flash reads from
// the chip (S31_FLASH_MB overrides it). Package flash calls the ROM,
// whose symbols tools/radiobuild.sh links, so it is built with that:
//
//	tools/radiobuild.sh examples/flashtest out/flashtest
//
// and flashed as a radio program (out/flashtest.bin at 0x2000,
// out/flashtest.xip.bin at 0x20000).
package main

import (
	"machine"
	"time"

	"github.com/wieoapps/tinygo-esp32s31/flash"
)

func main() {
	time.Sleep(2 * time.Second) // time to open the terminal
	size := flash.Size()
	println("flashtest: CPU", machine.CPUFrequency()/1000000, "MHz, flash", size>>20, "MB from", flash.SizeSource()+", JEDEC ID", hex(flash.JEDECID()))

	targets := []uint32{size - flash.SectorSize}
	if size > 16<<20 {
		targets = append(targets, 20<<20, size-1<<20)
	}
	// A random pattern each run, so an old run's data can't pass.
	r, _ := machine.GetRNG()

	buf := make([]byte, flash.SectorSize)
	want := make([]byte, flash.SectorSize)
	before := make([]uint32, len(targets))
	ok := true
	fail := func(what string, addr uint32, err error) {
		println("flashtest:", what, "at", hex(addr), "failed:", err.Error())
		ok = false
	}
	for i, t := range targets {
		if t < 16<<20 {
			continue
		}
		if err := flash.Read(t-16<<20, buf); err != nil {
			fail("read", t-16<<20, err)
		}
		before[i] = sum(buf)
	}
	for i, t := range targets {
		for j := range want {
			want[j] = byte(j*7+i) ^ byte(r>>(8*(j&3)))
		}
		if err := flash.Erase(t); err != nil {
			fail("erase", t, err)
			continue
		}
		if err := flash.Read(t, buf); err != nil {
			fail("read", t, err)
			continue
		}
		notErased := 0
		for _, c := range buf {
			if c != 0xFF {
				notErased++
			}
		}
		if err := flash.Write(t, want); err != nil {
			fail("write", t, err)
			continue
		}
		clear(buf)
		if err := flash.Read(t, buf); err != nil {
			fail("read", t, err)
			continue
		}
		bad := 0
		for j := range buf {
			if buf[j] != want[j] {
				bad++
			}
		}
		println("flashtest: sector", hex(t), "-", notErased, "bytes not erased,", bad, "bytes read back wrong")
		if notErased != 0 || bad != 0 {
			ok = false
		}
	}
	for i, t := range targets {
		if t < 16<<20 {
			continue
		}
		a := t - 16<<20
		if err := flash.Read(a, buf); err != nil {
			fail("read", a, err)
			continue
		}
		same := sum(buf) == before[i]
		println("flashtest: sector", hex(a), "untouched:", same)
		if !same {
			ok = false
		}
	}
	if err := flash.Erase(size); err != flash.ErrRange {
		println("flashtest: an erase at the flash's size wasn't refused")
		ok = false
	}
	for {
		if ok {
			println("flashtest: PASS")
		} else {
			println("flashtest: FAIL")
		}
		time.Sleep(5 * time.Second)
	}
}

// sum is FNV-1a over b.
func sum(b []byte) uint32 {
	h := uint32(2166136261)
	for _, c := range b {
		h = (h ^ uint32(c)) * 16777619
	}
	return h
}

func hex(v uint32) string {
	var b [10]byte
	b[0], b[1] = '0', 'x'
	for i := 9; i >= 2; i-- {
		b[i] = "0123456789abcdef"[v&0xF]
		v >>= 4
	}
	return string(b[:])
}
