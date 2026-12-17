// Copyright (c) 2026, Wieo AB (the Go port)
// SPDX-License-Identifier: BSD-3-Clause
// Ported from TinyCrypt as ESP-IDF has it (https://github.com/espressif/esp-idf,
// components/bt/common/tinycrypt), Copyright (c) 2017 Intel Corporation:
// SPDX-License-Identifier: BSD-3-Clause; Espressif's changes Copyright
// 2025-2026 Espressif Systems (Shanghai) CO LTD: SPDX-License-Identifier: Apache-2.0

package tinycrypt

// SHA-256: TinyCrypt's sha256.c.

import "math/bits"

const (
	SHA256BlockSize  = 64
	SHA256DigestSize = 32
)

// SHA256 is tc_sha256_state_struct.
type SHA256 struct {
	iv             [8]uint32
	bitsHashed     uint64
	leftover       [SHA256BlockSize]byte
	leftoverOffset int
}

// Init is tc_sha256_init.
func (s *SHA256) Init() {
	*s = SHA256{}
	s.iv = [8]uint32{
		0x6a09e667, 0xbb67ae85, 0x3c6ef372, 0xa54ff53a,
		0x510e527f, 0x9b05688c, 0x1f83d9ab, 0x5be0cd19,
	}
}

// Update is tc_sha256_update. Whole blocks are compressed straight from
// data when nothing is left over (the C copies every byte through the
// leftover buffer; same result).
func (s *SHA256) Update(data []byte) {
	for s.leftoverOffset == 0 && len(data) >= SHA256BlockSize {
		sha256Compress(&s.iv, data[:SHA256BlockSize])
		s.bitsHashed += SHA256BlockSize << 3
		data = data[SHA256BlockSize:]
	}
	for _, b := range data {
		s.leftover[s.leftoverOffset] = b
		s.leftoverOffset++
		if s.leftoverOffset >= SHA256BlockSize {
			sha256Compress(&s.iv, s.leftover[:])
			s.leftoverOffset = 0
			s.bitsHashed += SHA256BlockSize << 3
		}
	}
}

// Final is tc_sha256_final: the digest, and the state destroyed.
func (s *SHA256) Final(digest *[SHA256DigestSize]byte) {
	s.bitsHashed += uint64(s.leftoverOffset) << 3
	s.leftover[s.leftoverOffset] = 0x80 // always room for one byte
	s.leftoverOffset++
	if s.leftoverOffset > len(s.leftover)-8 {
		// No room for the length in this block.
		clear(s.leftover[s.leftoverOffset:])
		sha256Compress(&s.iv, s.leftover[:])
		s.leftoverOffset = 0
	}
	clear(s.leftover[s.leftoverOffset : len(s.leftover)-8])
	for i := range 8 {
		s.leftover[len(s.leftover)-1-i] = byte(s.bitsHashed >> (8 * i))
	}
	sha256Compress(&s.iv, s.leftover[:])
	for i, t := range s.iv {
		digest[4*i] = byte(t >> 24)
		digest[4*i+1] = byte(t >> 16)
		digest[4*i+2] = byte(t >> 8)
		digest[4*i+3] = byte(t)
	}
	*s = SHA256{}
}

var k256 = [64]uint32{
	0x428a2f98, 0x71374491, 0xb5c0fbcf, 0xe9b5dba5, 0x3956c25b, 0x59f111f1,
	0x923f82a4, 0xab1c5ed5, 0xd807aa98, 0x12835b01, 0x243185be, 0x550c7dc3,
	0x72be5d74, 0x80deb1fe, 0x9bdc06a7, 0xc19bf174, 0xe49b69c1, 0xefbe4786,
	0x0fc19dc6, 0x240ca1cc, 0x2de92c6f, 0x4a7484aa, 0x5cb0a9dc, 0x76f988da,
	0x983e5152, 0xa831c66d, 0xb00327c8, 0xbf597fc7, 0xc6e00bf3, 0xd5a79147,
	0x06ca6351, 0x14292967, 0x27b70a85, 0x2e1b2138, 0x4d2c6dfc, 0x53380d13,
	0x650a7354, 0x766a0abb, 0x81c2c92e, 0x92722c85, 0xa2bfe8a1, 0xa81a664b,
	0xc24b8b70, 0xc76c51a3, 0xd192e819, 0xd6990624, 0xf40e3585, 0x106aa070,
	0x19a4c116, 0x1e376c08, 0x2748774c, 0x34b0bcb5, 0x391c0cb3, 0x4ed8aa4a,
	0x5b9cca4f, 0x682e6ff3, 0x748f82ee, 0x78a5636f, 0x84c87814, 0x8cc70208,
	0x90befffa, 0xa4506ceb, 0xbef9a3f7, 0xc67178f2,
}

// sha256Compress takes a slice (64 bytes): converting a slice to an
// array pointer made TinyGo put callers' states on the heap.
func sha256Compress(iv *[8]uint32, data []byte) {
	_ = data[SHA256BlockSize-1]
	var w [16]uint32
	a, b, c, d := iv[0], iv[1], iv[2], iv[3]
	e, f, g, h := iv[4], iv[5], iv[6], iv[7]
	for i := range 64 {
		var t1 uint32
		if i < 16 {
			n := uint32(data[4*i])<<24 | uint32(data[4*i+1])<<16 | uint32(data[4*i+2])<<8 | uint32(data[4*i+3])
			w[i] = n
			t1 = n
		} else {
			s0 := w[(i+1)&15]
			s0 = bits.RotateLeft32(s0, -7) ^ bits.RotateLeft32(s0, -18) ^ s0>>3
			s1 := w[(i+14)&15]
			s1 = bits.RotateLeft32(s1, -17) ^ bits.RotateLeft32(s1, -19) ^ s1>>10
			w[i&15] += s0 + s1 + w[(i+9)&15]
			t1 = w[i&15]
		}
		t1 += h + (bits.RotateLeft32(e, -6) ^ bits.RotateLeft32(e, -11) ^ bits.RotateLeft32(e, -25)) + (e&f ^ ^e&g) + k256[i]
		t2 := (bits.RotateLeft32(a, -2) ^ bits.RotateLeft32(a, -13) ^ bits.RotateLeft32(a, -22)) + (a&b ^ a&c ^ b&c)
		h, g, f, e = g, f, e, d+t1
		d, c, b, a = c, b, a, t1+t2
	}
	iv[0] += a
	iv[1] += b
	iv[2] += c
	iv[3] += d
	iv[4] += e
	iv[5] += f
	iv[6] += g
	iv[7] += h
}
