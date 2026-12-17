// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

//go:build esp32s31

package radio

// The C calling convention between Go and Espressif's blobs, without C of
// our own: the blobs' function tables hold the
// addresses of our //export'ed functions, we call the blobs' function
// pointers, and the blobs' printf-style functions take their arguments as
// the RISC-V calling convention (ilp32f) passes them.
//
// Both rest on TinyGo's function values (0.45): a pair {context, function
// pointer}, where a call passes the context as one extra, last argument.
// For an //export'ed function the pointer is the function's C entry
// itself; a C function called through such a pair gets the context (nil)
// in a register after its own arguments, where it doesn't look. If TinyGo
// changes this, checkCABI (radio.Start) and the tables' check below fail
// at once, before any blob runs.

import "unsafe"

// funcValue is TinyGo's func value (compiler/func.go createFuncValue).
type funcValue struct {
	context unsafe.Pointer
	fn      unsafe.Pointer
}

// cfunc is the C entry of f, an //export'ed function, for the blobs'
// tables.
func cfunc[F any](f F) unsafe.Pointer {
	return (*funcValue)(unsafe.Pointer(&f)).fn
}

// cfn turns a C function pointer into a Go function of type F, which must
// match the C signature (with C's types: int32, uint32, unsafe.Pointer,
// ...).
func cfn[F any](p unsafe.Pointer) F {
	fv := funcValue{fn: p}
	return *(*F)(unsafe.Pointer(&fv))
}

// call1 calls the blob's void f(void *arg): interrupt handlers, task
// entries, timer and event functions.
func call1(f, arg unsafe.Pointer) {
	cfn[func(unsafe.Pointer)](f)(arg)
}

// vaWords holds a variadic call's arguments as the RISC-V convention lays
// them out in a va_list: one 32-bit word per integer register a0..a7,
// then the caller's stack words; 64-bit arguments start at an even word
// (an even register, an 8-byte aligned address). The array is 8-byte
// aligned, so a va_list into it sees 64-bit arguments where C would.
type vaWords [8]uint64

// put stores the incoming registers a0..a7 and eight stack words.
func (v *vaWords) put(r [16]uint32) {
	*(*[16]uint32)(unsafe.Pointer(v)) = r
}

// at is a va_list starting at word i (the first variadic argument).
func (v *vaWords) at(i int) unsafe.Pointer {
	return unsafe.Add(unsafe.Pointer(v), 4*i)
}

// A variadic C function is ours as a plain one with sixteen word
// parameters: a0..a7 in registers, the other eight from the caller's
// stack, where a variadic call leaves the rest of its arguments. Words the
// caller didn't pass are read from its frame and ignored, as C's va_arg
// would never reach them. Sixteen words is more than any of the blobs'
// log lines passes.

// cstrN is the C string at s, at most max bytes, without its NUL.
func cstrN(s *byte, max int) []byte {
	if s == nil {
		return nil
	}
	n := 0
	for n < max && *(*byte)(unsafe.Add(unsafe.Pointer(s), n)) != 0 {
		n++
	}
	return unsafe.Slice(s, n)
}
