// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

//go:build esp32s31

package kernel

import (
	"device/riscv"
	"unsafe"
)

// Arena is a first-fit allocator over memory the caller gives it, for the
// radio blobs' malloc (never the GC heap: core 1 must hold no pointers
// into it). Blocks carry an 8-byte header (size, and a free link); free
// blocks are kept in address order and merged with their neighbours.
type Arena struct {
	free  *block
	inUse uintptr
	size  uintptr
}

type block struct {
	size uintptr // bytes, header included; multiple of 8
	next *block  // next free block (free blocks only)
}

const hdr = unsafe.Sizeof(block{})

// Init hands mem to the arena.
func (a *Arena) Init(mem []byte) {
	p := (uintptr(unsafe.Pointer(&mem[0])) + 7) &^ 7
	end := (uintptr(unsafe.Pointer(&mem[0])) + uintptr(len(mem))) &^ 7
	b := (*block)(unsafe.Pointer(p))
	b.size, b.next = end-p, nil
	a.free, a.inUse, a.size = b, 0, end-p
}

// Alloc returns n bytes, 8-byte aligned, or nil.
func (a *Arena) Alloc(n uintptr) unsafe.Pointer {
	need := (n + hdr + 7) &^ 7
	if need < 2*hdr {
		need = 2 * hdr
	}
	m := riscv.DisableInterrupts()
	var prev *block
	for b := a.free; b != nil; prev, b = b, b.next {
		if b.size < need {
			continue
		}
		if b.size-need >= 2*hdr { // split: the rest stays free
			r := (*block)(unsafe.Add(unsafe.Pointer(b), need))
			r.size, r.next = b.size-need, b.next
			b.size = need
			a.link(prev, r)
		} else {
			a.link(prev, b.next)
		}
		a.inUse += b.size
		riscv.EnableInterrupts(m)
		return unsafe.Add(unsafe.Pointer(b), hdr)
	}
	riscv.EnableInterrupts(m)
	return nil
}

func (a *Arena) link(prev, next *block) {
	if prev == nil {
		a.free = next
	} else {
		prev.next = next
	}
}

// Free gives p back (nil is fine).
func (a *Arena) Free(p unsafe.Pointer) {
	if p == nil {
		return
	}
	b := (*block)(unsafe.Add(p, -int(hdr)))
	m := riscv.DisableInterrupts()
	a.inUse -= b.size
	var prev *block
	n := a.free
	for n != nil && uintptr(unsafe.Pointer(n)) < uintptr(unsafe.Pointer(b)) {
		prev, n = n, n.next
	}
	b.next = n
	a.link(prev, b)
	if n != nil && uintptr(unsafe.Pointer(b))+b.size == uintptr(unsafe.Pointer(n)) {
		b.size += n.size
		b.next = n.next
	}
	if prev != nil && uintptr(unsafe.Pointer(prev))+prev.size == uintptr(unsafe.Pointer(b)) {
		prev.size += b.size
		prev.next = b.next
	}
	riscv.EnableInterrupts(m)
}

// Size is the usable size of the block p.
func (a *Arena) Size(p unsafe.Pointer) uintptr {
	return (*block)(unsafe.Add(p, -int(hdr))).size - hdr
}

// InUse and Free bytes, headers included.
func (a *Arena) InUse() uintptr     { return a.inUse }
func (a *Arena) Available() uintptr { return a.size - a.inUse }
