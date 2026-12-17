// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

//go:build esp32s31

package radio

// Bluetooth (Classic BR/EDR and LE): Espressif's ESP32-S31 controller
// blobs (libble_app, libbredr_app, libbtdm_common, libbtbb) behind the OS
// adapter in btosi.go, with HCI (H4 packets) to and from Go.
//
// Like the Wi-Fi adapter, everything here that the blob reaches runs on
// core 1 (blob threads, timer thread, interrupt trap): no GC heap, no
// goroutines, no println. Core 0 talks to it through two rings: HostTX
// (H4 packets to the controller, sent by BTPump on core 1) and HostRX (H4
// packets from the controller).

import (
	"device/riscv"
	"machine"
	"unsafe"

	"github.com/wieoapps/tinygo-esp32s31/kernel"
	"github.com/wieoapps/tinygo-esp32s31/ring"
)

// Controller modes (esp_bt_mode_t).
const (
	BTModeLE      = 1
	BTModeClassic = 2
	BTModeDual    = 3
)

// BTTaskPrio is the controller task's priority as the blob sees it
// (ESP-IDF ESP_TASK_BT_CONTROLLER_PRIO: configMAX_PRIORITIES - 2).
var BTTaskPrio uint8 = 23

// The adapter itself is in btosi.go.

// HCI rings between the cores (core 0 side: BTQueue, BTRecv).
var (
	HostTX, HostRX   ring.Ring
	hostTXBuf        [8 << 10]byte
	hostRXBuf        [16 << 10]byte
	btTXScratch      [1100]byte
	modemUp, btReady bool
)

// BTConfig is the controller's configuration for StartBTConfig. Zero
// fields take the defaults.
type BTConfig struct {
	// Mode is BTModeLE, BTModeClassic or BTModeDual.
	Mode uint8
	// ClassicLinks is how many Classic (BR/EDR) links the controller
	// keeps at once, 1 to 7. Default 2, ESP-IDF's.
	ClassicLinks uint8
	// ClassicTxBuffers is the controller's send buffers for Classic
	// data, shared by the links, 1 to 32: more let a host queue more
	// A2DP packets ahead. Default 4, ESP-IDF's.
	ClassicTxBuffers uint8
}

// Limits of BTConfig's Classic settings.
const (
	MaxClassicLinks     = 7
	MaxClassicTxBuffers = 32
)

// StartBT brings the Bluetooth controller up in mode (BTModeLE,
// BTModeClassic, BTModeDual) with the default configuration:
// StartBTConfig(BTConfig{Mode: mode}).
func StartBT(mode uint8) (step string, err int32) {
	return StartBTConfig(BTConfig{Mode: mode})
}

// StartBTConfig brings the Bluetooth controller up as c says, on core 1
// in a kernel thread after kernel.Run. It returns the step that failed
// and the blob's error, or "" and 0. With Wi-Fi up too (Start first),
// the two share the radio through libcoexist (coex.go).
func StartBTConfig(c BTConfig) (step string, err int32) {
	links := c.ClassicLinks
	if links == 0 {
		links = flagUint8(brACLFlag, BRACL)
	}
	txBufs := c.ClassicTxBuffers
	if txBufs == 0 {
		txBufs = flagUint8(brTxBufFlag, BRTxBuf)
	}
	if links < 1 || links > MaxClassicLinks || txBufs < 1 || txBufs > MaxClassicTxBuffers {
		return "BTConfig: Classic links or send buffers out of range", -1
	}
	initArena()
	startTimers()
	HostTX.Init(hostTXBuf[:])
	HostRX.Init(hostRXBuf[:])
	if !modemUp {
		initClocks()
		resetModem()
		modemUp = true
	}
	// Coexistence (once; Start did it if Wi-Fi came first).
	if step, err := initCoex(); err != 0 {
		return step, err
	}
	enableBTClocks(true)
	initBTLowPowerClock()
	resetBTMAC()
	enableTRNG()
	// The PHY, as ESP-IDF's btdm_lp_reset(true) does at enable; esp-radio
	// turns it on before the controller's init, and so do we.
	phyRefs++
	if phyRefs == 1 {
		EnablePhy()
	}
	if s := btInit(c.Mode, BTTaskPrio, links, txBufs); s != 0 {
		return initSteps(s), btErr
	}
	if s := btEnable(); s != 0 {
		return initSteps(s), btErr
	}
	btReady = true
	return "", 0
}

