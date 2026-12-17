// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause
// Modelled on TinyGo's esp32c6 support, Copyright (c) 2018-2026
// The TinyGo Authors (BSD-3-Clause).

//go:build esp32s31

// Runtime glue for the ESP32-S31: what TinyGo's runtime asks of a chip.
// Kept out of TinyGo's tree; build.sh links it into an overlay TINYGOROOT.
// Modelled on TinyGo's esp32c6 runtime (BSD-3-Clause), with registers from
// the S31 SVD (device/esp).
//
// Time is the SYSTIMER counter (16 MHz from the 40 MHz crystal, ESP-IDF
// esp_hw_support/port/esp32s31/systimer.c), sleep waits for a SYSTIMER
// alarm interrupt (CLIC) with wfi, and output goes straight to the USB
// Serial/JTAG FIFO. The CPU runs from the CPLL (CPUMHz); core 1 can be
// started with StartCore1.

package runtime

import (
	"device/esp"
	"device/riscv"
	"runtime/interrupt"
	"runtime/volatile"
	"unsafe"
)

// SYSTIMER ticks: 16 per microsecond.
func nanosecondsToTicks(ns int64) timeUnit { return timeUnit(ns * 2 / 125) }
func ticksToNanoseconds(t timeUnit) int64  { return int64(t) * 125 / 2 }

//go:extern handleInterruptASM
var handleInterruptASM [0]uintptr

// main is called by _start (start.S) with our stack and gp set up.
//
//export main
func main() {
	disableWatchdogs()
	openAccess()
	clearbss()
	// The startup code set mtvec already; again, in case something
	// (a ROM call) changed it.
	riscv.MTVEC.Set(uintptr(unsafe.Pointer(&handleInterruptASM)))
	initTimer()
	initAnalogI2C()
	pmuInit()
	initClocks()
	initPSRAM() // moves the heap to PSRAM if the program asked (psram_esp32s31.go)
	run()
	exit(0)
}

// initPMUActive applies the PMU's HP active state as esp-hal's
// HpSystemInit::active does (ESP-IDF PMU_HP_ACTIVE_*_CONFIG_DEFAULT): the
// modem's clock-gating code 2, the baseband, CPLL and BBPLL (and their
// I2C) powered (the ROM leaves these set already), then the PMU's
// "update" bits. Without the clock-gate update (IMM_SLEEP_SYSCLK) the
// radio's PHY calibration never ends.
func initPMUActive() {
	p := esp.PMU
	p.HP_ACTIVE_ICG_MODEM.Set(p.HP_ACTIVE_ICG_MODEM.Get()&^(3<<30) | 2<<30)
	p.HP_ACTIVE_HP_CK_POWER.SetBits(1<<22 | 1<<23 | 1<<24 | 1<<27 | 1<<28) // bb_i2c, cpll_i2c, bbpll_i2c, cpll, bbpll
	p.IMM_MODEM_ICG.Set(esp.PMU_IMM_MODEM_ICG_UPDATE_DIG_ICG_MODEM_EN_Msk)
	// Note: with this applied, both cores in wfi at once leaves core 0's
	// timer unable to wake it (kernel.IdleWFI). WAIT_MODE_FORCE_ON in
	// HP_CPU_WAITI_CONF didn't change that.
	p.IMM_SLEEP_SYSCLK.Set(esp.PMU_IMM_SLEEP_SYSCLK_UPDATE_DIG_ICG_SWITCH_Msk)
}

// initAnalogI2C powers the analog peripheral I2C and releases its reset
// (esp-hal rtc init, ESP-IDF pmu_init): the radio's PHY reaches its analog
// blocks through it. The ROM leaves it off.
func initAnalogI2C() {
	pwr := (*volatile.Register32)(unsafe.Pointer(uintptr(unsafe.Pointer(esp.PMU)) + 0x208)) // ANA_PERI_PWR_CTRL
	const xpd, rstb = 1 << 30, 1 << 31
	pwr.ClearBits(rstb)
	for t := ticks() + 16; ticks() < t; { // 1 µs
	}
	pwr.SetBits(xpd | rstb)
}

