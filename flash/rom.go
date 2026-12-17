// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

//go:build esp32s31

package flash

// Flash erase and write for the S31, through the ROM (esp_rom_spiflash_*),
// as ESP-IDF's spi_flash does with its caches off: while the flash is
// busy, nothing may run from flash or touch PSRAM through the cache. So
// the operation runs from SRAM (section .iram.s31), on a stack in SRAM,
// with interrupts off and the other core parked in an SRAM loop, the
// caches suspended; data goes through an SRAM bounce buffer (callers'
// buffers may be on the PSRAM heap).
//
// What runs with the caches off (run, parkHere, and the helpers they call)
// must never reach into flash: no calls there, no constants from .rodata.
// The shared flags are read and written with inline assembly, which
// stays inline (runtime/volatile's functions are calls into flash here).
// go run ./tools/checkiram out/prog.elf '^github.com/wieoapps/tinygo-esp32s31/flash\.(run|parkHere|do|ld|st|setEAR|readID|onStack|intsOff|intsRestore)$'
// checks it.

import (
	"device/riscv"
	"unsafe"
)

// The ROM (esp32s31.rom.ld and friends, linked by tools/radiobuild.sh).

//export Cache_Suspend_L1_CORE0_ICache
func cacheSuspendCore0ICache() uint32

//export Cache_Suspend_L1_CORE1_ICache
func cacheSuspendCore1ICache() uint32

//export Cache_Suspend_L1_DCache
func cacheSuspendDCache() uint32

//export Cache_Resume_L1_CORE0_ICache
func cacheResumeCore0ICache(autoload uint32)

//export Cache_Resume_L1_CORE1_ICache
func cacheResumeCore1ICache(autoload uint32)

//export Cache_Resume_L1_DCache
func cacheResumeDCache(autoload uint32)

//export Cache_Invalidate_Addr
func cacheInvalidateAddr(m, addr, size uint32) int32

//export esp_rom_spiflash_unlock
func romUnlock() int32

//export esp_rom_spiflash_config_param
func romConfigParam(id, chipSize, blockSize, sectorSize, pageSize, statusMask uint32) int32

//export esp_rom_spiflash_erase_sector
func romEraseSector(sector uint32) int32

//export esp_rom_spiflash_write
func romWrite(dest uint32, src *uint32, n int32) int32

//export esp_rom_spiflash_read
func romRead(src uint32, dest *uint32, n int32) int32

//export software_reset
func softwareReset()

// esp_rom_opiflash_exec_cmd (rom/opi_flash.h): one command on SPI1, the
// flash's own controller (the caches read through SPI0). The last
// argument is a C bool, passed as a word.
//
//export esp_rom_opiflash_exec_cmd
func romExecCmd(spiNum int32, mode uint32, cmd uint32, cmdBits int32, addr uint32, addrBits int32, dummyBits int32,
	mosi *uint32, mosiBits int32, miso *uint32, misoBits int32, csMask uint32, writeErase uint32)

const bounceSize = 4096

// Operations of run.
const (
	opErase   = 1
	opWrite   = 2
	opRead    = 3
	opInstall = 4
	opID      = 5 // the JEDEC ID and SFDP (readID)
)

// Flash above 16 MB. The ROM's esp_rom_spiflash_* functions send 3-byte
// addresses, which wrap at 16 MB: an erase at 20 MB erased 4 MB. Chips
// of 32 MB (the GD25Q256 of an N32R32 module) take the address's top
// byte from their Extended Address Register in 3-byte mode, so run
// sets it around an operation above 16 MB and clears it again before
// the caches resume, which read through the same 3-byte commands.
const (
	spiNum1      = 1    // SPI1
	modeSlowRead = 5    // ESP_ROM_SPIFLASH_SLOWRD_MODE: one line
	csFlash      = 1    // ESP_ROM_OPIFLASH_SEL_CS0
	cmdWREN      = 0x06 // write enable
	cmdWREAR     = 0xC5 // write Extended Address Register
	cmdRDEAR     = 0xC8 // read Extended Address Register
	cmdRDID      = 0x9F // read the JEDEC ID
	cmdRDSFDP    = 0x5A // read SFDP: 3-byte address, 8 dummy clocks
)