func initSteps(s int32) string {
	switch s {
	case 1:
		return "r_btdm_task_init"
	case 2:
		return "r_btdm_hci_fc_env_init"
	case 3:
		return "esp_register_ext_funcs"
	case 4:
		return "esp_ble_register_bb_funcs"
	case 5:
		return "r_ble_controller_init"
	case 6:
		return "r_esp_ble_msys_init"
	case 7:
		return "r_base_stack_initEnv"
	case 8:
		return "r_conn_stack_initEnv"
	case 9:
		return "bredr_controller_init"
	case 10:
		return "coex_init"
	case 20:
		return "r_base_stack_enable"
	case 21:
		return "r_btdm_hci_fc_enable"
	case 22:
		return "r_btdm_task_enable"
	case 23:
		return "coex_enable"
	case 99:
		return "state or mode"
	}
	return "?"
}

// BTVersion is the controller blob's compile version string.
func BTVersion() string {
	p := btVersion()
	if p == nil {
		return ""
	}
	return string(cstr(p))
}

// BTSend hands one H4 packet (type byte first) to the controller: core 1,
// thread context only. It returns 0 or a negative error (btosi.go
// s31_bt_send); the blob's own result otherwise.
func BTSend(p []byte) int32 {
	if len(p) == 0 {
		return -2
	}
	return btSend(&p[0], uint32(len(p)))
}

// BTPump is a kernel thread (core 1) that hands HostTX's packets to the
// controller.
func BTPump(uintptr) {
	crossInit()
	for {
		if !btReady {
			kernel.Sleep(10)
			continue
		}
		n := HostTX.Get(btTXScratch[:])
		if n <= 0 {
			// BTQueue kicks core 1 after each put, which gives pumpWake:
			// a packet goes out at once instead of at the next tick (up
			// to 1 ms later). The timeout covers a kick that came before
			// the semaphore was waited on.
			pumpWake.TakeFor(2)
			continue
		}
		if r := btSend(&btTXScratch[0], uint32(n)); r != 0 {
			BTSendErrors++
			BTLastSendError = r
		}
	}
}

// BTSendErrors counts packets the controller refused (BTPump), with the
// last error.
var (
	BTSendErrors    uint32
	BTLastSendError int32
)

// BTQueue queues an H4 packet for the controller (core 0: the producer of
// HostTX). It reports false if the ring is full.
func BTQueue(p []byte) bool {
	if !HostTX.Put(p) {
		return false
	}
	kernel.Kick()
	return true
}

// The cross-core interrupt (kernel.Kick from core 0) wakes the station
// thread and BTPump, whichever run.
var (
	pumpWake  kernel.Sem
	crossDone bool
)

func crossInit() {
	m := disable()
	if !crossDone {
		crossDone = true
		pumpWake.Init(0, 1)
		kernel.OnCrossCore(crossCore)
	}
	enable(m)
}

func crossCore() {
	wake.Give()
	pumpWake.Give()
}

// BTRecv copies the next H4 packet from the controller into p (core 0:
// HostRX's consumer): its length, 0 if none waits, -1 if p is too small.
func BTRecv(p []byte) int { return HostRX.Get(p) }

// BTRxDrops counts controller packets that didn't fit HostRX.
func BTRxDrops() uint32 { return *(*uint32)(unsafe.Pointer(&btRxDrops)) }

// The adapter's helpers (btosi.go).

func btRx(p *byte, n uint32) int32 {
	if HostRX.Put(unsafe.Slice(p, n)) {
		return 0
	}
	return -1
}

func btTicks() uint32 { return kernel.Ticks() }

func btMutexLockFor(m unsafe.Pointer, ticks uint32) int32 {
	return b32((*kernel.Mutex)(m).Lock(ticks))
}

func btSemCount(s unsafe.Pointer) uint32 { return (*kernel.Sem)(s).Count() }

func btTimerArmed(p unsafe.Pointer) bool {
	m := disable()
	a := armed((*etsTimer)(p))
	enable(m)
	return a
}

// BTAssert is the controller's last assert (wr_btdm_assert, the BLE
// ext-funcs' osi_assert): line, file, two parameters. The asserting
// thread spins: core 0 prints it.
var BTAssert struct {
	Line, P0, P1 uint32
	File         *byte
	Hit          bool
}

func btAssert(line uint32, file *byte, p0, p1 uint32) {
	BTAssert.Line, BTAssert.File, BTAssert.P0, BTAssert.P1 = line, file, p0, p1
	BTAssert.Hit = true
	for {
	}
}

