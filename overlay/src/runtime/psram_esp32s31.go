// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause
// Register sequences ported from esp-hal (https://github.com/esp-rs/esp-hal),
// Copyright 2021 esp-rs: SPDX-License-Identifier: MIT OR Apache-2.0

//go:build esp32s31

package runtime

// The in-package PSRAM (the S31-Zero N16R16: 16 MB AP Memory octal
// DDR PSRAM) and the GC heap in it.
//
// The bring-up sequence is a port of esp-hal's S31 PSRAM driver
// (esp-hal/src/psram/esp32s31.rs and psram/oct_hex.rs, MIT OR
// Apache-2.0, Espressif Systems and the esp-rs contributors), with the MPLL
// and PSRAM PHY LDO set-up from its clock tree (soc/esp32s31/clocks.rs:
// enable_mpll_clk_impl, set_mpll_power, set_mpll_frequency,
// psram_phy_ldo_init; PsramInstance's function clock). Register addresses
// and fields are ESP-IDF's (Apache-2.0 OR MIT): soc/esp32s31/register/soc
// spi_mem_s_reg.h (PSRAM_MSPI0, "MEMSPI2" in esp-pacs), spi1_mem_s_reg.h
// (PSRAM_MSPI1, "MEMSPI3"), iomux_mspi_pin_reg.h, hp_sys_clkrst_reg.h,
// pmu_reg.h, lp_clkrst_reg.h, hp_alive_sys_reg.h, ext_mem_defs.h, and
// esp_hal_mspi/esp32s31/include/hal/psram_ctrlr_ll.h.
//
// A program asks for it by defining s31_psram_config (package psramheap
// does, or see examples/psram); without that, nothing here touches the
// hardware and the heap stays in SRAM. The runtime calls it from main,
// before the heap exists: after the clocks, before run(). If anything
// fails, the heap stays in SRAM and PSRAMStatus says why.
//
// What runs while the MSPI clocks, the MPLL and the PSRAM controller
// change is placed in SRAM (section .iram.s31, see the linker scripts),
// with interrupts off: esp-hal marks init_psram #[ram] because changing
// the memory SPI/cache set-up while executing from flash can hang. Those
// functions call only each other and the ROM, use no tables in .rodata
// (no switch statements, no composite literals) and no memcpy, and keep
// their state in globals (in SRAM; a local whose address went to the ROM
// would escape to a heap that doesn't exist yet). tools/checkiram
// checks the built ELF for calls or address loads out of them into flash.

import (
	"device/riscv"
	"runtime/volatile"
	"unsafe"
)

const (
	extmemOrigin = 0x50000000 // SOC_MMU_PSRAM_VADDR_BASE (esp-metadata psram.extmem_origin)
	mmuPageSize  = 0x10000    // SOC_MMU_PAGE_SIZE
	mmuEntries   = 1024       // SOC_MMU_ENTRY_NUM

	hpSysClkrstBase = 0x20587000 // DR_REG_HP_SYS_CLKRST_BASE
	hpAliveSysBase  = 0x20589000 // DR_REG_HP_ALIVE_SYS_BASE
	lpAonClkrstBase = 0x20701000 // DR_REG_LP_AONCLKRST_BASE
	psramMSPI0Base  = 0x20502000 // DR_REG_PSRAM_MSPI0_BASE: the cache's (AXI) side
	psramMSPI1Base  = 0x20503000 // DR_REG_PSRAM_MSPI1_BASE: direct commands
	iomuxMSPIBase   = 0x20584000 // DR_REG_IOMUX_MSPI_PIN_BASE

	// MPLL frequency (esp-hal's CpuClock presets all use MpllClkConfig::_400).
	mpllMHz = 400
	xtalMHz = 40

	cacheMapL1DCache = 1 << 4 // CACHE_MAP_L1_DCACHE
)