var earOut, earIn uint32

// setEAR sets the flash's Extended Address Register (the address's top
// byte in 3-byte mode) and reads it back: false if the chip didn't take
// it.
//
//go:section .iram.s31.flash
func setEAR(v uint32) bool {
	st(&earOut, v)
	st(&earIn, 0xFF)
	romExecCmd(spiNum1, modeSlowRead, cmdWREN, 8, 0, 0, 0, nil, 0, nil, 0, csFlash, 0)
	romExecCmd(spiNum1, modeSlowRead, cmdWREAR, 8, 0, 0, 0, &earOut, 8, nil, 0, csFlash, 0)
	romExecCmd(spiNum1, modeSlowRead, cmdRDEAR, 8, 0, 0, 0, nil, 0, &earIn, 8, csFlash, 0)
	return ld(&earIn)&0xFF == v
}

// What readID read, for detect (flash.go): the JEDEC ID; SFDP's header,
// its first parameter header and the second word of the table that
// points to (the density), zero where SFDP isn't there.
var (
	jedecID     uint32
	sfdpHeader  [2]uint32
	sfdpParam   [2]uint32
	sfdpDensity uint32
)

// readID reads the chip's JEDEC ID and, if it has SFDP (JESD216), the
// Basic Flash Parameter Table's density word. Every SFDP read is 3-byte
// addressed, which every chip takes whatever its size.
//
//go:section .iram.s31.flash
func readID() {
	romExecCmd(spiNum1, modeSlowRead, cmdRDID, 8, 0, 0, 0, nil, 0, &jedecID, 24, csFlash, 0)
	romExecCmd(spiNum1, modeSlowRead, cmdRDSFDP, 8, 0, 24, 8, nil, 0, &sfdpHeader[0], 64, csFlash, 0)
	if ld(&sfdpHeader[0]) != 0x50444653 { // "SFDP"
		return
	}
	romExecCmd(spiNum1, modeSlowRead, cmdRDSFDP, 8, 8, 24, 8, nil, 0, &sfdpParam[0], 64, csFlash, 0)
	ptp := ld(&sfdpParam[1]) & 0xFFFFFF
	romExecCmd(spiNum1, modeSlowRead, cmdRDSFDP, 8, ptp+4, 24, 8, nil, 0, &sfdpDensity, 32, csFlash, 0)
}

// The other core's parking: it sets parked and spins, interrupts off,
// until released (parkHere runs in its cross-core interrupt).
var parkReq, parked, release uint32

// One operation's arguments: what run (on runStack) does.
var req struct {
	op     uint32
	addr   uint32
	dst    uint32 // install: where the copy goes
	n      uint32
	result int32
}

var (
	configured uint32
	bounce     [bounceSize / 4]uint32
)

//go:align 16
var runStack [2048]byte

// ld and st are volatile 32-bit accesses, from SRAM.
//
//go:section .iram.s31.flash
func ld(p *uint32) uint32 {
	return uint32(riscv.AsmFull("lw {}, 0({p})", map[string]interface{}{"p": uintptr(unsafe.Pointer(p))}))
}

//go:section .iram.s31.flash
func st(p *uint32, v uint32) {
	riscv.AsmFull("sw {v}, 0({p})", map[string]interface{}{"p": uintptr(unsafe.Pointer(p)), "v": v})
}

func parkWanted() uint32 { return ld(&parkReq) }

// parkHere runs on the other core, in its cross-core interrupt (Init's
// ParkHook): it spins in SRAM until the operation is done.
//
//go:section .iram.s31.flash
func parkHere() {
	st(&parked, 1)
	for ld(&release) == 0 {
	}
	st(&parked, 0)
}

