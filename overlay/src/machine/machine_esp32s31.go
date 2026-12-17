// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause
// Modelled on TinyGo's esp32c6 support, Copyright (c) 2018-2026
// The TinyGo Authors (BSD-3-Clause).

//go:build esp32s31

// Machine support for the ESP32-S31: GPIO and board pins. Kept out of
// TinyGo's tree; build.sh links it into an overlay TINYGOROOT. Modelled
// on TinyGo's esp32c6 machine (BSD-3-Clause), with registers from the S31
// SVD (device/esp).
//
// The S31 has GPIO0-GPIO62 (GPIO29 and GPIO41 aren't bonded out). Every
// pad has an IO_MUX register whose function 1 is "GPIO through the GPIO
// matrix" (ESP-IDF io_mux_reg.h PIN_FUNC_GPIO); output signal 256 in the
// matrix (SIG_GPIO_OUT_IDX) means "drive the pin from GPIO_OUT".

package machine

import (
	"device/esp"
	"runtime"
	"runtime/volatile"
	"unsafe"
)

const deviceName = esp.Device

const maxPin = 62

// CPUFrequency returns the CPU's clock in Hz: the CPLL rate the runtime
// sets up before main (runtime.CPUMHz, 300 MHz).
func CPUFrequency() uint32 {
	return runtime.CPUMHz * 1e6
}

const (
	PinOutput PinMode = iota
	PinInput
	PinInputPullup
	PinInputPulldown
)

// Pins on the Waveshare ESP32-S31-Zero.
const (
	// WS2812 RGB LED (one pixel, GRB order).
	WS2812 Pin = 60
	// BOOT button (active low; held at reset it selects download mode).
	BOOT_BUTTON Pin = 61
)

const (
	GPIO0  Pin = 0
	GPIO1  Pin = 1
	GPIO2  Pin = 2
	GPIO3  Pin = 3
	GPIO4  Pin = 4
	GPIO5  Pin = 5
	GPIO6  Pin = 6
	GPIO7  Pin = 7
	GPIO8  Pin = 8
	GPIO9  Pin = 9
	GPIO10 Pin = 10
	GPIO54 Pin = 54
	GPIO60 Pin = 60
	GPIO61 Pin = 61
)

// Configure sets the pin up as a plain GPIO.
func (p Pin) Configure(config PinConfig) {
	if p == NoPin || p > maxPin {
		return
	}
	mux := uint32(1) << esp.IO_MUX_GPIO_MCU_SEL_Pos // function 1: GPIO
	mux |= 2 << esp.IO_MUX_GPIO_FUN_DRV_Pos         // drive strength 2 of 0-3
	if config.Mode != PinOutput {
		mux |= esp.IO_MUX_GPIO_FUN_IE
	}
	switch config.Mode {
	case PinInputPullup:
		mux |= esp.IO_MUX_GPIO_FUN_WPU
	case PinInputPulldown:
		mux |= esp.IO_MUX_GPIO_FUN_WPD
	}
	p.mux().Set(mux)

	if config.Mode == PinOutput {
		p.outSel().Set(256) // SIG_GPIO_OUT_IDX: from GPIO_OUT
		reg, mask := p.bank(&esp.GPIO.ENABLE_W1TS)
		reg.Set(mask)
	} else {
		reg, mask := p.bank(&esp.GPIO.ENABLE_W1TC)
		reg.Set(mask)
	}
}

// Set drives an output pin high or low.
func (p Pin) Set(value bool) {
	if value {
		reg, mask := p.bank(&esp.GPIO.OUT_W1TS)
		reg.Set(mask)
	} else {
		reg, mask := p.bank(&esp.GPIO.OUT_W1TC)
		reg.Set(mask)
	}
}

// Get reads the pin's level.
func (p Pin) Get() bool {
	reg, mask := p.bank(&esp.GPIO.IN)
	return reg.Get()&mask != 0
}

// PortMaskSet and PortMaskClear give the raw register and bit, for code
// that toggles a pin with exact timing (the WS2812).
func (p Pin) PortMaskSet() (*uint32, uint32) {
	reg, mask := p.bank(&esp.GPIO.OUT_W1TS)
	return &reg.Reg, mask
}

func (p Pin) PortMaskClear() (*uint32, uint32) {
	reg, mask := p.bank(&esp.GPIO.OUT_W1TC)
	return &reg.Reg, mask
}

// bank returns the register for this pin's bank of 32, given the bank 0
// register: the S31's GPIO registers come in groups of three (bank 0, 1,
// 2), 12 bytes apart for the OUT/ENABLE sets and 4 bytes apart for IN.
func (p Pin) bank(bank0 *volatile.Register32) (*volatile.Register32, uint32) {
	stride := uintptr(12)
	if bank0 == &esp.GPIO.IN {
		stride = 4
	}
	addr := uintptr(unsafe.Pointer(bank0)) + uintptr(p/32)*stride
	return (*volatile.Register32)(unsafe.Pointer(addr)), 1 << (p % 32)
}

func (p Pin) mux() *volatile.Register32 {
	return (*volatile.Register32)(unsafe.Add(unsafe.Pointer(&esp.IO_MUX.GPIO0), uintptr(p)*4))
}

func (p Pin) outSel() *volatile.Register32 {
	return (*volatile.Register32)(unsafe.Add(unsafe.Pointer(&esp.GPIO.FUNC0_OUT_SEL_CFG), uintptr(p)*4))
}

// UART is a placeholder until the S31's UARTs get a driver: TinyGo's
// generic uart.go (built for every "esp" target) needs the type. Writes
// go nowhere; nothing is ever received.
type UART struct {
	Buffer *RingBuffer
}

func (uart *UART) writeByte(c byte) error { return nil }
func (uart *UART) flush()                 {}