// HP_SYS_CLKRST.PSRAM_CTRL0 (0x68).
const (
	psramCtrl0              = hpSysClkrstBase + 0x68
	psramSysClkEn           = 1 << 0
	psramAXIRstEn           = 1 << 1
	psramAPBRstEn           = 1 << 2
	psramClkSrcShift        = 5 // 2 bits: 0 XTAL, 1 MPLL, 2 CPLL
	psramPLLClkEn           = 1 << 7
	psramCoreClkEn          = 1 << 8
	flashCtrl0              = hpSysClkrstBase + 0x64 // FLASH_CTRL0: diagnostics only
	anaPLLCtrl0             = hpSysClkrstBase + 0x174
	mspiCalEnd              = 1 << 8
	mspiCalStop             = 1 << 9
	ref500MCtrl0            = hpSysClkrstBase + 0x178 // bit 0: 25/50 MHz refs from the MPLL
	ref50MCtrl0             = hpSysClkrstBase + 0x194 // div_num 7:0
	ref25MCtrl0             = hpSysClkrstBase + 0x198 // div_num 7:0
	hpClkCtrl               = hpAliveSysBase + 0x0
	hpMPLL500MClkEn         = 1 << 31
	lpMSPIDiv               = lpAonClkrstBase + 0x54 // MSPI_DIV: ref_div 2:0, fb_div 7:3
	lpMSPIFbDivShift        = 3
	pmuHPActiveCkPwr        = pmuBase + 0x1c  // HP_ACTIVE_HP_CK_POWER
	pmuImmHPCkPower1        = pmuBase + 0xf4  // IMM_HP_CK_POWER_1 (write-trigger bits)
	pmuPSRAMCfg             = pmuBase + 0x1e8 // PSRAM_CFG: psram_xpd bit 31
	pmuExtLDOCtrl           = pmuBase + 0x218 // EXT_LDO_CTRL
	extLDOTieHigh           = 1 << 0
	extLDOEnVdet            = 1 << 1
	extCurLim               = 1 << 2
	extLDOMulShift          = 3    // 5:3
	extLDODrefShift         = 6    // 9:6
	mpllRegI2C              = 0x0B // REGI2C_MPLL
	mpllIRCalReg            = 1    // ext_cap 1:0, enx_cap 2
	mpllDHRefReg            = 3    // dhref 5:4
	ldoDref1800, ldoMul1800 = 6, 5 // esp-hal ldo_voltage_to_params(1800): vref_20 16 x (4+5) x 12.5 = 1800 mV
)

// The pmuHPActiveCkPwr/pmuImmHPCkPower1 offsets: esp.PMU.HP_ACTIVE_HP_CK_POWER
// and IMM_HP_CK_POWER_1 (pmu_reg.h PMU_HP_ACTIVE_HP_CK_POWER_REG 0x1c,
// PMU_IMM_HP_CK_POWER_1_REG 0xf4). Bits (esp-pacs _pmu.yml).
const (
	ckPwrXPDMPLLI2C         = 1 << 26
	ckPwrXPDMPLL            = 1 << 30
	immTieHighGlobalMPLLICG = 1 << 22
	immTieHighXPDMPLLI2C    = 1 << 26
	immTieHighXPDMPLL       = 1 << 30
)

// PSRAM_MSPI0 (SPI_MEM_S_*) registers.
const (
	m2Ctrl1       = psramMSPI0Base + 0x0c // ar_splice_en 25, aw_splice_en 26
	m2CacheFctrl  = psramMSPI0Base + 0x3c // axi_req_en 0, close_axi_inf_en 31
	m2CacheSctrl  = psramMSPI0Base + 0x40
	m2SramCmd     = psramMSPI0Base + 0x44
	m2SramDrdCmd  = psramMSPI0Base + 0x48
	m2SramDwrCmd  = psramMSPI0Base + 0x4c
	m2SramClk     = psramMSPI0Base + 0x50
	m2SmemDDR     = psramMSPI0Base + 0xd8  // en 0, var_dummy 1, rdat_swp 2, wdat_swp 3
	m2TimingCali  = psramMSPI0Base + 0x180 // dll_timing_cali 5
	m2SmemTimCali = psramMSPI0Base + 0x190 // smem dll_timing_cali 5
	m2SmemAC      = psramMSPI0Base + 0x1a0
	m2MMUContent  = psramMSPI0Base + 0x37c
	m2MMUIndex    = psramMSPI0Base + 0x380

	m3Cmd   = psramMSPI1Base + 0x00 // usr 18
	m3Clock = psramMSPI1Base + 0x14
	m3Misc  = psramMSPI1Base + 0x34 // cs0_dis 0, cs1_dis 1
	m3W0    = psramMSPI1Base + 0x58

	mmuAccessPSRAM = 1 << 10 // SOC_MMU_ACCESS_PSRAM
	mmuPSRAMValid  = 1 << 11 // SOC_MMU_PSRAM_VALID
)