// openAccess is esp-hal's S31 pre_init: the access-path filters (APM)
// off, and every peripheral's permission (PMS) open to every security
// mode, as ESP-IDF's bootloader leaves them (bootloader_init_mem; esp-hal
// calls it a bring-up fix, ESP-IDF IDF-14620). The ROM leaves them closed:
// the radio's PHY calibration stopped for good without this.
func openAccess() {
	esp.LP_APM.FUNC_CTRL.Set(0)
	esp.HP_APM.FUNC_CTRL.Set(0)
	esp.HP_MEM_APM.FUNC_CTRL.Set(0)
	open := func(base, end uintptr) {
		for off := uintptr(0); off <= end; off += 4 {
			(*volatile.Register32)(unsafe.Pointer(base + off)).Set(0xFF)
		}
	}
	open(uintptr(unsafe.Pointer(esp.LP_PERI_PMS)), 0x70)
	open(uintptr(unsafe.Pointer(esp.HP_PERI0_PMS)), 0x78)
	open(uintptr(unsafe.Pointer(esp.HP_PERI1_PMS)), 0x98)
}

// disableWatchdogs stops the watchdogs the ROM may have armed for the
// boot (the RTC and super watchdogs and both timer groups'). They might
// come back later, fed by the scheduler.
func disableWatchdogs() {
	const wkey = 0x50D83AA1 // write-protect key, all of them
	esp.TIMG0.WDTWPROTECT.Set(wkey)
	esp.TIMG0.WDTCONFIG0.Set(0)
	esp.TIMG0.WDTWPROTECT.Set(0)
	esp.TIMG1.WDTWPROTECT.Set(wkey)
	esp.TIMG1.WDTCONFIG0.Set(0)
	esp.TIMG1.WDTWPROTECT.Set(0)

	esp.LP_WDT.WPROTECT.Set(wkey)
	esp.LP_WDT.CONFIG0.Set(0)
	esp.LP_WDT.WPROTECT.Set(0)

	esp.LP_WDT.SWD_WPROTECT.Set(wkey)
	esp.LP_WDT.SWD_CONFIG.SetBits(esp.RTC_WDT_SWD_CONFIG_SWD_DISABLE)
	esp.LP_WDT.SWD_WPROTECT.Set(0)
}

// clearbss zeroes .bss (_sbss/_ebss: runtime_tinygoriscv.go). .data needs nothing: the ROM loaded it in place.
func clearbss() {
	ptr := unsafe.Pointer(&_sbss)
	for ptr != unsafe.Pointer(&_ebss) {
		*(*uint32)(ptr) = 0
		ptr = unsafe.Add(ptr, 4)
	}
}

// initTimer makes sure SYSTIMER unit 0 counts: bus and function clocks on,
// crystal as the source, the unit enabled. It never resets the counter
// (the ROM and later the radio blobs use the same timer).
func initTimer() {
	esp.HP_SYS_CLKRST.SYSTIMER_CTRL0.SetBits(esp.HP_SYS_CLKRST_SYSTIMER_CTRL0_REG_SYSTIMER_APB_CLK_EN |
		esp.HP_SYS_CLKRST_SYSTIMER_CTRL0_REG_SYSTIMER_CLK_EN)
	esp.HP_SYS_CLKRST.SYSTIMER_CTRL0.ClearBits(esp.HP_SYS_CLKRST_SYSTIMER_CTRL0_REG_SYSTIMER_CLK_SRC_SEL)
	esp.SYSTIMER.CONF.SetBits(esp.SYSTIMER_CONF_CLK_EN | esp.SYSTIMER_CONF_TIMER_UNIT0_WORK_EN)

	// Sleeping: SYSTIMER target 0 (alarm) through the interrupt matrix
	// (source 33) to CLIC line timerLine, so sleepTicks waits with wfi.
	// Addresses: esp-pacs esp32s31 patches (INTERRUPT_CORE0 0x20585000,
	// CLIC 0x10800000), ESP-IDF clic_reg.h.
	esp.SYSTIMER.TARGET0_CONF.Set(0) // one shot, from unit 0
	esp.SYSTIMER.INT_ENA.SetBits(1)  // TARGET0
	reg32(intMatrixCore0 + 33*4).Set(timerLine)
	cfg := reg32(clicConfig)
	cfg.Set(cfg.Get()&^(0xF<<1) | 3<<1) // 3 level bits, as esp-hal
	reg32(clicCtrl + 4*timerLine).Set(1<<8 | 3<<22 | 0xFF<<24)
	mintthresh.Set(0)
	riscv.MSTATUS.SetBits(1 << 3) // MIE
}

