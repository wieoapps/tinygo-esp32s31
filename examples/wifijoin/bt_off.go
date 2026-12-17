// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

//go:build esp32s31 && s31nobt

package main

// Built with S31_BT=0: no Bluetooth controller, so no speaker (bt.go).

var speaker string

func startBT()     {}
func spawnPump()   {}
func speakerLoop() {}