// The PSRAM's mode registers (AP Memory octal PSRAM, through PSRAM_MSPI1).
const (
	mrAddrMR0        = 0x0
	mrAddrMR4        = 0x4
	mrAddrMR8        = 0x8
	romSPIPSRAM      = 3 // PSRAM_CTRLR_LL_MSPI_ID_3
	romSPIOPIDTRMode = 7 // ESP_ROM_SPIFLASH_OPI_DTR_MODE
	psramRegReadCmd  = 0x4040
	psramRegWriteCmd = 0xC0C0
)

// psramTiming is esp-hal's PsramTimingParams (MPLL source).
type psramTiming struct {
	mhz      uint32 // bus clock; divides mpllMHz
	div      uint32 // mpllMHz / mhz
	mr0RL    uint32 // MR0 read latency field
	mr4WL    uint32 // MR4 write latency field
	rdDummy  uint32 // cache reads: dummy bits - 1
	wrDummy  uint32 // cache writes: dummy bits - 1
	regDummy uint32 // register reads (MSPI1)
}

// psramTimingFor gives esp-hal's preset for a bus clock (only those the
// 400 MHz MPLL divides: 20, 80, 200 MHz; 125 and 250 need other MPLL rates).
func psramTimingFor(mhz uint32) (psramTiming, bool) {
	if mhz == 20 || mhz == 80 {
		return psramTiming{mhz: mhz, div: mpllMHz / mhz, mr0RL: 2, mr4WL: 2, rdDummy: 17, wrDummy: 7, regDummy: 8}, true
	}
	if mhz == 200 {
		return psramTiming{mhz: mhz, div: mpllMHz / mhz, mr0RL: 4, mr4WL: 1, rdDummy: 25, wrDummy: 11, regDummy: 12}, true
	}
	return psramTiming{}, false
}

// What the bring-up found (bring-up diagnostics; PSRAMInfo).
var (
	psramSize       uintptr
	psramMHz        uint32
	psramStatus     string // "" when the heap is in PSRAM
	psramMR         [10]uint8
	psramStep       uint32 // the step psramHW reached (or failed in)
	psramFlashClk   uint32 // HP_SYS_CLKRST.FLASH_CTRL0 before we started
	psramMemtestErr uint32 // boot memtest: bad words (^0: not run)
	psramMemtestBad uintptr
	sramSpareStart  uintptr // the SRAM the heap would have had
	sramSpareEnd    uintptr

	// For psramHW and the ROM: globals, so that nothing escapes to the
	// heap (there is none yet) and everything is in SRAM.
	psramT     psramTiming
	psramCmd   romSPICmd
	psramCmdA  uint32
	psramCmdTx uint32
	psramCmdRx uint32
)

// esp_rom_spi_cmd_t (rom/opi_flash.h).
type romSPICmd struct {
	cmd         uint16
	cmdBitLen   uint16
	addr        *uint32
	addrBitLen  uint32
	txData      *uint32
	txBitLen    uint32
	rxData      *uint32
	rxBitLen    uint32
	dummyBitLen uint32
}

//export esp_rom_spi_set_op_mode
func romSPISetOpMode(spiNum int32, mode uint32)

//export esp_rom_spi_cmd_config
func romSPICmdConfig(spiNum int32, cmd *romSPICmd)

//export Cache_Invalidate_Addr
func cacheInvalidateAddr(cacheMap, addr, size uint32)

//export Cache_WriteBack_Addr
func cacheWriteBackAddr(cacheMap, addr, size uint32)

//export ets_delay_us
func etsDelayUs(us uint32)