// CPUMHz is the CPU's clock after initClocks: the CPLL divided by
// cpuDiv+1. The CPLL runs at 300 MHz on this chip (HP_CPLL_300M_CLK_EN;
// measured 150 MHz at cpuDiv 1), not esp-hal's 320.
const CPUMHz = 300 / (cpuDiv + 1)

const cpuDiv = 0 // 300 MHz

// initClocks moves the CPU from the crystal (40 MHz, as the ROM leaves it)
// to the CPLL, as esp-hal's 160/320 MHz presets (soc/esp32s31/clocks.rs):
// power the PLL, calibrate it, then set the dividers and the root clock
// in one bus-clock update. The flash controller keeps its own source.
// The PMU bits are single bits (esp-pacs' _pmu.yml patch), not the 4-bit
// fields of the raw SVD our register package comes from.
func initClocks() {
	const (
		immGlobalPLLICG = 1 << 19
		xpdPLLI2C       = 1 << 23
		xpdPLL          = 1 << 27
	)
	esp.PMU.IMM_HP_CK_POWER_1.SetBits(xpdPLL | xpdPLLI2C)
	esp.PMU.IMM_HP_CK_POWER_1.SetBits(immGlobalPLLICG)
	esp.HP_ALIVE_SYS.HP_CLK_CTRL.SetBits(esp.HP_ALIVE_SYS_HP_CLK_CTRL_HP_CPLL_300M_CLK_EN)
	esp.PMU.HP_ACTIVE_HP_CK_POWER.SetBits(xpdPLL | xpdPLLI2C)

	// Calibration: start, wait for the end, 10 µs, stop.
	cal := &esp.HP_SYS_CLKRST.ANA_PLL_CTRL0
	cal.ClearBits(esp.HP_SYS_CLKRST_ANA_PLL_CTRL0_REG_CPU_PLL_CAL_STOP)
	for cal.Get()&esp.HP_SYS_CLKRST_ANA_PLL_CTRL0_REG_CPU_PLL_CAL_END == 0 {
	}
	for t := ticks() + 160; ticks() < t; {
	}
	cal.SetBits(esp.HP_SYS_CLKRST_ANA_PLL_CTRL0_REG_CPU_PLL_CAL_STOP)

	c := esp.HP_SYS_CLKRST
	// CPU = CPLL/(cpuDiv+1); MEM (max 160 MHz) halves a faster CPU;
	// SYS (max ~107 MHz) and APB (max ~53 MHz) divide the CPU clock
	// (CPU/2 and /4 at 150 MHz, CPU/3 and /6 at 300).
	sysDiv, memHalf := uint32(1), uint32(0)
	if CPUMHz > 160 {
		sysDiv, memHalf = 2, 1
	}
	c.CPU_FREQ_CTRL0.Set(c.CPU_FREQ_CTRL0.Get()&^0x3FFF | cpuDiv)
	c.MEM_FREQ_CTRL0.Set(c.MEM_FREQ_CTRL0.Get()&^1 | memHalf)
	c.SYS_FREQ_CTRL0.Set(c.SYS_FREQ_CTRL0.Get()&^0x3FFF | sysDiv)
	c.APB_FREQ_CTRL0.Set(c.APB_FREQ_CTRL0.Get()&^0x3FFF | 1)
	c.SOC_CLK_SEL.Set(c.SOC_CLK_SEL.Get()&^3 | 1) // CPLL
	c.ROOT_CLK_CTRL0.SetBits(esp.HP_SYS_CLKRST_ROOT_CLK_CTRL0_REG_SOC_CLK_UPDATE)
	for c.ROOT_CLK_CTRL0.Get()&esp.HP_SYS_CLKRST_ROOT_CLK_CTRL0_REG_SOC_CLK_UPDATE != 0 {
	}
	// The ROM's delays (ets_delay_us, which the radio's PHY calibration
	// uses) count CPU cycles at the frequency it was told: tell it.
	ROMCPUMHzBefore = etsGetCPUFrequency()
	etsUpdateCPUFrequency(CPUMHz)
}

