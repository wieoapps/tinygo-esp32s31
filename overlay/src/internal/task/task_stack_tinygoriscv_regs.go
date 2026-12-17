// Copyright (c) 2018-2026 The TinyGo Authors. All rights reserved.
// Changes Copyright (c) 2026, Wieo AB.
// SPDX-License-Identifier: BSD-3-Clause

//go:build (scheduler.tasks || scheduler.cores) && tinygo.riscv && !tinygo.riscv.hardfloat

package task

// calleeSavedRegs is the list of registers that must be saved and restored when
// switching between tasks. Also see task_stack_tinygoriscv.S that relies on the
// exact layout of this struct. (Unchanged from TinyGo 0.45.0.)
type calleeSavedRegs struct {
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
