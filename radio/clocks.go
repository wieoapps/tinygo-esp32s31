// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause
// Register sequences ported from esp-hal (https://github.com/esp-rs/esp-hal),
// Copyright 2021 esp-rs: SPDX-License-Identifier: MIT OR Apache-2.0

//go:build esp32s31

// Package radio brings up the S31's radio for Espressif's blobs: the
// modem's clocks, the PHY, and the OS adapter the Wi-Fi and Bluetooth
// blobs call, on core 1 under package kernel. Registers and order follow
// esp-radio and esp-phy (esp-hal, MIT/Apache-2.0) for the ESP32-S31.
package radio

import (
	"device/esp"
	"runtime/volatile"
	"unsafe"
)

// The modem's register blocks (esp-pacs' patches: not in the raw SVD our
// register package comes from).
const (
	modemSyscon = 0x20109C00
	modemLpcon  = 0x2010F000

	syscClkConf        = modemSyscon + 0x04
	syscClkConfPowerSt = modemSyscon + 0x0C
	syscRstConf        = modemSyscon + 0x10
	syscClkConf1       = modemSyscon + 0x14

	lpconTestConf       = modemLpcon + 0x00
	lpconWifiLpClkConf  = modemLpcon + 0x0C
	lpconClkConf        = modemLpcon + 0x18
	lpconClkConfForceOn = modemLpcon + 0x1C
	lpconClkConfPowerSt = modemLpcon + 0x20
)

func reg(a uintptr) *volatile.Register32 { return (*volatile.Register32)(unsafe.Pointer(a)) }

func setBits(a uintptr, m uint32, on bool) {
	r := reg(a)
	if on {
		r.SetBits(m)
	} else {
		r.ClearBits(m)
	}
}

// clk_conf1 bits.
const (
	wifibb22m   = 1 << 0
	wifibb40m   = 1 << 1
	wifibb44m   = 1 << 2
	wifibb80m   = 1 << 3
	wifibb40x   = 1 << 4
	wifibb80x   = 1 << 5
	wifibb40x1  = 1 << 6
	wifibb80x1  = 1 << 7
	wifibb160x1 = 1 << 8
	wifimac     = 1 << 9
	wifiAPB     = 1 << 10
	fe20m       = 1 << 11
	fe40m       = 1 << 12
	fe80m       = 1 << 13
	fe160m      = 1 << 14
	feAPB       = 1 << 15
	btAPB       = 1 << 16
	btbb        = 1 << 17
	btmac       = 1 << 18
	fePwdetADC  = 1 << 19
	feADC       = 1 << 20
	feDAC       = 1 << 21
)

// initClocks puts the modem on the PLL clock (esp-radio init_clocks,
// ESP-IDF modem_clock_hal.c): the gate first, then the source.
func initClocks() {
	enableBBPLL()
	const (
		apbEn  = 1 << 0
		clkEn  = 1 << 2
		srcPLL = 1 << 3
		pllEn  = 1 << 4
	)
	// MODEM_LPCON's own register clock (test_conf clk_en), as esp-hal
	// sets it.
	reg(lpconTestConf).SetBits(1 << 0)
	m := &esp.HP_SYS_CLKRST.MODEM_CONF
	m.Set(apbEn | clkEn | pllEn)
	m.Set(apbEn | clkEn | srcPLL | pllEn)
	reg(syscClkConf1).SetBits(wifibb80x1)

	// The analog I2C master the PHY reaches its analog blocks through: the
	// 160 MHz source, forced on, enabled (esp-hal regi2c_enable_block,
	// as the S31's bootloader sets it; the ROM leaves it off).
	reg(syscClkConf).SetBits(1 << 12)        // clk_i2c_mst_sel_160m
	reg(lpconClkConfForceOn).SetBits(1 << 2) // clk_i2c_mst_fo
	reg(lpconClkConf).SetBits(1 << 2)        // clk_i2c_mst_en

	// The Wi-Fi power controller's low-power clock: the RC slow
	// oscillator, undivided (esp-hal configure_wifi_lp_clock).
	reg(lpconWifiLpClkConf).Set(reg(lpconWifiLpClkConf).Get()&^(0xF|0xFFF<<4) | 1<<0)
	reg(lpconClkConf).SetBits(1 << 0) // clk_wifipwr_en
}

