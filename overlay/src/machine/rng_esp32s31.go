// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

//go:build esp32s31

package machine

import (
	"device/esp"
	"runtime/volatile"
	"unsafe"
)

// The S31's true random number generator (LP TRNG), set up as ESP-IDF's
// rng_ll_enable for the S31 (hal/esp32s31/include/hal/rng_ll.h): the
// noise source, its health tests, the CRC conditioner, sampling. Values
// come from TRNG_CRC_SYNC_DATA; as ESP-IDF's esp_random, a read mixes
// several samples taken some APB cycles apart.

const (
	trngBase      = 0x20814000
	trngConf      = trngBase + 0x00
	trngDebugConf = trngBase + 0x04
	trngSyncData  = trngBase + 0x48
	trngDate      = trngBase + 0xfc
	lpRngCtrl     = 0x20710000 + 0x3c // LP_PERICLKRST_RNG_CTRL
)

func reg32(a uintptr) *volatile.Register32 { return (*volatile.Register32)(unsafe.Pointer(a)) }

var rngOn bool

func rngEnable() {
	rngOn = true
	reg32(lpRngCtrl).SetBits(1 << 30) // lp_rng_clk_en
	reg32(trngDate).SetBits(1 << 28)  // clk_en
	reg32(lpRngCtrl).SetBits(1 << 31) // lp_rng_rst_en
	reg32(lpRngCtrl).ClearBits(1 << 31)
	c := reg32(trngConf)
	v := c.Get()
	v = v&^(0x1f) | 1<<4          // noise source
	v = v&^(0x1f<<5) | (1<<4)<<5  // noise position
	v = v&^(0x1ff<<10) | 0x1f<<10 // repetition cutoff
	v = v&^(0x1ff<<19) | 0x12<<19 // adaptive cutoff
	v |= 1<<29 | 1<<30 | 1<<31    // random output, noise CRC, sample
	c.Set(v)
	d := reg32(trngDebugConf)
	d.Set(d.Get()&^(0xffff<<1|1<<30) | 1024<<1) // startup limit, health tests on
	d.SetBits(1 << 0)                           // startup test
}

// GetRNG returns 32 random bits from the hardware generator.
func GetRNG() (uint32, error) {
	if !rngOn {
		rngEnable()
	}
	var r uint32
	for i := 0; i < 8; i++ {
		r ^= reg32(trngSyncData).Get()
		for j := 0; j < 16; j++ { // some APB cycles between samples
			_ = reg32(trngDate).Get()
		}
	}
	return r ^ reg32(trngSyncData).Get(), nil
}

// DeviceID returns the chip's base MAC (eFuse): unique to the chip.
func DeviceID() []byte {
	lo, hi := esp.EFUSE.RD_MAC_SYS0.Get(), esp.EFUSE.RD_MAC_SYS1.Get()
	return []byte{byte(hi >> 8), byte(hi), byte(lo >> 24), byte(lo >> 16), byte(lo >> 8), byte(lo)}
}
