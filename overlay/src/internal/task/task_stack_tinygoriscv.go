// Copyright (c) 2018-2026 The TinyGo Authors. All rights reserved.
// Changes Copyright (c) 2026, Wieo AB.
// SPDX-License-Identifier: BSD-3-Clause

// Copied from TinyGo 0.45.0 (BSD-3-Clause, licence in NOTICE) for the
// ESP32-S31 port. Change: calleeSavedRegs moved to
// task_stack_tinygoriscv_regs.go (soft float, unchanged) and
// task_stack_tinygoriscv_hardfloat.go (with fs0-fs11).

//go:build (scheduler.tasks || scheduler.cores) && tinygo.riscv

package task

import "unsafe"

// Returns a pointer where the system stack can be stored.
// This is a layering violation! We should probably refactor this so that we
// don't need such gymnastics to store the system stack pointer. (It should
// probably be moved to the runtime).
//
//go:linkname runtime_systemStackPtr runtime.systemStackPtr
func runtime_systemStackPtr() *uintptr

// archInit runs architecture-specific setup for the goroutine startup.
func (s *state) archInit(r *calleeSavedRegs, fn uintptr, args unsafe.Pointer) {
	// Store the initial sp for the startTask function (implemented in assembly).
	s.sp = uintptr(unsafe.Pointer(r))

	// Initialize the registers.
	// These will be popped off of the stack on the first resume of the goroutine.

	// Start the function at tinygo_startTask (defined in src/internal/task/task_stack_riscv.S).
	// This assembly code calls a function (passed in s0) with a single argument
	// (passed in s1). After the function returns, it calls Pause().
	r.pc = uintptr(unsafe.Pointer(&startTask))

	// Pass the function to call in s0.
	// This function is a compiler-generated wrapper which loads arguments out
	// of a struct pointer. See createGoroutineStartWrapper (defined in
	// compiler/goroutine.go) for more information.
	r.s0 = fn

	// Pass the pointer to the arguments struct in s1.
	r.s1 = uintptr(args)
}

func (s *state) resume() {
	swapTaskRISC(s.sp, runtime_systemStackPtr(), nil)
}

func (s *state) pause() {
	systemStackPtr := runtime_systemStackPtr()
	newStack := *systemStackPtr
	swapTaskRISC(newStack, &s.sp, systemStackPtr)
}

//export tinygo_swapTaskRISC
func swapTaskRISC(oldStack uintptr, newStack, clearStack *uintptr)

// SystemStack returns the system stack pointer when called from a task stack.
// When called from the system stack, it returns 0.
func SystemStack() uintptr {
	return *runtime_systemStackPtr()
}

// OnSystemStack returns whether the caller is running on the system stack.
func OnSystemStack() bool {
	return SystemStack() == 0
}

//export tinygo_task_current
func tinygo_task_current() unsafe.Pointer {
	return unsafe.Pointer(Current())
}
