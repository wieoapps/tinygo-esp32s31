// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause
// Register sequences ported from esp-hal (https://github.com/esp-rs/esp-hal),
// Copyright 2021 esp-rs: SPDX-License-Identifier: MIT OR Apache-2.0

//go:build esp32s31

package runtime

import (
	"runtime/volatile"
	"unsafe"
)

// The PMU's start-up setup, as esp-hal's rtc init for the S31
// (rtc_cntl/rtc/esp32s31.rs, after ESP-IDF pmu_init): the HP system's
// active, modem and sleep states in full, the LP system's, the power
// domains handed to the PMU's state machine, the digital regulators'
// analog trims, and the modem clock domains' ICG maps. The ROM leaves
// most of this as reset made it.

const pmuBase = 0x20704000

func pmuReg(off uintptr) *volatile.Register32 {
	return (*volatile.Register32)(unsafe.Pointer(uintptr(pmuBase) + off))
}

// hpState is one HP system state's 16 registers, in register order
// (PMU_HP_ACTIVE_DIG_POWER_REG .. PMU_HP_ACTIVE_XTAL_REG).
type hpState struct {
	digPower, icgFunc, icgAPB, icgFunc1, icgAPB1, icgModem, sysCntl, ckPower,
	bias, backup, backupClk, backup1Clk, sysclk, regulator0, regulator1, xtal uint32
}

//go:noinline
func (s hpState) write(base uintptr) {
	p := (*[16]uint32)(unsafe.Pointer(&s))
	for i := uintptr(0); i < 16; i++ {
		pmuReg(base + 4*i).Set(p[i])
	}
}

const (
	ckI2cIso      = 1 << 20
	ckI2cRet      = 1 << 21
	ckBBI2c       = 1 << 22
	ckCPLLI2c     = 1 << 23
	ckBBPLLI2c    = 1 << 24
	ckCPLL        = 1 << 27
	ckBBPLL       = 1 << 28
	xpdXtal       = 1 << 31
	hpCaliDbias   = 26
	lpCaliDbias   = 26
	sysclkICGEn   = 1 << 27
	sysclkSlpSel  = 1 << 28
	icgSlpSel     = 1 << 29
	cntlCChannel  = 1 << 23
	cntlUartWake  = 1 << 24
	cntlLpHold    = 1 << 25
	cntlHpHold    = 1 << 26
	cntlPauseWdt  = 1 << 28
	cntlCPUStall  = 1 << 29
	biasXpd       = 1 << 25
	biasPdCur     = 1 << 30
	biasSleep     = 1 << 31
	reg0Xpd       = 1 << 18
	reg0DbiasInit = 1 << 3
	reg0DbiasSel  = 1 << 14
)

func retentionMode(dir, entry uint32) uint32 { return (dir<<4 | entry&0xf) & 0x1f }

func pmuInit() {
	active := hpState{
		ckPower:    ckBBI2c | ckCPLLI2c | ckBBPLLI2c | ckCPLL | ckBBPLL,
		xtal:       xpdXtal,
		icgFunc:    0xFFFFFFFF,
		icgAPB:     0xFFFFFFFF,
		icgFunc1:   0xFFFFFFFF,
		icgAPB1:    0xFFFFFFFF,
		icgModem:   2 << 30,
		sysclk:     sysclkICGEn,
		sysCntl:    cntlCChannel,
		bias:       biasXpd,
		regulator0: reg0DbiasInit | 0xd<<4 | 0x1c<<9 | reg0DbiasSel | reg0Xpd | hpCaliDbias<<27,
		backup:     2<<4 | 2<<6 | retentionMode(0, 0)<<18 | retentionMode(0, 2)<<23,
		backupClk:  0xFFFFFFFF,
		backup1Clk: 0xFFFFFFFF,
	}
	modem := hpState{
		ckPower:    ckI2cIso | ckI2cRet | ckBBI2c | ckCPLLI2c | ckBBPLLI2c | ckCPLL | ckBBPLL,
		xtal:       xpdXtal,
		icgFunc1:   1<<(40-32) | 1<<(47-32),
		icgModem:   1 << 30,
		sysclk:     sysclkICGEn | sysclkSlpSel | icgSlpSel,
		sysCntl:    cntlCChannel | cntlLpHold | cntlHpHold | cntlPauseWdt | cntlCPUStall,
		regulator0: reg0Xpd | hpCaliDbias<<27,
		backup:     1<<4 | retentionMode(0, 1)<<20,
		backupClk:  0xFFFFFFFF,
		backup1Clk: 0xFFFFFFFF,
	}
	sleep := hpState{
		ckPower:    ckI2cIso | ckI2cRet,
		sysclk:     sysclkSlpSel | icgSlpSel,
		sysCntl:    cntlUartWake | cntlLpHold | cntlHpHold | cntlPauseWdt | cntlCPUStall,
		bias:       biasPdCur | biasSleep,
		regulator0: reg0Xpd,
		backup:     2<<8 | retentionMode(1, 1)<<20 | retentionMode(1, 0)<<25,
		backupClk:  0xFFFFFFFF,
		backup1Clk: 0xFFFFFFFF,
	}
	// (No heap yet: nothing here may allocate.)
	active.write(0x00)
	pmuUpdateHP()
	modem.write(0x40)
	pmuUpdateHP()
	sleep.write(0x80)
	pmuUpdateHP()

	// LP system: its state while the HP system sleeps, and in its own sleep.
	pmuReg(0xcc).Set(0)                       // hp_sleep_lp_dig_power
	pmuReg(0xd0).Set(1 << 30)                 // hp_sleep_lp_ck_power: xpd_fosc
	pmuReg(0xc0).Set(1<<22 | lpCaliDbias<<27) // hp_sleep_lp_regulator0: xpd, dbias
	pmuReg(0xc4).Set(0)
	pmuReg(0xe4).Set(0)                     // lp_sleep_lp_dig_power
	pmuReg(0xe8).Set(0)                     // lp_sleep_lp_ck_power
	pmuReg(0xec).Set(biasPdCur | biasSleep) // lp_sleep_bias
	pmuReg(0xd8).Set(1 << 22)               // lp_sleep_lp_regulator0: xpd
	pmuReg(0xdc).Set(0)
	pmuReg(0xe0).Set(0) // lp_sleep_xtal

	// Power domains: no forcing, the PMU's states decide.
	for off := uintptr(0x120); off <= 0x134; off += 4 {
		pmuReg(off).ClearBits(0x3f)
	}
	pmuReg(0x13c).ClearBits(0xff000000) // mem
	pmuReg(0x138).ClearBits(0x3f)       // lp peri

	// The digital regulators' analog side (I2C_DIG_REG, block 0x6D).
	const digReg = 0x6D
	regi2cWrite(digReg, 14, 128)                                 // SCK_DCAP
	regi2cWrite(digReg, 5, regi2cRead(digReg, 5)|0x80)           // ENIF_RTC_DREG
	regi2cWrite(digReg, 7, regi2cRead(digReg, 7)|0x80)           // ENIF_DIG_DREG
	regi2cWrite(digReg, 13, regi2cRead(digReg, 13)&^(1<<2|1<<3)) // XPD_RTC_REG, XPD_DIG_REG off

	// The modem clock domains' ICG maps: clocks on in the active and modem
	// states (bit 2 active, bit 1 modem).
	const act, actModem = 1 << 2, 1<<2 | 1<<1
	sysc := (*volatile.Register32)(unsafe.Pointer(uintptr(0x20109C0C))) // MODEM_SYSCON clk_conf_power_st
	sysc.SetBits(actModem<<28 | act<<24 | actModem<<20 | act<<16 | actModem<<12 | act<<8)
	lpc := (*volatile.Register32)(unsafe.Pointer(uintptr(0x2010F020))) // MODEM_LPCON clk_conf_power_st
	lpc.SetBits(actModem<<28 | actModem<<24 | actModem<<20 | actModem<<16)
}