// s31_psram_config is the program's request: 0 leaves PSRAM alone (the
// weak default in esp32s31-start.S); otherwise bits 15:0 are the PSRAM
// clock in MHz (20, 80 or 200), bits 30:16 the heap size in MB (0: all
// of it) and bit 31 asks for a boot memory test of the whole PSRAM
// (destructive, before the heap is there; PSRAMMemtest). It runs before
// the heap and package initialisation: it must only return a constant.
//
//export s31_psram_config
func psramConfig() uint32

// PSRAMConfig builds s31_psram_config's value.
func PSRAMConfig(mhz, heapMB uint32, memtest bool) uint32 {
	v := mhz&0xFFFF | (heapMB&0x7FFF)<<16
	if memtest {
		v |= 1 << 31
	}
	return v
}

// initPSRAM brings the PSRAM up if the program asked for it and moves
// the heap there. Called from main before run(): no heap, no scheduler.
func initPSRAM() {
	sramSpareStart, sramSpareEnd = heapStart, heapEnd
	cfg := psramConfig()
	if cfg == 0 {
		psramStatus = "not requested (no s31_psram_config)"
		return
	}
	psramMemtestErr = ^uint32(0)
	t, ok := psramTimingFor(cfg & 0xFFFF)
	if !ok {
		psramFail("unsupported clock (20, 80 or 200 MHz)")
		return
	}
	psramT = t
	psramFlashClk = reg32(flashCtrl0).Get()

	mask := riscv.DisableInterrupts()
	err := psramHW()
	riscv.EnableInterrupts(mask)
	if err != 0 {
		psramFail(psramErrText(err))
		return
	}
	size := psramSizeFromMR2(psramMR[2])
	if size == 0 {
		psramFail("unknown density in MR2")
		return
	}
	mask = riscv.DisableInterrupts()
	psramMap(uint32(size))
	riscv.EnableInterrupts(mask)
	psramSize = size
	psramMHz = t.mhz

	psramPMA(uint32(size))
	// Is it there, and is it as big as MR2 says? Three words through the
	// cache to the chip and back: start, middle (an alias of the start if
	// it were half as big), end.
	if !psramProbe(extmemOrigin, extmemOrigin+size/2, extmemOrigin+size-4) {
		psramFail("readback mismatch after init")
		return
	}
	if cfg&(1<<31) != 0 {
		psramMemtest(size)
		if psramMemtestErr != 0 {
			psramFail("boot memtest found errors")
			return
		}
	}

	heap := size
	if mb := uintptr(cfg>>16) & 0x7FFF; mb != 0 && mb<<20 < size {
		heap = mb << 20
	}
	heapStart = extmemOrigin
	heapEnd = extmemOrigin + heap
	psramStatus = ""
	print("psram: ", uint32(size>>20), " MB at ", t.mhz, " MHz, heap 0x")
	printhexu32(uint32(heapStart))
	print("-0x")
	printhexu32(uint32(heapEnd))
	print("\r\n")
}

func psramFail(why string) {
	psramStatus = why
	print("psram: off, heap stays in SRAM: ", why, " (step ", psramStep, ")\r\n")
}

func psramErrText(err uint32) string {
	if err == 1 {
		return "MPLL calibration never ended"
	}
	if err == 2 {
		return "PSRAM register command timed out"
	}
	return "error"
}

// psramSizeFromMR2 is oct_hex.rs psram_detect_size (MR2 density), without
// its 32 MB guess for unknown values.
func psramSizeFromMR2(mr2 uint8) uintptr {
	switch mr2 & 7 {
	case 1:
		return 4 << 20 // 32 Mbit
	case 3:
		return 8 << 20 // 64 Mbit
	case 5:
		return 16 << 20 // 128 Mbit
	case 6:
		return 64 << 20 // 512 Mbit
	case 7:
		return 32 << 20 // 256 Mbit
	}
	return 0
}

// PSRAMInfo reports the PSRAM bring-up: where it is mapped, its size (0:
// off), clock, and why it is off ("" when the heap is in it); mr holds
// mode registers 0-9 as read at start-up (MR1 is the vendor ID, 0x0D for
// AP Memory; MR2 the density).
func PSRAMInfo() (base, size uintptr, mhz uint32, status string, mr [10]uint8) {
	return extmemOrigin, psramSize, psramMHz, psramStatus, psramMR
}