// run does req with the caches suspended; it runs on runStack (do).
//
//go:section .iram.s31.flash
func run() {
	a0 := cacheSuspendCore0ICache()
	a1 := cacheSuspendCore1ICache()
	ad := cacheSuspendDCache()
	if ld(&req.op) == opID {
		readID()
		st((*uint32)(unsafe.Pointer(&req.result)), 0)
		cacheResumeDCache(ad)
		cacheResumeCore1ICache(a1)
		cacheResumeCore0ICache(a0)
		return
	}
	if ld(&configured) == 0 {
		// The ROM's idea of the chip (the bootloader sets it in
		// ESP-IDF): the chip's size (Size), 64 KB blocks, 4 KB
		// sectors, 256-byte pages. Without it, erases failed at once.
		romConfigParam(0, ld(&size), 64<<10, 4096, 256, 0xFFFF)
		st(&configured, 1)
	}
	romUnlock()
	b := &bounce[0]
	op := ld(&req.op)
	if op == opInstall {
		// An update: the staged image over the program, sector by
		// sector, then a reset into it. Nothing here may come from
		// flash, which is what is being replaced.
		src, dst, n := ld(&req.addr), ld(&req.dst), ld(&req.n)
		big := src+n > 16<<20 || dst+n > 16<<20
		for off := uint32(0); off < n; off += bounceSize {
			s, d := src+off, dst+off
			if big {
				setEAR(s >> 24)
			}
			romRead(s&0xFFFFFF, b, bounceSize)
			if big {
				setEAR(d >> 24)
			}
			romEraseSector((d & 0xFFFFFF) / 4096)
			romWrite(d&0xFFFFFF, b, bounceSize)
		}
		if big {
			setEAR(0) // the ROM boots with 3-byte reads
		}
		softwareReset()
		for {
		}
	}
	addr, n := ld(&req.addr), ld(&req.n)
	var r int32
	hi := addr >> 24
	if hi != 0 && !setEAR(hi) {
		r = -4
	} else {
		a := addr & 0xFFFFFF
		switch op {
		case opErase:
			r = romEraseSector(a / 4096)
		case opWrite:
			r = romWrite(a, b, int32(n))
		default:
			r = romRead(a, b, int32(n))
		}
	}
	if hi != 0 && !setEAR(0) {
		r = -4
	}
	st((*uint32)(unsafe.Pointer(&req.result)), uint32(r))
	cacheResumeDCache(ad)
	cacheResumeCore1ICache(a1)
	cacheResumeCore0ICache(a0)
	// What the caches held of this flash may be stale now: only that
	// range (flash is mapped 1:1 at 0x40000000). Never the whole cache:
	// the data cache holds PSRAM lines not yet written back (the heap,
	// goroutine stacks), and invalidating them lost a return address.
	if op != opRead {
		cacheInvalidateAddr(0x1F, 0x40000000+addr, n)
	}
}

// onStack calls run with sp on runStack, from SRAM. The assembly keeps
// every register it touches (the compiler is told of none), t0 and t1 on
// the caller's stack while the caches are still on, the rest on
// runStack; run's address comes in through the caller's stack too, so
// that no input register is overwritten before it is read.
//
//go:section .iram.s31.flash
func onStack() {
	riscv.AsmFull(`
		addi sp, sp, -16
		sw {top}, 8(sp)
		sw {fn}, 12(sp)
		sw t0, 0(sp)
		sw t1, 4(sp)
		lw t1, 8(sp)
		mv t0, sp
		mv sp, t1
		addi sp, sp, -64
		sw t0, 0(sp)
		sw ra, 4(sp)
		lw ra, 12(t0)
		sw a0, 8(sp)
		sw a1, 12(sp)
		sw a2, 16(sp)
		sw a3, 20(sp)
		sw a4, 24(sp)
		sw a5, 28(sp)
		sw a6, 32(sp)
		sw a7, 36(sp)
		sw t2, 40(sp)
		sw t3, 44(sp)
		sw t4, 48(sp)
		sw t5, 52(sp)
		sw t6, 56(sp)
		jalr ra, 0(ra)
		lw ra, 4(sp)
		lw a0, 8(sp)
		lw a1, 12(sp)
		lw a2, 16(sp)
		lw a3, 20(sp)
		lw a4, 24(sp)
		lw a5, 28(sp)
		lw a6, 32(sp)
		lw a7, 36(sp)
		lw t2, 40(sp)
		lw t3, 44(sp)
		lw t4, 48(sp)
		lw t5, 52(sp)
		lw t6, 56(sp)
		lw t0, 0(sp)
		mv sp, t0
		lw t1, 4(sp)
		lw t0, 0(sp)
		addi sp, sp, 16
	`, map[string]interface{}{
		"top": uintptr(unsafe.Pointer(&runStack)) + uintptr(len(runStack)),
		"fn":  runAddr(),
	})
}