// enableWifiClocks turns the Wi-Fi MAC and baseband clocks and the
// coexistence clock on or off (esp-radio enable_wifi).
func enableWifiClocks(on bool) {
	setBits(syscClkConf1, wifiAPB|wifimac|wifibb22m|wifibb40m|wifibb44m|wifibb80m|
		wifibb40x|wifibb80x|wifibb40x1|wifibb160x1, on)
	setBits(lpconClkConf, 1<<1, on) // clk_coex_en
}

// resetWifiMAC pulses the Wi-Fi MAC's reset.
func resetWifiMAC() {
	reg(syscRstConf).SetBits(1 << 9)
	reg(syscRstConf).ClearBits(1 << 9)
}

// enablePhyClocks is esp-phy's enable_phy for the S31: the clocks' power
// state maps, the front end's clocks.
func enablePhyClocks(on bool) {
	ps := reg(syscClkConfPowerSt)
	ps.Set(ps.Get()&^(0xF<<28|0xF<<24|0xF<<20|0xF<<16|0xF<<12|0xF<<8) |
		6<<28 | 4<<24 | 6<<20 | 6<<16 | 6<<12 | 4<<8) // apb, peri, wifi, bt, fe, zb
	lp := reg(lpconClkConfPowerSt)
	lp.Set(lp.Get()&^(0xF<<28|0xF<<24|0xF<<20|0xF<<16) |
		6<<28 | 6<<24 | 6<<20 | 6<<16) // lp apb, i2c mst, coex, wifipwr
	setBits(syscClkConf, 1<<12, on) // clk_i2c_mst_sel_160m
	if on {
		reg(lpconClkConf).SetBits(1 << 0) // clk_wifipwr_en, stays on
	}
	setBits(syscClkConf1, feAPB|fe20m|fe40m|fe80m|fe160m|feDAC|fePwdetADC|feADC, on)
}

// withCalibrationClocks runs f with the clocks the PHY's calibration needs
// (esp-phy with_calibration_clocks), then puts them back.
func withCalibrationClocks(f func()) {
	const (
		confMask  = 1 << 28 // clk_modem_sec_apb_en
		conf1Mask = 0x1ff | 1<<10 | 1<<16 | 1<<17
	)
	c, c1 := reg(syscClkConf), reg(syscClkConf1)
	old, old1 := c.Get()&confMask, c1.Get()&conf1Mask
	c.SetBits(confMask)
	c1.SetBits(conf1Mask)
	f()
	c.Set(c.Get()&^confMask | old)
	c1.Set(c1.Get()&^conf1Mask | old1)
}

// resetModem pulses the reset of the modem parts the radios share (RF
// front end, Wi-Fi and BT basebands and MACs): a system reset leaves the
// modem power domain as the last program left it (esp-radio
// enable_wifi_power_domain). The clocks must be on (initClocks).
func resetModem() {
	const m = 1<<14 | 1<<18 | 1<<17 | 1<<16 | 1<<15 | 1<<8 | 1<<9 // fe, btbb(+apb), btmac(+apb), wifibb, wifimac
	reg(syscRstConf).SetBits(m)
	reg(syscRstConf).ClearBits(m)
}

// enableBBPLL powers the 480 MHz BBPLL and sets its taps (esp-hal
// enable_bbpll_clk_impl): the modem runs from its 160 MHz tap
// (PLL_F160M, ESP-IDF modem_clock_ll.h). The ROM's USB keeps it running
// already; this doesn't count on that.
func enableBBPLL() {
	c := esp.HP_SYS_CLKRST
	div := func(r *volatile.Register32, n uint32) { r.Set(r.Get()&^0xFF | n | 1<<8) } // divider, clk_en
	div(&c.REF_20M_CTRL0, 23)
	div(&c.REF_80M_CTRL0, 5)
	div(&c.REF_120M_CTRL0, 3)
	div(&c.REF_160M_CTRL0, 2)
	div(&c.REF_240M_CTRL0, 1)
	// PMU: BBPLL power, its I2C, its clock gate (esp-pacs _pmu.yml bits).
	esp.PMU.IMM_HP_CK_POWER_1.SetBits(1<<28 | 1<<24 | 1<<20)
	esp.HP_ALIVE_SYS.HP_CLK_CTRL.SetBits(1 << 30) // hp_spll_480m_clk_en
}