// PSRAMMemtest reports the boot memtest: bad words and the first bad
// address (errors ^0: not run).
func PSRAMMemtest() (errors uint32, firstBad uintptr) { return psramMemtestErr, psramMemtestBad }

// HeapBounds is the GC heap's range.
func HeapBounds() (start, end uintptr) { return heapStart, heapEnd }

// SpareSRAM is the SRAM the heap would have had: free for a program's own
// use (buffers that must be in SRAM) once the heap is in PSRAM; empty
// otherwise.
func SpareSRAM() (start, end uintptr) {
	if heapStart == extmemOrigin {
		return sramSpareStart, sramSpareEnd
	}
	return 0, 0
}

// PSRAMFlashClock is HP_SYS_CLKRST.FLASH_CTRL0 as the ROM left it
// (bring-up: the flash clock source is bits 6:5).
func PSRAMFlashClock() uint32 { return psramFlashClk }

// psramMemtest writes one word per 32 bytes over the whole PSRAM (its
// address, scrambled), then reads them back. Writes reach the chip as the
// cache evicts; the last lines are written back and everything is
// invalidated before the reads, so every read comes from the chip.
func psramMemtest(size uintptr) {
	errs := uint32(0)
	for a := uintptr(extmemOrigin); a < extmemOrigin+size; a += 32 {
		*(*uint32)(unsafe.Pointer(a)) = uint32(a) ^ 0xA5C3E1F7
	}
	psramSync(extmemOrigin, uint32(size))
	for a := uintptr(extmemOrigin); a < extmemOrigin+size; a += 32 {
		if *(*uint32)(unsafe.Pointer(a)) != uint32(a)^0xA5C3E1F7 {
			if errs == 0 {
				psramMemtestBad = a
			}
			errs++
		}
	}
	psramMemtestErr = errs
}

// PSRAMSync writes the data cache back to the PSRAM and drops it for
// [addr, addr+size): the next reads come from the chip (tests).
func PSRAMSync(addr uintptr, size uint32) { psramSync(addr, size) }

// Register access for the SRAM code: volatile loads and stores (compiler
// intrinsics), in SRAM themselves in case they are not inlined.
// (volatile.Register32's methods were not always inlined into SRAM code:
// a call into flash, tools/checkiram.)

//go:section .iram.s31
func ioRead(a uintptr) uint32 { return volatile.LoadUint32((*uint32)(unsafe.Pointer(a))) }

//go:section .iram.s31
func ioWrite(a uintptr, v uint32) { volatile.StoreUint32((*uint32)(unsafe.Pointer(a)), v) }

//go:section .iram.s31
func ioModify(a uintptr, clear, set uint32) { ioWrite(a, ioRead(a)&^clear|set) }

//go:section .iram.s31
//go:noinline
func psramSync(addr uintptr, size uint32) {
	cacheWriteBackAddr(cacheMapL1DCache, uint32(addr), size)
	cacheInvalidateAddr(cacheMapL1DCache, uint32(addr), size)
}

// psramProbe writes a word at a, b and c (the caller gives the start,
// middle and last word), writes them back, drops them from the cache and
// reads them from the chip.
//
//go:section .iram.s31
//go:noinline
func psramProbe(a, b, c uintptr) bool {
	ioWrite(a, 0x5A5A1234)
	ioWrite(b, 0xA5A5CDEF)
	ioWrite(c, 0x0F1E2D3C)
	for _, x := range [3]uintptr{a, b, c} {
		cacheWriteBackAddr(cacheMapL1DCache, uint32(x)&^63, 64)
		cacheInvalidateAddr(cacheMapL1DCache, uint32(x)&^63, 64)
	}
	return ioRead(a) == 0x5A5A1234 && ioRead(b) == 0xA5A5CDEF && ioRead(c) == 0x0F1E2D3C
}

