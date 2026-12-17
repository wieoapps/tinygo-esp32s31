// Copyright (c) 2018-2026 The TinyGo Authors. All rights reserved.
// Changes Copyright (c) 2026, Wieo AB.
// SPDX-License-Identifier: BSD-3-Clause

//go:build (scheduler.tasks || scheduler.cores) && tinygo.riscv && tinygo.riscv.hardfloat

package task

// calleeSavedRegs for a target with the F extension (ilp32f): the
// callee-saved float registers fs0-fs11 come first, below the integer
// ones, as task_stack_tinygoriscv.S pushes them when __riscv_flen is set.
// Targets that set the build tag tinygo.riscv.hardfloat must also build
// with -march=..f.. (so that __riscv_flen is defined), or the layouts
// differ.
type calleeSavedRegs struct {
	fs [12]uint32 // f8, f9, f18-f27 (bit patterns; never pointers)

	s0  uintptr // x8 (fp)
	s1  uintptr // x9
	s2  uintptr // x18
	s3  uintptr // x19
	s4  uintptr // x20
	s5  uintptr // x21
	s6  uintptr // x22
	s7  uintptr // x23
	s8  uintptr // x24
	s9  uintptr // x25
	s10 uintptr // x26
	s11 uintptr // x27

	pc uintptr
}