// Interrupts: the controller asks for its sources one by one
// (wr_btdm_osal_intr_alloc, ESP-IDF interrupt source numbers, which are
// the S31's interrupt matrix sources: esp-pacs, 124 MODEM_BT_MAC ... 133
// MODEM_BT_MAC_INT1). Each gets a CLIC line of its own on core 1.
var (
	btISRs     [8]struct{ fn, arg unsafe.Pointer }
	btISRN     int
	BTIntrSrcs [8]uint32 // sources asked for (bring-up)
	BTIRQs     [8]uint32 // interrupts taken, per source asked for
)

func btIntrAlloc(src uint32, fn, arg unsafe.Pointer) int32 {
	m := riscv.DisableInterrupts()
	if btISRN == len(btISRs) {
		riscv.EnableInterrupts(m)
		return 12 // BTDM_OSAL_ERROR
	}
	i := btISRN
	btISRN++
	btISRs[i].fn, btISRs[i].arg = fn, arg
	BTIntrSrcs[i] = src
	riscv.EnableInterrupts(m)
	if kernel.Attach(src, btISR, uintptr(i)) == 0 {
		return 12
	}
	return 0
}

func btISR(i uintptr) {
	BTIRQs[i]++
	if h := &btISRs[i]; h.fn != nil {
		call1(h.fn, h.arg)
	}
}

// Clocks and resets (esp-radio radio_clocks/clocks_ll/esp32s31.rs,
// ESP-IDF modem_clock_impl.c for the S31: BLE_CLOCK_DEPS, BT_APB_CLOCK_DEPS).

// MODEM_SYSCON clk_conf bits (esp-pacs _modem_syscon.yml).
const (
	clkETM        = 1 << 22
	clkSecECB     = 1 << 25
	clkSecCCM     = 1 << 26
	clkSecBAH     = 1 << 27
	clkSecAPB     = 1 << 28
	clkSec        = 1 << 29
	clkBLETimer   = 1 << 30
	syscRstBTMAC  = 1 << 16
	syscRstBTMACA = 1 << 15 // its APB
)

// enableBTClocks turns on the BT MAC, baseband and APB clocks, the modem
// security block and the BLE timer, ETM and coexistence (esp-radio
// enable_bt -> enable_bt_ieee802154_common + enable_coex).
func enableBTClocks(on bool) {
	setBits(syscClkConf, clkETM|clkSecECB|clkSecCCM|clkSecBAH|clkSecAPB|clkSec|clkBLETimer, on)
	setBits(syscClkConf1, btAPB|btbb|btmac, on)
	setBits(lpconClkConf, 1<<1, on) // clk_coex_en
}

// initBTLowPowerClock: the BLE RTC timer on XTAL/400 = 100 kHz (esp-hal
// configure_ble_lp_clk_impl; btosi.go tells the blob 100000 Hz).
func initBTLowPowerClock() {
	const (
		lpTimerConf = modemLpcon + 0x04
		rstConf     = modemLpcon + 0x24
		selXtal     = 1 << 2
		div         = 40_000_000/100_000 - 1
	)
	reg(lpconTestConf).SetBits(1 << 0) // the register block's clock
	r := reg(lpTimerConf)
	r.Set(r.Get()&^0xFFFF | div<<4 | selXtal)
	reg(lpconClkConf).SetBits(1 << 3) // clk_lp_timer_en
	reg(rstConf).SetBits(1 << 3)      // rst_lp_timer
	reg(rstConf).ClearBits(1 << 3)
}

// resetBTMAC pulses the BT MAC's reset (ESP-IDF modem_clock_module_mac_reset
// for PERIPH_BT_MODULE: rst_btmac and its APB).
func resetBTMAC() {
	reg(syscRstConf).SetBits(syscRstBTMAC | syscRstBTMACA)
	reg(syscRstConf).ClearBits(syscRstBTMAC | syscRstBTMACA)
}

// enableTRNG starts the TRNG (ESP-IDF rng_ll_enable: noise source,
// health tests, CRC conditioner, sampling) through machine.GetRNG, once:
// the same set-up any other user of the TRNG gets (a program's own keys), so a
// second enable never resets it under a running radio. Every random hook
// reads it (random.go), and the LE controller's first random number
// (advertising enable) busy-waits on its samples; the S31 leaves sampling
// off at reset (esp-radio). Wi-Fi's Start and StartBT both call it.
func enableTRNG() {
	machine.GetRNG()
}

// initArena gives the blobs' arena its memory, once (Wi-Fi and Bluetooth
// share it).
func initArena() {
	if arenaReady {
		return
	}
	Arena.Init(arenaMem[:])
	arenaReady = true
}

var arenaReady bool