// psramHW is esp-hal init_psram up to the size detection and the MSPI0
// (cache side) set-up; psramMap maps it. Returns 0, or 1 (MPLL
// calibration timeout) or 2 (a PSRAM command timed out). psramStep says
// how far it got.
//
//go:section .iram.s31
//go:noinline
func psramHW() uint32 {
	// The module's bus clock on, and a reset of its AXI and APB sides
	// (enable_psram_mspi, reset_psram_mspi).
	psramStep = 1
	ioModify(psramCtrl0, 0, psramSysClkEn)
	ioModify(psramCtrl0, 0, psramAXIRstEn|psramAPBRstEn)
	ioModify(psramCtrl0, psramAXIRstEn|psramAPBRstEn, 0)

	// The function clock: MPLL (configure_function_clock), then request
	// it: the MPLL on (enable_mpll_clk_impl), then the gates
	// (enable_function_clock_impl).
	psramStep = 2
	ioModify(psramCtrl0, 3<<psramClkSrcShift, 1<<psramClkSrcShift)
	if !psramMPLLOn() {
		return 1
	}
	ioModify(psramCtrl0, 0, psramPLLClkEn|psramCoreClkEn)

	// Bus clock for both controllers (set_bus_clock): MPLL / mhz.
	psramStep = 3
	div := psramT.div       // (no division here: its zero check would call into flash)
	bits := uint32(1 << 31) // SCLK_EQU_SYSCLK
	if div > 1 {
		n := div - 1
		bits = n<<16 | (div/2-1)<<8 | n
	}
	ioWrite(m2SramClk, bits)
	ioWrite(m3Clock, bits)

	// DLL timing calibration on (enable_dll).
	ioModify(m2TimingCali, 0, 1<<5)
	ioModify(m2SmemTimCali, 0, 1<<5)

	// The PHY's pads (psram_pad_init): drive strength 2 on D, Q, WP,
	// HOLD, DQ4-7, CK, CS; DQS too, and its XPD (the DDR strobe latch).
	for off := uintptr(0x1c); off <= 0x44; off += 4 {
		if off == 0x3c { // PSRAM_DQS_0: drv 17:15, xpd 0
			ioModify(iomuxMSPIBase+off, 7<<15, 2<<15|1)
		} else { // drv 14:12
			ioModify(iomuxMSPIBase+off, 7<<12, 2<<12)
		}
	}

	// CS timing (set_cs_timing): setup and hold on, split transfers;
	// setup 4, hold 4, hold delay 3 (registers hold N-1).
	ioModify(m2SmemAC, 0x1F<<2|0x1F<<7|0x3F<<25, 1|1<<1|1<<31|3<<2|3<<7|2<<25)

	// The mode registers (init_mr_registers), through PSRAM_MSPI1.
	psramStep = 4
	mr0, mr1, ok := psramMRRead(mrAddrMR0)
	if !ok {
		return 2
	}
	mr0 = mr0&^(3|7<<2|1<<5) | (psramT.mr0RL&7)<<2 | 1<<5 // drive strength 0, read latency, fixed latency
	if !psramMRWrite(mrAddrMR0, mr0, mr1) {
		return 2
	}
	mr4, mr5, ok := psramMRRead(mrAddrMR4)
	if !ok {
		return 2
	}
	mr4 = mr4&^(7<<5) | (psramT.mr4WL&7)<<5 // write latency
	if !psramMRWrite(mrAddrMR4, mr4, mr5) {
		return 2
	}
	mr8, mr9, ok := psramMRRead(mrAddrMR8)
	if !ok {
		return 2
	}
	mr8 = mr8&^(3|1<<2|1<<3|1<<6) | 3 | 1<<3 // burst length 3, wrap type 0, rbx; not x16
	if !psramMRWrite(mrAddrMR8, mr8, mr9) {
		return 2
	}
	// Read them all back (diagnostics; MR2 is the density).
	psramStep = 5
	for a := uint32(0); a < 10; a += 2 {
		lo, hi, ok := psramMRRead(a)
		if !ok {
			return 2
		}
		// (unsafe: an index's bounds check would call into flash)
		mr := unsafe.Pointer(&psramMR)
		*(*uint8)(unsafe.Add(mr, a)) = uint8(lo)
		*(*uint8)(unsafe.Add(mr, a+1)) = uint8(hi)
	}

	// The cache's controller for octal DDR (configure_psram_mspi, after
	// ESP-IDF s_config_mspi_for_psram).
	psramStep = 6
	ioModify(m2CacheSctrl, 0x3F<<6|0x3F<<14|0x3F<<22,
		1<<0|1<<3|1<<4|1<<5| // 4-byte address, write and read dummies, read command
			(psramT.rdDummy&0x3F)<<6|31<<14|1<<20|1<<21| // address 32 bits, write command, octal
			(psramT.wrDummy&0x3F)<<22)
	ioModify(m2SramCmd, 1<<26|1<<27, 1<<18|1<<19|1<<20|1<<21|1<<23) // octal din/dout/addr/cmd, dummy level; not hex
	ioWrite(m2SramDrdCmd, 15<<28|0x0000)                            // sync read, 16 bits
	ioWrite(m2SramDwrCmd, 15<<28|0x8080)                            // sync write, 16 bits
	ioModify(m2Ctrl1, 0, 1<<25|1<<26)                               // read/write splice
	ioModify(m2SmemDDR, 1<<2|1<<3, 1<<1|1<<0)                       // variable dummy, DDR on, no swaps
	ioModify(m2CacheFctrl, 1<<31, 1<<0)                             // AXI requests on
	psramStep = 7
	return 0
}

