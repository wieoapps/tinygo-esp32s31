// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause
// Register sequences ported from esp-hal (https://github.com/esp-rs/esp-hal),
// Copyright 2021 esp-rs: SPDX-License-Identifier: MIT OR Apache-2.0

//go:build esp32s31

package radio

import "unsafe"

// The PHY blob (libphy) and the ROM's PHY functions.

//export register_chipv7_phy
func registerChipv7Phy(initData *[128]byte, calData *CalData, mode int32) int32

//export phy_bbpll_en_usb
func phyBBPLLEnUSB(on bool)

//export phy_wakeup_init
func phyWakeupInit()

//export phy_get_romfuncs
func phyGetRomfuncs() unsafe.Pointer

// CalData is esp_phy_calibration_data_t: kept between boots, it lets the
// next start do a partial calibration.
type CalData struct {
	Version [4]byte
	MAC     [6]byte
	Opaque  [1894]byte
}

const (
	calPartial = 0
	calNone    = 1
	calFull    = 2
)

// phyInitData is ESP-IDF's default for the S31 (esp-phy
// phy_init_data_esp32s31.rs) with the 20 dBm limit.
var phyInitData = [128]byte{
	0x01, 0x00, 0x50, 0x50, 0x50, 0x50, 0x4c, 0x48, 0x50, 0x50, 0x4c, 0x48, 0x40, 0x3c, 0x3c, 0x3c,
	0x4c, 0x4c, 0x48, 0x44, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
	0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
	0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
	0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
	0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
	0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
	0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x51,
}

var (
	calData    CalData
	calibrated bool
	// CalResult is register_chipv7_phy's result (0: fine).
	CalResult int32
)

// EnablePhy powers the PHY: the first time with a full calibration,
// later restoring it (esp-phy increase_ref_count).
//
// It doesn't reset the modem: the Wi-Fi blob asks for the PHY after it
// set up its MAC, and a reset here wiped that (the radio sent and
// heard nothing). PowerUpModem does that once, before the blobs start.
func EnablePhy() {
	step("clocks")
	// The Wi-Fi blob turns its clocks on (_wifi_clock_enable) before it
	// asks for the PHY (esp-radio); the calibration needs them.
	enableWifiClocks(true)
	enablePhyClocks(true)
	withCalibrationClocks(func() {
		if calibrated {
			phyWakeupInit()
			return
		}
		// The USB Serial/JTAG shares the PLL the calibration retunes:
		// keep it alive (CONFIG_ESP_PHY_ENABLE_USB).
		step("usb pll")
		phyBBPLLEnUSB(KeepUSB)
		step("calibration")
		CalResult = registerChipv7Phy(&phyInitData, &calData, calFull)
		calibrated = true
	})
}

// The PHY blob's two imports from the OS.

//export phy_printf
func phyPrintf(format *byte) int32 {
	f := cstr(format)
	logLine(3, &phyTag[0], format, int32(len(f)))
	return 0
}

var phyTag = [4]byte{'p', 'h', 'y', 0}

//export rtc_clk_xtal_freq_get
func rtcClkXtalFreqGet() uint32 { return 40 }

// KeepUSB keeps the USB Serial/JTAG's clock through calibration (at some
// cost to the radio, esp-phy's phy_enable_usb).
var KeepUSB = true

// Step, if set, hears each bring-up step's name (debugging).
var Step func(string)

func step(s string) {
	if Step != nil {
		Step(s)
	}
}

// PowerUpModem puts the modem on its clocks and pulses the reset of the
// parts the radios share, once, before any radio starts (esp-radio
// acquire_modem_domain): a system reset leaves the modem as the last
// program left it.
func PowerUpModem() {
	initClocks()
	resetModem()
}

// Calibration returns the calibration record (bring-up).
func Calibration() *CalData { return &calData }
