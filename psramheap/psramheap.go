// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

//go:build esp32s31

// Package psramheap moves the GC heap to the in-package PSRAM: a program
// imports it for that alone,
//
//	import _ "github.com/wieoapps/tinygo-esp32s31/psramheap"
//
// The runtime brings the PSRAM up at start-up (80 MHz, the whole of it as
// heap; runtime psram_esp32s31.go). If that fails
// the heap stays in SRAM, and runtime.PSRAMInfo says why.
package psramheap

import _ "unsafe"

// psramConfig is the runtime's request hook (s31_psram_config): it runs
// before the heap and package initialisation exist, so it only returns a
// constant (runtime.PSRAMConfig(80, 0, false)).
//
//export s31_psram_config
func psramConfig() uint32 { return 80 | heapMB<<16 }

// heapMB: the heap is this much of the PSRAM (0: all of it). A full 16 MB
// heap takes one long collection (stopping the program) when it fills; a
// smaller one is collected more often, in less time.
const heapMB = 4