// psramMap maps size bytes at extmemOrigin (mmu_map_psram): PSRAM MMU
// entry i = physical page i, then invalidates the window. Like esp-hal, no
// cache suspend: nothing reads PSRAM yet.
//
//go:section .iram.s31
//go:noinline
func psramMap(size uint32) {
	pages := size / mmuPageSize
	for p := uint32(0); p < pages && p < mmuEntries; p++ {
		ioWrite(m2MMUIndex, p)
		ioWrite(m2MMUContent, p|mmuAccessPSRAM|mmuPSRAMValid)
	}
	cacheInvalidateAddr(cacheMapL1DCache, extmemOrigin, size)
}

// psramMPLLOn is esp-hal enable_mpll_clk_impl(true) at 400 MHz: the PSRAM
// PHY's LDO, the 25/50 MHz references moved to the MPLL, power, then the
// frequency with a calibration.
//
//go:section .iram.s31
func psramMPLLOn() bool {
	// psram_phy_ldo_init: 1.8 V, with the inrush limit while it settles.
	ioModify(pmuExtLDOCtrl, 0, extCurLim)
	ioModify(pmuExtLDOCtrl, 7<<extLDOMulShift|0xF<<extLDODrefShift|extLDOTieHigh,
		ldoMul1800<<extLDOMulShift|ldoDref1800<<extLDODrefShift)
	ioModify(pmuExtLDOCtrl, 0, extLDOEnVdet)
	ioModify(pmuPSRAMCfg, 0, 1<<31) // psram_xpd
	ioModify(pmuExtLDOCtrl, extCurLim, 0)
	etsDelayUs(1000)

	// PLL_F25M and PLL_F50M stay 25 and 50 MHz, from the MPLL.
	ioModify(ref25MCtrl0, 0xFF, mpllMHz/25-1)
	ioModify(ref50MCtrl0, 0xFF, mpllMHz/50-1)
	ioModify(ref500MCtrl0, 0, 1)

	// set_mpll_power(true).
	ioModify(pmuImmHPCkPower1, 0, immTieHighGlobalMPLLICG|immTieHighXPDMPLL|immTieHighXPDMPLLI2C)
	ioModify(hpClkCtrl, 0, hpMPLL500MClkEn)
	ioModify(pmuHPActiveCkPwr, 0, ckPwrXPDMPLL|ckPwrXPDMPLLI2C)

	// set_mpll_frequency(400): ESP-IDF's analog settings before each
	// calibration, then the divider with the calibration running.
	regi2cWriteField(mpllRegI2C, mpllIRCalReg, 0, 2, 3) // IR_CAL_EXT_CAP 1:0
	regi2cWriteField(mpllRegI2C, mpllIRCalReg, 2, 1, 1) // IR_CAL_ENX_CAP 2
	ioModify(lpMSPIDiv, 0x1F<<lpMSPIFbDivShift, 9<<lpMSPIFbDivShift)
	regi2cWriteField(mpllRegI2C, mpllDHRefReg, 4, 2, 3) // DHREF 5:4
	regi2cWriteField(mpllRegI2C, mpllIRCalReg, 2, 1, 0)

	ioModify(anaPLLCtrl0, mspiCalStop, 0)
	const refDiv = 1
	const fb = mpllMHz*(refDiv+1)/xtalMHz - 1 // MPLL = XTAL*(fb+1)/(ref+1)
	ioModify(lpMSPIDiv, 0x1F<<lpMSPIFbDivShift, fb<<lpMSPIFbDivShift)
	ok := false
	for i := 0; i < 1000000; i++ {
		if ioRead(anaPLLCtrl0)&mspiCalEnd != 0 {
			ok = true
			break
		}
	}
	ioModify(anaPLLCtrl0, 0, mspiCalStop)
	return ok
}