// ROMCPUMHzBefore is the CPU frequency the ROM assumed before initClocks
// told it (bring-up).
var ROMCPUMHzBefore uint32

//export ets_update_cpu_frequency
func etsUpdateCPUFrequency(mhz uint32)

//export ets_get_cpu_frequency
func etsGetCPUFrequency() uint32

const (
	intMatrixCore0 = 0x20585000 // INTERRUPT_CORE0: a map register per source
	clicConfig     = 0x10800000 // CLIC_INT_CONFIG_REG
	clicCtrl       = 0x10801000 // + 4*id: IP 0, IE 8, SHV 16, TRIG 17-18, MODE 22-23, CTL 24-31
	timerLine      = 17         // the runtime's CLIC line (external lines start at 16)
	mintthresh     = riscv.CSR(0x347)
)

func reg32(a uintptr) *volatile.Register32 { return (*volatile.Register32)(unsafe.Pointer(a)) }

// armAlarm sets SYSTIMER target 0 to at, as ESP-IDF's
// systimer_hal_set_alarm_target: off, time, load, on.
func armAlarm(at uint64) {
	esp.SYSTIMER.CONF.ClearBits(esp.SYSTIMER_CONF_TARGET0_WORK_EN)
	esp.SYSTIMER.TARGET0_HI.Set(uint32(at>>32) & 0xFFFFF)
	esp.SYSTIMER.TARGET0_LO.Set(uint32(at))
	esp.SYSTIMER.COMP0_LOAD.Set(1)
	esp.SYSTIMER.CONF.SetBits(esp.SYSTIMER_CONF_TARGET0_WORK_EN)
}

// ticks reads the SYSTIMER counter, 16 MHz. Each core has a counter
// unit of its own, so the two never share a snapshot register: core 0
// reads unit 0, core 1 unit 1, which StartCore1 loads from unit 0 (they
// then count the same clock, the second a few ticks behind). A shared
// unit needed a lock across the cores: a snapshot one core asked for
// could land between the other's request and its read, and core 0
// stopped for good while the Wi-Fi blob started on core 1.
func ticks() timeUnit {
	// Ask for a snapshot, wait until it is valid, read both halves; with
	// interrupts off: a handler taking its own snapshot in between left
	// this one waiting for ever.
	// (No defer: ticks runs before the runtime is up.)
	mask := riscv.DisableInterrupts()
	var hi, lo uint32
	if riscv.AsmFull("csrr {}, mhartid", nil) == 0 {
		esp.SYSTIMER.UNIT0_OP.Set(esp.SYSTIMER_UNIT0_OP_TIMER_UNIT0_UPDATE)
		for esp.SYSTIMER.UNIT0_OP.Get()&esp.SYSTIMER_UNIT0_OP_TIMER_UNIT0_VALUE_VALID == 0 {
		}
		hi = esp.SYSTIMER.UNIT0_VALUE_HI.Get() & 0xFFFFF // 52-bit counter
		lo = esp.SYSTIMER.UNIT0_VALUE_LO.Get()
	} else {
		esp.SYSTIMER.UNIT1_OP.Set(esp.SYSTIMER_UNIT1_OP_TIMER_UNIT1_UPDATE)
		for esp.SYSTIMER.UNIT1_OP.Get()&esp.SYSTIMER_UNIT1_OP_TIMER_UNIT1_VALUE_VALID == 0 {
		}
		hi = esp.SYSTIMER.UNIT1_VALUE_HI.Get() & 0xFFFFF
		lo = esp.SYSTIMER.UNIT1_VALUE_LO.Get()
	}
	riscv.EnableInterrupts(mask)
	return timeUnit(uint64(hi)<<32 | uint64(lo))
}

