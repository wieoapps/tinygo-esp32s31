// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

// Package ring is a single-producer, single-consumer ring of packets
// between the S31's two cores: Ethernet frames
// for lneto one way, H4 packets for the HCI host the other. It holds no
// pointers into the GC heap: core 1 must never see one. Each packet is a
// 2-byte length and its bytes, kept whole (a packet that doesn't fit at
// the end starts again at the beginning).
package ring

import "sync/atomic"

// Ring is one direction. Its buffer is set once (Init) and must outlive
// both sides: a global, not the heap.
type Ring struct {
	head atomic.Uint32 // written by the producer: next byte to write
	tail atomic.Uint32 // written by the consumer: next byte to read
	buf  []byte
}

const wrap = 0xFFFF // length marking "go back to the start"

// Init gives the ring its buffer (len a power of two is not needed).
func (r *Ring) Init(buf []byte) { r.buf = buf; r.head.Store(0); r.tail.Store(0) }

// Put copies p in and reports whether it fit (an empty p never does:
// Get's 0 means "nothing waiting"). A packet takes 2+len(p) bytes and
// may be at most half the ring (MaxPacket): then it fits before the end
// or before the reader, wherever they are, once the ring is empty. Head never catches up
// with tail (equal means empty), so one byte always stays free.
func (r *Ring) Put(p []byte) bool {
	size := uint32(len(r.buf))
	need := 2 + uint32(len(p))
	if len(p) == 0 || len(p) > r.MaxPacket() {
		return false
	}
	h, t := r.head.Load(), r.tail.Load()
	switch {
	case h < t: // free: h .. t-1
		if need >= t-h {
			return false
		}
	case need < size-h || need == size-h && t != 0: // fits before the end
	default: // from the start, before tail
		if need >= t {
			return false
		}
		if size-h >= 2 {
			r.buf[h], r.buf[h+1] = wrap&0xFF, wrap>>8
		}
		h = 0
	}
	r.buf[h], r.buf[h+1] = byte(len(p)), byte(len(p)>>8)
	copy(r.buf[h+2:], p)
	r.head.Store((h + need) % size)
	return true
}

// MaxPacket is the largest packet Put takes.
func (r *Ring) MaxPacket() int { return min((len(r.buf)-1)/2-2, wrap-1) }

// Get copies the next packet into p and returns its length; 0 if the
// ring is empty, -1 if p is too small (the packet stays).
func (r *Ring) Get(p []byte) int {
	size := uint32(len(r.buf))
	t, h := r.tail.Load(), r.head.Load()
	if t == h {
		return 0
	}
	if size-t < 2 || uint32(r.buf[t])|uint32(r.buf[t+1])<<8 == wrap {
		t = 0
	}
	n := uint32(r.buf[t]) | uint32(r.buf[t+1])<<8
	if int(n) > len(p) {
		return -1
	}
	copy(p, r.buf[t+2:t+2+n])
	r.tail.Store((t + 2 + n) % size)
	return int(n)
}

// Empty reports whether nothing is waiting.
func (r *Ring) Empty() bool { return r.head.Load() == r.tail.Load() }
