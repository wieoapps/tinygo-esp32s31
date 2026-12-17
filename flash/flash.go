// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

//go:build esp32s31

// Package flash reads, erases and writes the S31's flash through the ROM
// (for settings, or a firmware update staged in flash). The work runs
// from SRAM with the caches off and core 1 parked (rom.go):
// code runs from flash and the heap may be in PSRAM, neither reachable
// while the flash is busy.
//
// Programs whose core 1 runs the kernel (kernel.Run) must call Init from
// core 1 or before starting it, so core 1 parks on request.
package flash

import (
	"errors"
	"unsafe"

	"github.com/wieoapps/tinygo-esp32s31/kernel"
)

// SectorSize is the erase unit.
const SectorSize = 4096

// sizeMB, when set, overrides the size read from the chip: in MB, as
// S31_FLASH_MB=32 for build.sh, or
// -ldflags="-X github.com/wieoapps/tinygo-esp32s31/flash.sizeMB=32".
// Empty (the default): the size is read from the chip (detect).
var sizeMB = ""

// size is the flash chip's size in bytes, 0 until detect has run. It is
// in SRAM (.data), where the code that runs with the caches off can read
// it.
var size uint32

// Where size came from (SizeSource).
const (
	fromNone = iota
	fromBuild
	fromSFDP
	fromJEDEC
	fromDefault
)

var sizeFrom uint8

// detect sets size, once: the build setting if there is one, else what
// the chip says (its SFDP tables, else the capacity byte of its JEDEC
// ID), else 16 MB. Reading the chip is a flash operation (rom.go), so it
// runs on the first call of any function here, after Init.
func detect() {
	if size != 0 {
		return
	}
	if n := parseMB(sizeMB); n != 0 {
		size, sizeFrom = n, fromBuild
		return
	}
	if result(cReadID(park)) == nil {
		if n := sfdpSize(sfdpHeader, sfdpParam, sfdpDensity); n != 0 {
			size, sizeFrom = n, fromSFDP
			return
		}
		if n := jedecSize(jedecID); n != 0 {
			size, sizeFrom = n, fromJEDEC
			return
		}
	}
	size, sizeFrom = 16<<20, fromDefault
}

// Size returns the flash chip's size in bytes: read from the chip at the
// first call (SFDP, else the JEDEC ID), unless the build sets it
// (sizeMB); 16 MB if the chip doesn't say.
func Size() uint32 {
	detect()
	return size
}

// SizeSource says where Size came from: "build setting", "SFDP",
// "JEDEC ID", or "default" (the chip didn't say).
func SizeSource() string {
	detect()
	switch sizeFrom {
	case fromBuild:
		return "build setting"
	case fromSFDP:
		return "SFDP"
	case fromJEDEC:
		return "JEDEC ID"
	}
	return "default"
}

// JEDECID returns the chip's JEDEC ID (manufacturer, memory type and
// capacity bytes, the first in the low byte), read at the first call of
// any function here; 0 if it hasn't been read (a build setting gave the
// size) or couldn't be.
func JEDECID() uint32 {
	detect()
	return jedecID & 0xFFFFFF
}

// flashKick interrupts the other core (its kernel's cross-core
// interrupt), where ParkHook parks it.
func flashKick() { kernel.Kick() }

var park bool

// Init makes core 1 park while the flash is busy. Call it once core 1
// runs (or is about to run) the kernel.
func Init() {
	kernel.ParkHook = func() {
		if parkWanted() != 0 {
			parkHere()
		}
	}
	park = true
}

var (
	ErrRange = errors.New("flash: out of range or unaligned")
	ErrROM   = errors.New("flash: the ROM reported an error")
	ErrPark  = errors.New("flash: core 1 didn't park")
)

func result(r int32) error {
	switch {
	case r == 0:
		return nil
	case r == -2:
		return ErrPark
	case r == -3:
		return ErrRange
	}
	return ErrROM
}

// Erase erases the sector at addr (a multiple of SectorSize).
func Erase(addr uint32) error {
	detect()
	if addr%SectorSize != 0 || addr >= size {
		return ErrRange
	}
	return result(cErase(addr, park))
}

// Write writes b at addr (both multiples of 4) into erased flash.
func Write(addr uint32, b []byte) error {
	detect()
	if addr%4 != 0 || len(b)%4 != 0 || uint64(addr)+uint64(len(b)) > uint64(size) {
		return ErrRange
	}
	for len(b) > 0 {
		n := min(len(b), SectorSize)
		if err := result(cWrite(addr, unsafe.SliceData(b), uint32(n), park)); err != nil {
			return err
		}
		addr += uint32(n)
		b = b[n:]
	}
	return nil
}

// Read reads len(b) bytes at addr (both multiples of 4).
func Read(addr uint32, b []byte) error {
	detect()
	if addr%4 != 0 || len(b)%4 != 0 || uint64(addr)+uint64(len(b)) > uint64(size) {
		return ErrRange
	}
	for len(b) > 0 {
		n := min(len(b), SectorSize)
		if err := result(cRead(addr, unsafe.SliceData(b), uint32(n), park)); err != nil {
			return err
		}
		addr += uint32(n)
		b = b[n:]
	}
	return nil
}

// Install copies n bytes from src to dst (whole sectors), from SRAM with
// the caches off, then resets the chip: an update over the program that
// runs. It doesn't return.
func Install(src, dst, n uint32) {
	detect()
	if src%SectorSize != 0 || dst%SectorSize != 0 || uint64(src)+uint64(n) > uint64(size) || uint64(dst)+uint64(n) > uint64(size) {
		return
	}
	cInstall(src, dst, n, park)
}