// runAddr is run's address (TinyGo's func value: context, then the
// function; run takes no context).
//
//go:section .iram.s31.flash
func runAddr() uintptr {
	f := run
	return (*[2]uintptr)(unsafe.Pointer(&f))[1]
}

//go:section .iram.s31.flash
func intsOff() uintptr { return riscv.AsmFull("csrrci {}, mstatus, 8", nil) }

//go:section .iram.s31.flash
func intsRestore(m uintptr) {
	riscv.AsmFull("csrs mstatus, {m}", map[string]interface{}{"m": m & 8})
}

// parkOther asks the other core to park and waits for it, ~100 ms at
// most; interrupts are off.
//
//go:section .iram.s31.flash
func parkOther() bool {
	st(&release, 0)
	st(&parkReq, 1)
	flashKick()
	for i := uint32(0); ld(&parked) == 0; i++ {
		if i > 30000000 {
			st(&parkReq, 0)
			return false
		}
	}
	return true
}

// do runs one operation; data (write) is already in bounce. Called with
// interrupts on; returns the ROM's result (0: fine), or -2 if the other
// core didn't park.
//
//go:section .iram.s31.flash
func do(op, addr, n uint32, withPark bool) int32 {
	m := intsOff()
	if withPark && !parkOther() {
		intsRestore(m)
		return -2
	}
	st(&req.op, op)
	st(&req.addr, addr)
	st(&req.n, n)
	onStack()
	if withPark {
		st(&parkReq, 0)
		st(&release, 1)
		for ld(&parked) != 0 {
		}
	}
	intsRestore(m)
	return int32(ld((*uint32)(unsafe.Pointer(&req.result))))
}

// cReadID reads the chip's JEDEC ID and SFDP density (readID).
func cReadID(withPark bool) int32 { return do(opID, 0, 0, withPark) }

func cErase(addr uint32, withPark bool) int32 { return do(opErase, addr, 4096, withPark) }

// cWrite writes n bytes (a multiple of 4, at most 4096) from src, copied
// to the bounce buffer first.
func cWrite(addr uint32, src *byte, n uint32, withPark bool) int32 {
	if n > bounceSize || n%4 != 0 || addr%4 != 0 {
		return -3
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(&bounce)), n), unsafe.Slice(src, n))
	return do(opWrite, addr, n, withPark)
}

// cRead reads n bytes (a multiple of 4, at most 4096) into dst.
func cRead(addr uint32, dst *byte, n uint32, withPark bool) int32 {
	if n > bounceSize || n%4 != 0 || addr%4 != 0 {
		return -3
	}
	r := do(opRead, addr, n, withPark)
	copy(unsafe.Slice(dst, n), unsafe.Slice((*byte)(unsafe.Pointer(&bounce)), n))
	return r
}

// cInstall copies n bytes (whole sectors) from src to dst in flash, then
// resets the chip; it doesn't return. The other core stays parked and
// TIMG0's watchdog is stopped first: the copy takes seconds.
func cInstall(src, dst, n uint32, withPark bool) {
	wdt := (*uint32)(unsafe.Pointer(uintptr(0x20580048)))  // TIMG0 WDTCONFIG0
	wkey := (*uint32)(unsafe.Pointer(uintptr(0x20580064))) // WDTWPROTECT
	st(wkey, 0x50D83AA1)
	st(wdt, 0)
	st(wkey, 0)
	intsOff()
	if withPark {
		parkOther()
	}
	st(&req.op, opInstall)
	st(&req.addr, src)
	st(&req.dst, dst)
	st(&req.n, (n+bounceSize-1)/bounceSize*bounceSize)
	onStack()
	for {
	}
}
