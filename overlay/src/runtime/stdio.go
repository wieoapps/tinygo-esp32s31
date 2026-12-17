// Copyright (c) 2018-2026 The TinyGo Authors. All rights reserved.
// Changes Copyright (c) 2026, Wieo AB.
// SPDX-License-Identifier: BSD-3-Clause

// Copied from TinyGo 0.45.0 (BSD-3-Clause, licence in NOTICE) for the
// ESP32-S31 port, with one change: !esp32s31 in the build constraint.
// The S31's console (USB Serial/JTAG) is in the runtime itself
// (runtime_esp32s31.go), which also prints from interrupt handlers;
// TinyGo's version sends print() through machine.Serial, which would make
// the runtime import package machine.

//go:build baremetal && !esp32s31 && !(cortexm && qemu) && !attiny && !avrtiny && !gameboyadvance && !mk66f18 && !mimxrt1062 && !virt && !uefi

package runtime

// The targets excluded by the build tag define their own console functions.

import "machine"

func putchar(c byte) {
	machine.Serial.WriteByte(c)
}

func getchar() byte {
	for machine.Serial.Buffered() == 0 {
		Gosched()
	}
	v, _ := machine.Serial.ReadByte()
	return v
}

func buffered() int {
	return machine.Serial.Buffered()
}

func initStdio() {
	machine.InitSerial()
}