// syncUnit1 loads SYSTIMER unit 1 (core 1's) from unit 0 and starts it.
func syncUnit1() {
	t := uint64(ticks())
	esp.SYSTIMER.UNIT1_LOAD_HI.Set(uint32(t>>32) & 0xFFFFF)
	esp.SYSTIMER.UNIT1_LOAD_LO.Set(uint32(t))
	esp.SYSTIMER.UNIT1_LOAD.Set(1)
	esp.SYSTIMER.CONF.ClearBits(esp.SYSTIMER_CONF_TIMER_UNIT1_CORE0_STALL_EN | esp.SYSTIMER_CONF_TIMER_UNIT1_CORE1_STALL_EN)
	esp.SYSTIMER.CONF.SetBits(esp.SYSTIMER_CONF_TIMER_UNIT1_WORK_EN)
}

// sleepTicks waits for the alarm with wfi; very short waits spin.
func sleepTicks(d timeUnit) {
	usbFlush()
	end := ticks() + d
	if d < 16*100 { // 100 µs
		for ticks() < end {
		}
		return
	}
	armAlarm(uint64(end))
	for ticks() < end {
		riscv.Asm("wfi")
	}
}

// USB Serial/JTAG (the board's USB-C): a 64-byte IN FIFO that the host
// polls. A byte goes in EP1; WR_DONE sends what is in the FIFO. With no
// host reading (no terminal open, or no USB at all) the FIFO stays full:
// give up after a while instead of hanging the program.
const usbTimeout = 50 * 16000 // 50 ms in SYSTIMER ticks

var usbStalled bool

func putchar(c byte) {
	if !usbWaitFree() {
		return
	}
	esp.USB_DEVICE.EP1.Set(uint32(c))
	if c == '\n' {
		usbFlush()
	}
}

func usbWaitFree() bool {
	if esp.USB_DEVICE.EP1_CONF.Get()&esp.USB_SERIAL_JTAG_EP1_CONF_SERIAL_IN_EP_DATA_FREE != 0 {
		usbStalled = false
		return true
	}
	if usbStalled {
		return false // don't wait again for every byte
	}
	esp.USB_DEVICE.EP1_CONF.Set(esp.USB_SERIAL_JTAG_EP1_CONF_WR_DONE)
	start := ticks()
	for esp.USB_DEVICE.EP1_CONF.Get()&esp.USB_SERIAL_JTAG_EP1_CONF_SERIAL_IN_EP_DATA_FREE == 0 {
		if ticks()-start > usbTimeout {
			usbStalled = true
			return false
		}
	}
	return true
}

func usbFlush() {
	esp.USB_DEVICE.EP1_CONF.Set(esp.USB_SERIAL_JTAG_EP1_CONF_WR_DONE)
}

func getchar() byte {
	for buffered() == 0 {
		Gosched()
	}
	return byte(esp.USB_DEVICE.EP1.Get())
}

func buffered() int {
	if esp.USB_DEVICE.EP1_CONF.Get()&esp.USB_SERIAL_JTAG_EP1_CONF_SERIAL_OUT_EP_DATA_AVAIL != 0 {
		return 1
	}
	return 0
}

// exit and abort are TinyGo's (runtime_esp_tinygoriscv.go, since 0.45):
// a wfi loop. Panics end their message with a newline, which flushes the
// USB FIFO (putchar).

// Ticks is the SYSTIMER counter (16 MHz), safe to read from an interrupt
// handler and from the program alike.
func Ticks() uint64 { return uint64(ticks()) }

// TimerInterrupts counts the sleep alarm's interrupts (bring-up).
var TimerInterrupts uint32

// InterruptHook, set by a program, takes interrupts (the CLIC id) before
// handleInterrupt would stop on them (bring-up: the first interrupt).
var InterruptHook func(id uint32)