// pmuUpdateHP applies the HP states' ICG settings now (esp-hal
// update_hp_system_config). Note: with the sysclk ICG switch applied,
// both cores in wfi at once leaves core 0's timer unable to wake it
// (kernel.IdleWFI).
func pmuUpdateHP() {
	pmuReg(0x104).Set(1 << 31) // IMM_MODEM_ICG: update_dig_icg_modem_en
	pmuReg(0xf8).Set(1 << 28)  // IMM_SLEEP_SYSCLK: update_dig_icg_switch
}

// The analog I2C master (esp-hal soc/esp32s31/regi2c.rs). In SRAM
// (.iram.s31): the PSRAM bring-up programs the MPLL through it with code
// in flash off limits (psram_esp32s31.go).
const (
	i2cAnaMst   = 0x2010F800
	i2cBusy     = 1 << 25
	i2cWrite    = 1 << 24
	conf1Shift  = 2
	conf2Shift  = 4
	anaConf1Msk = 0x00FFFFFF
)

// regi2cMask is a block's select bit (esp-hal block_mask): only the
// blocks the runtime uses.
//
//go:section .iram.s31
func regi2cMask(block uint8) uint32 {
	if block == 0x0B { // REGI2C_MPLL
		return 1 << 12
	}
	return 1 << 13 // REGI2C_DIG_REG (0x6D)
}

// regi2cSelect selects a block on the analog I2C and returns the
// master's control register to use (esp-hal regi2c_enable_block).
//
//go:section .iram.s31
func regi2cSelect(block uint8) uintptr {
	mask := regi2cMask(block)
	ioModify(0x20109C04, 0, 1<<12)                                 // MODEM_SYSCON clk_i2c_mst_sel_160m
	ioModify(0x2010F01C, 0, 1<<2)                                  // MODEM_LPCON clk_i2c_mst_fo
	ioModify(0x2010F018, 0, 1<<2)                                  // MODEM_LPCON clk_i2c_mst_en
	sel := ioRead(i2cAnaMst+0x20)&(mask<<conf2Shift) != 0          // ANA_CONF2
	ioWrite(i2cAnaMst+0x1C, ^uint32(mask<<conf1Shift)&anaConf1Msk) // ANA_CONF1
	if sel {
		return i2cAnaMst // I2C0_CTRL
	}
	return i2cAnaMst + 4 // I2C1_CTRL
}

//go:section .iram.s31
func regi2cIdle(c uintptr) {
	for ioRead(c)&i2cBusy != 0 {
	}
}

//go:section .iram.s31
func regi2cRead(block, reg uint8) uint8 {
	c := regi2cSelect(block)
	regi2cIdle(c)
	ioWrite(c, uint32(block)|uint32(reg)<<8)
	regi2cIdle(c)
	return uint8(ioRead(c) >> 16)
}

//go:section .iram.s31
func regi2cWrite(block, reg, data uint8) {
	c := regi2cSelect(block)
	regi2cIdle(c)
	ioWrite(c, uint32(block)|uint32(reg)<<8|i2cWrite|uint32(data)<<16)
	regi2cIdle(c)
}

// regi2cWriteField writes width bits at lsb of a register, keeping the
// others (esp-hal RegI2cField::write_field).
//
//go:section .iram.s31
func regi2cWriteField(block, reg, lsb, width, data uint8) {
	mask := uint8((1<<width)-1) << lsb
	v := regi2cRead(block, reg)
	regi2cWrite(block, reg, v&^mask|(data<<lsb)&mask)
}