// psramMRRead reads a mode register pair (MR at addr and addr+1) through
// PSRAM_MSPI1 (mspi1_reg_read16): the ROM sets the command up, we start it
// and wait with a timeout (the ROM's esp_rom_spi_cmd_start waits for ever).
//
//go:section .iram.s31
func psramMRRead(addr uint32) (lo, hi uint32, ok bool) {
	psramCmdA = addr
	psramCmdRx = 0
	psramCmdSet(psramRegReadCmd, nil, 0, &psramCmdRx, 16, psramT.regDummy)
	romSPISetOpMode(romSPIPSRAM, romSPIOPIDTRMode)
	romSPICmdConfig(romSPIPSRAM, &psramCmd)
	if !psramKick() {
		return 0, 0, false
	}
	w := ioRead(m3W0)
	return w & 0xFF, w >> 8 & 0xFF, true
}

// psramMRWrite writes a mode register pair (mspi1_reg_write16).
//
//go:section .iram.s31
func psramMRWrite(addr, lo, hi uint32) bool {
	psramCmdA = addr
	psramCmdTx = lo&0xFF | (hi&0xFF)<<8
	psramCmdSet(psramRegWriteCmd, &psramCmdTx, 16, nil, 0, 0)
	romSPISetOpMode(romSPIPSRAM, romSPIOPIDTRMode)
	romSPICmdConfig(romSPIPSRAM, &psramCmd)
	return psramKick()
}

// psramCmdSet fills psramCmd field by field (a composite literal could
// become a memcpy from .rodata, in flash).
//
//go:section .iram.s31
func psramCmdSet(cmd uint16, tx *uint32, txBits uint32, rx *uint32, rxBits, dummy uint32) {
	c := &psramCmd
	c.cmd = cmd
	c.cmdBitLen = 16
	c.addr = &psramCmdA
	c.addrBitLen = 32
	c.txData = tx
	c.txBitLen = txBits
	c.rxData = rx
	c.rxBitLen = rxBits
	c.dummyBitLen = dummy
}

// psramKick selects the PSRAM (CS1, not CS0), starts the user command and
// waits for it (mspi1_kick_and_collect).
//
//go:section .iram.s31
func psramKick() bool {
	ioModify(m3Misc, 1<<1, 1<<0)
	ioWrite(m3Cmd, 1<<18)
	for i := 0; i < 1000000; i++ {
		if ioRead(m3Cmd)&(1<<18) == 0 {
			return true
		}
	}
	return false
}

// psramPMA lets the CPU write PSRAM. The ROM's PMA entry 15 covers
// 0x40000000-0x5FFFFFFF (flash and PSRAM) read and execute only, so the
// first store to PSRAM faults; ESP-IDF's cpu_region_protect
// reprograms the PMA with PSRAM RWX. Entry 11 (the ROM leaves 0-11 off)
// takes PSRAM as NAPOT, read and write: the lowest matching entry wins.
func psramPMA(size uint32) {
	const (
		pmaEN    = 1 << 0
		pmaW     = 1 << 3
		pmaR     = 1 << 4
		pmaNAPOT = 0xC0000000
	)
	riscv.CSR(0xBDB).Set(uintptr((extmemOrigin | (size/2 - 1)) >> 2)) // pmaaddr11
	riscv.CSR(0xBCB).Set(pmaNAPOT | pmaR | pmaW | pmaEN)              // pmacfg11
	riscv.Asm("fence")
}