// handleInterrupt is called by handleInterruptASM for every trap. Stage 1
// enables no interrupts, so anything here is an exception: say which, and
// where, then stop.
//
//export handleInterrupt
func handleInterrupt() {
	cause := riscv.MCAUSE.Get()
	if cause&(1<<31) != 0 && cause&0xfff == timerLine {
		// The sleep alarm: clear it; sleepTicks checks the time. The
		// alarm is off afterwards (one shot, target passed).
		TimerInterrupts++
		esp.SYSTIMER.CONF.ClearBits(esp.SYSTIMER_CONF_TARGET0_WORK_EN)
		esp.SYSTIMER.INT_CLR.Set(1)
		return
	}
	if cause&(1<<31) != 0 {
		// An interrupt (CLIC: its id in the low 12 bits): to the
		// program's hook (InterruptHook), then back.
		if h := InterruptHook; h != nil {
			interrupt.InHandler++
			h(uint32(cause & 0xfff))
			interrupt.InHandler--
			return
		}
	}
	pc := riscv.MEPC.Get()
	tval := riscv.MTVAL.Get()
	usbStalled = false
	print("\r\nesp32s31: trap mcause=0x")
	printhexu32(uint32(cause))
	print(" mepc=0x")
	printhexu32(uint32(pc))
	print(" mtval=0x")
	printhexu32(uint32(tval))
	print("\r\n")
	abort()
}

func printhexu32(v uint32) {
	for i := 28; i >= 0; i -= 4 {
		putchar("0123456789abcdef"[(v>>i)&0xF])
	}
}

// Core 1. The ROM holds it until it is given an entry address; esp-hal's
// start_core1 (soc/esp32s31/cpu_control.rs): stall, reset if it ran,
// the address, clocks on and out of reset, unstall.

//export ets_set_appcpu_boot_addr
func etsSetAppCPUBootAddr(addr uint32)

//go:extern call_start_cpu1
var callStartCPU1 [0]uintptr

var core1Fn func()

// Cache_Enable_L1_CORE1_ICache is the ROM's: core 1's own instruction
// cache. The ROM turns on core 0's only; ESP-IDF's start-up turns on
// core 1's. Without it core 1 runs everything from flash uncached (code
// measured ~5 times slower than on core 0).
//
//export Cache_Enable_L1_CORE1_ICache
func cacheEnableL1Core1ICache(autoload uint32)

//export s31_core1_main
func core1Main() {
	cacheEnableL1Core1ICache(0)
	// The PMA is each core's own: core 1 too needs PSRAM writable
	// (else its first store to PSRAM faults, mcause 7).
	if psramSize != 0 {
		psramPMA(uint32(psramSize))
	}
	core1Fn()
}

// StartCore1 runs fn on core 1, on a 16 KB stack of its own. fn must not
// allocate, start goroutines, sleep or block: the heap and the scheduler
// are core 0's. It talks to core 0 through memory (atomics).
func StartCore1(fn func()) {
	const (
		stalled = 0x86
		running = 0xFF
		// HP_SYS_CLKRST.HPCORE1_CTRL0
		clicClkEn = 1 << 0
		cpuClkEn  = 1 << 1
		globalRst = 1 << 2
	)
	core1Fn = fn
	syncUnit1()
	stall := &esp.PMU.CPU_STALL_SW // core 1's code in bits 16-23
	stall.Set(stall.Get()&^(0xFF<<16) | stalled<<16)
	ctrl := &esp.HP_SYS_CLKRST.HPCORE1_CTRL0
	if ctrl.Get()&globalRst == 0 {
		esp.LP_AON_CLKRST.LP_AONCLKRST_HPCORE1_RESET_CTRL.SetBits(1 << 20) // sw reset
	}
	etsSetAppCPUBootAddr(uint32(uintptr(unsafe.Pointer(&callStartCPU1))))
	ctrl.Set(ctrl.Get()&^globalRst | cpuClkEn | clicClkEn)
	stall.Set(stall.Get()&^(0xFF<<16) | running<<16)
	for esp.HP_SYS.HP_CPU_CORESTALLED_ST.Get()&2 != 0 {
	}
}
