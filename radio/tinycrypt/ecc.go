// Copyright (c) 2026, Wieo AB (the Go port)
// SPDX-License-Identifier: BSD-3-Clause
// Ported from TinyCrypt's micro-ecc as ESP-IDF has it
// (https://github.com/espressif/esp-idf, components/bt/common/tinycrypt):
// Copyright (c) 2014 Kenneth MacKay: SPDX-License-Identifier: BSD-2-Clause;
// Copyright (c) 2017 Intel Corporation: SPDX-License-Identifier: BSD-3-Clause;
// Espressif's changes Copyright 2025-2026 Espressif Systems (Shanghai) CO LTD:
// SPDX-License-Identifier: Apache-2.0

package tinycrypt

// Elliptic curves P-256 and P-192 (micro-ecc as TinyCrypt and ESP-IDF have
// it): ecc.c and ecc_dh.c, the software paths (no ECC accelerator).
// Numbers are little-endian arrays of 32-bit words ("vli"), at most 8
// words; the curve says how many are used. Every function keeps the C's
// structure, including what it does in constant time (add/sub/cmp,
// modAdd/modSub, the ladder's fixed sequence of operations) and what it
// doesn't (modInv, the cmp_unsafe checks on public values).

import "math/bits"

const (
	numWords = 8 // NUM_ECC_WORDS: the largest curve, P-256
	rngTries = 64

	// The largest key sizes (P-256).
	PrivateKeySize = 32
	PublicKeySize  = 64
)

// Curve is struct uECC_Curve_t.
type Curve struct {
	numWords int // words of p (6 or 8)
	numBytes int
	numNBits int // bits of n
	p, n     [numWords]uint32
	g        [2 * numWords]uint32
	b        [numWords]uint32
	p192     bool // mmod_fast: vli_mmod_fast_secp192r1, else _secp256r1
}

// Bytes is the size of a coordinate, and of a private key, in bytes (24
// or 32).
func (c *Curve) Bytes() int { return c.numBytes }

// The curves, as BYTES_TO_WORDS_8 writes them in ecc.h. Nothing writes
// them; //go:section keeps them in flash (TinyGo put them in .data, SRAM).
//
//go:section .rodata.tinycrypt.secp256r1
var secp256r1 = Curve{
	numWords: 8, numBytes: 32, numNBits: 256,
	p: [8]uint32{0xFFFFFFFF, 0xFFFFFFFF, 0xFFFFFFFF, 0x00000000, 0x00000000, 0x00000000, 0x00000001, 0xFFFFFFFF},
	n: [8]uint32{0xFC632551, 0xF3B9CAC2, 0xA7179E84, 0xBCE6FAAD, 0xFFFFFFFF, 0xFFFFFFFF, 0x00000000, 0xFFFFFFFF},
	g: [16]uint32{
		0xD898C296, 0xF4A13945, 0x2DEB33A0, 0x77037D81, 0x63A440F2, 0xF8BCE6E5, 0xE12C4247, 0x6B17D1F2,
		0x37BF51F5, 0xCBB64068, 0x6B315ECE, 0x2BCE3357, 0x7C0F9E16, 0x8EE7EB4A, 0xFE1A7F9B, 0x4FE342E2,
	},
	b: [8]uint32{0x27D2604B, 0x3BCE3C3E, 0xCC53B0F6, 0x651D06B0, 0x769886BC, 0xB3EBBD55, 0xAA3A93E7, 0x5AC635D8},
}

//go:section .rodata.tinycrypt.secp192r1
var secp192r1 = Curve{
	numWords: 6, numBytes: 24, numNBits: 192,
	p: [8]uint32{0xFFFFFFFF, 0xFFFFFFFF, 0xFFFFFFFE, 0xFFFFFFFF, 0xFFFFFFFF, 0xFFFFFFFF},
	n: [8]uint32{0xB4D22831, 0x146BC9B1, 0x99DEF836, 0xFFFFFFFF, 0xFFFFFFFF, 0xFFFFFFFF},
	g: [16]uint32{
		0x82FF1012, 0xF4FF0AFD, 0x43A18800, 0x7CBF20EB, 0xB03090F6, 0x188DA80E,
		0x1E794811, 0x73F977A1, 0x6B24CDD5, 0x631011ED, 0xFFC8DA78, 0x07192B95,
	},
	b:    [8]uint32{0xC146B9B1, 0xFEB8DEEC, 0x72243049, 0x0FA7E9AB, 0xE59C80E7, 0x64210519},
	p192: true,
}

// P256 is uECC_secp256r1.
func P256() *Curve { return &secp256r1 }

// P192 is uECC_secp192r1.
func P192() *Curve { return &secp192r1 }

// RNG fills b with random bytes; false if it can't (uECC_RNG_Function).
type RNG interface {
	Fill(b []byte) bool
}

// pick is a if sel is 0, b if it is 1: the C indexes a two-pointer
// array (p2[carry], v[index]); an array of slices would put the buffers
// on TinyGo's heap.
func pick(a, b []uint32, sel uint32) []uint32 {
	if sel != 0 {
		return b
	}
	return a
}

// b2w is a bool as a 0/1 word.
func b2w(b bool) uint32 {
	if b {
		return 1
	}
	return 0
}

func vliClear(v []uint32, n int) {
	for i := 0; i < n; i++ {
		v[i] = 0
	}
}

// vliIsZero is uECC_vli_isZero: 1 if v is zero, in constant time.
func vliIsZero(v []uint32, n int) uint32 {
	var bits uint32
	for i := 0; i < n; i++ {
		bits |= v[i]
	}
	return b2w(bits == 0)
}

func vliTestBit(v []uint32, bit int) uint32 {
	return v[bit>>5] & (1 << (bit & 31))
}

func vliNumDigits(v []uint32, max int) int {
	i := max - 1
	for ; i >= 0 && v[i] == 0; i-- {
	}
	return i + 1
}

func vliNumBits(v []uint32, max int) int {
	nd := vliNumDigits(v, max)
	if nd == 0 {
		return 0
	}
	return (nd-1)<<5 + bits.Len32(v[nd-1])
}

func vliSet(dst, src []uint32, n int) {
	for i := 0; i < n; i++ {
		dst[i] = src[i]
	}
}

// vliCmpUnsafe is uECC_vli_cmp_unsafe (not constant time: public values
// only).
func vliCmpUnsafe(l, r []uint32, n int) int {
	for i := n - 1; i >= 0; i-- {
		if l[i] > r[i] {
			return 1
		} else if l[i] < r[i] {
			return -1
		}
	}
	return 0
}

// vliDiffer is uECC_vli_equal, which despite its name is 1 when the
// numbers differ.
func vliDiffer(l, r []uint32, n int) uint32 {
	var diff uint32
	for i := n - 1; i >= 0; i-- {
		diff |= l[i] ^ r[i]
	}
	return b2w(diff != 0)
}

// condSet is cond_set: t if cond (0 or 1), else f, without a branch.
func condSet(t, f, cond uint32) uint32 {
	return t*cond | f*(cond^1)
}

// vliSub is uECC_vli_sub: r = l - rt, the borrow returned, in constant
// time; r may be l or rt.
func vliSub(r, l, rt []uint32, n int) uint32 {
	var borrow uint32
	for i := 0; i < n; i++ {
		r[i], borrow = bits.Sub32(l[i], rt[i], borrow)
	}
	return borrow
}

// vliAdd is uECC_vli_add: r = l + rt, the carry returned, in constant
// time.
func vliAdd(r, l, rt []uint32, n int) uint32 {
	var carry uint32
	for i := 0; i < n; i++ {
		r[i], carry = bits.Add32(l[i], rt[i], carry)
	}
	return carry
}

// vliCmp is uECC_vli_cmp: -1, 0 or 1, in constant time.
func vliCmp(l, r []uint32, n int) int {
	var tmp [numWords]uint32
	neg := int(b2w(vliSub(tmp[:], l, r, n) != 0))
	equal := int(vliIsZero(tmp[:], n))
	return (equal ^ 1) - 2*neg
}

func vliRshift1(v []uint32, n int) {
	var carry uint32
	for i := n - 1; i >= 0; i-- {
		t := v[i]
		v[i] = t>>1 | carry
		carry = t << 31
	}
}

// vliMult is uECC_vli_mult: r (2n words) = l * rt, column by column
// (product scanning) into the 96-bit accumulator r2:r1:r0, as the C's
// muladd; r must not be l or rt. The same multiplications and additions
// in the same order as the C, for any values (no data-dependent
// branches). The masks (&7, &15) are no-ops for n <= 8 that let the
// compilers drop the bounds checks.
func vliMult(r, l, rt []uint32, n int) {
	la := (*[numWords]uint32)(l[:numWords])
	ra := (*[numWords]uint32)(rt[:numWords])
	out := (*[2 * numWords]uint32)(r[:2*numWords])
	var r0, r1, r2 uint32
	for k := 0; k < 2*n-1; k++ {
		lo := 0
		if k >= n {
			lo = k + 1 - n
		}
		hi := min(k, n-1)
		for i := lo; i <= hi; i++ {
			h, w := bits.Mul32(la[i&7], ra[(k-i)&7])
			var c uint32
			r0, c = bits.Add32(r0, w, 0)
			r1, c = bits.Add32(r1, h, c)
			r2 += c
		}
		out[k&15] = r0
		r0, r1, r2 = r1, r2, 0
	}
	out[(2*n-1)&15] = r0
}

// vliModAdd is uECC_vli_modAdd: r = (l + rt) mod m, without a branch on
// the values.
func vliModAdd(r, l, rt, m []uint32, n int) {
	var tmp [numWords]uint32
	carry := vliAdd(r, l, rt, n)
	borrow := vliSub(tmp[:], r, m, n)
	reduce := b2w(carry != 0 || borrow == 0)
	for i := 0; i < n; i++ {
		r[i] = condSet(tmp[i], r[i], reduce)
	}
}

// vliModSub is uECC_vli_modSub: r = (l - rt) mod m.
func vliModSub(r, l, rt, m []uint32, n int) {
	var tmp [numWords]uint32
	borrow := vliSub(r, l, rt, n)
	vliAdd(tmp[:], r, m, n)
	for i := 0; i < n; i++ {
		r[i] = condSet(tmp[i], r[i], borrow)
	}
}

// vliMmod is uECC_vli_mmod: r = product (2n words) mod m, by shifting m
// down bit by bit; product is used as scratch.
func vliMmod(r, product, m []uint32, n int) {
	var modMultiple, tmp [2 * numWords]uint32
	// Shift m so its highest set bit is at the top of 2n words.
	shift := n*2*32 - vliNumBits(m, n)
	wordShift := shift / 32
	bitShift := shift % 32
	vliClear(modMultiple[:], wordShift)
	if bitShift > 0 {
		var carry uint32
		for i := 0; i < n; i++ {
			modMultiple[wordShift+i] = m[i]<<bitShift | carry
			carry = m[i] >> (32 - bitShift)
		}
	} else {
		vliSet(modMultiple[wordShift:], m, n)
	}
	index := uint32(1)
	for ; shift >= 0; shift-- {
		var borrow uint32
		src, dst := pick(tmp[:], product, index), pick(tmp[:], product, index^1)
		for i := 0; i < 2*n; i++ {
			dst[i], borrow = bits.Sub32(src[i], modMultiple[i], borrow)
		}
		// Swap the index if there was no borrow.
		index = b2w(index == borrow)
		vliRshift1(modMultiple[:], n)
		modMultiple[n-1] |= modMultiple[n] << 31
		vliRshift1(modMultiple[n:], n)
	}
	vliSet(r, pick(tmp[:], product, index), n)
}

// vliModMultFast is uECC_vli_modMult_fast: r = l * rt mod p.
func vliModMultFast(r, l, rt []uint32, c *Curve) {
	var product [2 * numWords]uint32
	vliMult(product[:], l, rt, c.numWords)
	if c.p192 {
		mmodFast192(r, product[:])
	} else {
		mmodFast256(r, product[:])
	}
}

func vliModSquareFast(r, l []uint32, c *Curve) {
	vliModMultFast(r, l, l, c)
}

func even(v []uint32) bool { return v[0]&1 == 0 }

func vliModInvUpdate(uv, m []uint32, n int) {
	var carry uint32
	if !even(uv) {
		carry = vliAdd(uv, uv, m, n)
	}
	vliRshift1(uv, n)
	if carry != 0 {
		uv[n-1] |= 0x80000000
	}
}

// vliModInv is uECC_vli_modInv: r = 1/input mod m (binary extended
// Euclid, not constant time, as the C).
func vliModInv(r, input, m []uint32, n int) {
	var a, b, u, v [numWords]uint32
	if vliIsZero(input, n) != 0 {
		vliClear(r, n)
		return
	}
	vliSet(a[:], input, n)
	vliSet(b[:], m, n)
	vliClear(u[:], n)
	u[0] = 1
	vliClear(v[:], n)
	for {
		cmp := vliCmpUnsafe(a[:], b[:], n)
		if cmp == 0 {
			break
		}
		switch {
		case even(a[:]):
			vliRshift1(a[:], n)
			vliModInvUpdate(u[:], m, n)
		case even(b[:]):
			vliRshift1(b[:], n)
			vliModInvUpdate(v[:], m, n)
		case cmp > 0:
			vliSub(a[:], a[:], b[:], n)
			vliRshift1(a[:], n)
			if vliCmpUnsafe(u[:], v[:], n) < 0 {
				vliAdd(u[:], u[:], m, n)
			}
			vliSub(u[:], u[:], v[:], n)
			vliModInvUpdate(u[:], m, n)
		default:
			vliSub(b[:], b[:], a[:], n)
			vliRshift1(b[:], n)
			if vliCmpUnsafe(v[:], u[:], n) < 0 {
				vliAdd(v[:], v[:], m, n)
			}
			vliSub(v[:], v[:], u[:], n)
			vliModInvUpdate(v[:], m, n)
		}
	}
	vliSet(r, u[:], n)
}

// ------ Point operations ------

// doubleJacobian is double_jacobian_default: (X1, Y1, Z1) doubled in
// place.
func doubleJacobian(x1, y1, z1 []uint32, c *Curve) {
	var t4, t5 [numWords]uint32
	n := c.numWords
	p := c.p[:]
	if vliIsZero(z1, n) != 0 {
		return
	}
	vliModSquareFast(t4[:], y1, c)      // t4 = y1^2
	vliModMultFast(t5[:], x1, t4[:], c) // t5 = x1*y1^2 = A
	vliModSquareFast(t4[:], t4[:], c)   // t4 = y1^4
	vliModMultFast(y1, y1, z1, c)       // t2 = y1*z1 = z3
	vliModSquareFast(z1, z1, c)         // t3 = z1^2
	vliModAdd(x1, x1, z1, p, n)         // t1 = x1 + z1^2
	vliModAdd(z1, z1, z1, p, n)         // t3 = 2*z1^2
	vliModSub(z1, x1, z1, p, n)         // t3 = x1 - z1^2
	vliModMultFast(x1, x1, z1, c)       // t1 = x1^2 - z1^4
	vliModAdd(z1, x1, x1, p, n)         // t3 = 2*(x1^2 - z1^4)
	vliModAdd(x1, x1, z1, p, n)         // t1 = 3*(x1^2 - z1^4)
	if vliTestBit(x1, 0) != 0 {
		carry := vliAdd(x1, x1, p, n)
		vliRshift1(x1, n)
		x1[n-1] |= carry << 31
	} else {
		vliRshift1(x1, n)
	}
	// t1 = 3/2*(x1^2 - z1^4) = B
	vliModSquareFast(z1, x1, c)       // t3 = B^2
	vliModSub(z1, z1, t5[:], p, n)    // t3 = B^2 - A
	vliModSub(z1, z1, t5[:], p, n)    // t3 = B^2 - 2A = x3
	vliModSub(t5[:], t5[:], z1, p, n) // t5 = A - x3
	vliModMultFast(x1, x1, t5[:], c)  // t1 = B * (A - x3)
	vliModSub(t4[:], x1, t4[:], p, n) // t4 = B * (A - x3) - y1^4 = y3
	vliSet(x1, z1, n)
	vliSet(z1, y1, n)
	vliSet(y1, t4[:], n)
}

// xSide is x_side_default: r = x^3 - 3x + b.
func xSide(r, x []uint32, c *Curve) {
	three := [numWords]uint32{3}
	n := c.numWords
	vliModSquareFast(r, x, c)            // r = x^2
	vliModSub(r, r, three[:], c.p[:], n) // r = x^2 - 3
	vliModMultFast(r, r, x, c)           // r = x^3 - 3x
	vliModAdd(r, r, c.b[:], c.p[:], n)   // r = x^3 - 3x + b
}

// mmodFast192 is vli_mmod_fast_secp192r1: r = product mod p192.
func mmodFast192(r, product []uint32) {
	const n = 6
	var tmp [n]uint32
	vliSet(r, product, n)
	vliSet(tmp[:], product[6:], n)
	carry := int(vliAdd(r, r, tmp[:], n))
	tmp[0], tmp[1] = 0, 0
	tmp[2], tmp[3], tmp[4], tmp[5] = product[6], product[7], product[8], product[9]
	carry += int(vliAdd(r, r, tmp[:], n))
	tmp[0], tmp[2] = product[10], product[10]
	tmp[1], tmp[3] = product[11], product[11]
	tmp[4], tmp[5] = 0, 0
	carry += int(vliAdd(r, r, tmp[:], n))
	for carry != 0 || vliCmpUnsafe(secp192r1.p[:], r, n) != 1 {
		carry -= int(vliSub(r, r, secp192r1.p[:], n))
	}
}

// mmodFast256 is vli_mmod_fast_secp256r1: r = product mod p256 (the NIST
// fast reduction).
func mmodFast256(r, product []uint32) {
	const n = 8
	var tmp [n]uint32
	// t
	vliSet(r, product, n)
	// s1
	tmp[0], tmp[1], tmp[2] = 0, 0, 0
	tmp[3], tmp[4], tmp[5], tmp[6], tmp[7] = product[11], product[12], product[13], product[14], product[15]
	carry := int(vliAdd(tmp[:], tmp[:], tmp[:], n))
	carry += int(vliAdd(r, r, tmp[:], n))
	// s2
	tmp[3], tmp[4], tmp[5], tmp[6], tmp[7] = product[12], product[13], product[14], product[15], 0
	carry += int(vliAdd(tmp[:], tmp[:], tmp[:], n))
	carry += int(vliAdd(r, r, tmp[:], n))
	// s3
	tmp[0], tmp[1], tmp[2] = product[8], product[9], product[10]
	tmp[3], tmp[4], tmp[5] = 0, 0, 0
	tmp[6], tmp[7] = product[14], product[15]
	carry += int(vliAdd(r, r, tmp[:], n))
	// s4
	tmp[0], tmp[1], tmp[2], tmp[3] = product[9], product[10], product[11], product[13]
	tmp[4], tmp[5], tmp[6], tmp[7] = product[14], product[15], product[13], product[8]
	carry += int(vliAdd(r, r, tmp[:], n))
	// d1
	tmp[0], tmp[1], tmp[2] = product[11], product[12], product[13]
	tmp[3], tmp[4], tmp[5] = 0, 0, 0
	tmp[6], tmp[7] = product[8], product[10]
	carry -= int(vliSub(r, r, tmp[:], n))
	// d2
	tmp[0], tmp[1], tmp[2], tmp[3] = product[12], product[13], product[14], product[15]
	tmp[4], tmp[5] = 0, 0
	tmp[6], tmp[7] = product[9], product[11]
	carry -= int(vliSub(r, r, tmp[:], n))
	// d3
	tmp[0], tmp[1], tmp[2] = product[13], product[14], product[15]
	tmp[3], tmp[4], tmp[5] = product[8], product[9], product[10]
	tmp[6], tmp[7] = 0, product[12]
	carry -= int(vliSub(r, r, tmp[:], n))
	// d4
	tmp[0], tmp[1], tmp[2] = product[14], product[15], 0
	tmp[3], tmp[4], tmp[5] = product[9], product[10], product[11]
	tmp[6], tmp[7] = 0, product[13]
	carry -= int(vliSub(r, r, tmp[:], n))
	if carry < 0 {
		for {
			carry += int(vliAdd(r, r, secp256r1.p[:], n))
			if carry >= 0 {
				break
			}
		}
	} else {
		for carry != 0 || vliCmpUnsafe(secp256r1.p[:], r, n) != 1 {
			carry -= int(vliSub(r, r, secp256r1.p[:], n))
		}
	}
}

func pointIsZero(point []uint32, c *Curve) uint32 {
	return vliIsZero(point, 2*c.numWords)
}

// applyZ is apply_z: (x1, y1) = (x1 * z^2, y1 * z^3).
func applyZ(x1, y1, z []uint32, c *Curve) {
	var t1 [numWords]uint32
	vliModSquareFast(t1[:], z, c)      // z^2
	vliModMultFast(x1, x1, t1[:], c)   // x1 * z^2
	vliModMultFast(t1[:], t1[:], z, c) // z^3
	vliModMultFast(y1, y1, t1[:], c)   // y1 * z^3
}

// xycZInitialDouble is XYcZ_initial_double: P = (x1, y1) => 2P,
// (x2, y2) => P'. initialZ nil means 1.
func xycZInitialDouble(x1, y1, x2, y2, initialZ []uint32, c *Curve) {
	var z [numWords]uint32
	n := c.numWords
	if initialZ != nil {
		vliSet(z[:], initialZ, n)
	} else {
		vliClear(z[:], n)
		z[0] = 1
	}
	vliSet(x2, x1, n)
	vliSet(y2, y1, n)
	applyZ(x1, y1, z[:], c)
	doubleJacobian(x1, y1, z[:], c)
	applyZ(x2, y2, z[:], c)
}

// xycZAddC is XYcZ_addC: input P = (x1, y1, Z), Q = (x2, y2, Z); output
// P => P - Q, Q => P + Q.
func xycZAddC(x1, y1, x2, y2 []uint32, c *Curve) {
	var t5, t6, t7 [numWords]uint32
	n := c.numWords
	p := c.p[:]
	vliModSub(t5[:], x2, x1, p, n)         // t5 = x2 - x1
	vliModSquareFast(t5[:], t5[:], c)      // t5 = (x2 - x1)^2 = A
	vliModMultFast(x1, x1, t5[:], c)       // t1 = x1*A = B
	vliModMultFast(x2, x2, t5[:], c)       // t3 = x2*A = C
	vliModAdd(t5[:], y2, y1, p, n)         // t5 = y2 + y1
	vliModSub(y2, y2, y1, p, n)            // t4 = y2 - y1
	vliModSub(t6[:], x2, x1, p, n)         // t6 = C - B
	vliModMultFast(y1, y1, t6[:], c)       // t2 = y1 * (C - B) = E
	vliModAdd(t6[:], x1, x2, p, n)         // t6 = B + C
	vliModSquareFast(x2, y2, c)            // t3 = (y2 - y1)^2 = D
	vliModSub(x2, x2, t6[:], p, n)         // t3 = D - (B + C) = x3
	vliModSub(t7[:], x1, x2, p, n)         // t7 = B - x3
	vliModMultFast(y2, y2, t7[:], c)       // t4 = (y2 - y1)*(B - x3)
	vliModSub(y2, y2, y1, p, n)            // t4 = (y2 - y1)*(B - x3) - E = y3
	vliModSquareFast(t7[:], t5[:], c)      // t7 = (y2 + y1)^2 = F
	vliModSub(t7[:], t7[:], t6[:], p, n)   // t7 = F - (B + C) = x3'
	vliModSub(t6[:], t7[:], x1, p, n)      // t6 = x3' - B
	vliModMultFast(t6[:], t6[:], t5[:], c) // t6 = (y2+y1)*(x3' - B)
	vliModSub(y1, t6[:], y1, p, n)         // t2 = (y2+y1)*(x3' - B) - E = y3'
	vliSet(x1, t7[:], n)
}

// xycZAdd is XYcZ_add: input P = (x1, y1, Z), Q = (x2, y2, Z); output
// P' = (x1', y1', Z3), P + Q = (x3, y3, Z3), i.e. P => P', Q => P + Q.
func xycZAdd(x1, y1, x2, y2 []uint32, c *Curve) {
	var t5 [numWords]uint32
	n := c.numWords
	p := c.p[:]
	vliModSub(t5[:], x2, x1, p, n)    // t5 = x2 - x1
	vliModSquareFast(t5[:], t5[:], c) // t5 = (x2 - x1)^2 = A
	vliModMultFast(x1, x1, t5[:], c)  // t1 = x1*A = B
	vliModMultFast(x2, x2, t5[:], c)  // t3 = x2*A = C
	vliModSub(y2, y2, y1, p, n)       // t4 = y2 - y1
	vliModSquareFast(t5[:], y2, c)    // t5 = (y2 - y1)^2 = D
	vliModSub(t5[:], t5[:], x1, p, n) // t5 = D - B
	vliModSub(t5[:], t5[:], x2, p, n) // t5 = D - B - C = x3
	vliModSub(x2, x2, x1, p, n)       // t3 = C - B
	vliModMultFast(y1, y1, x2, c)     // t2 = y1*(C - B)
	vliModSub(x2, x1, t5[:], p, n)    // t3 = B - x3
	vliModMultFast(y2, y2, x2, c)     // t4 = (y2 - y1)*(B - x3)
	vliModSub(y2, y2, y1, p, n)       // t4 = y3
	vliSet(x2, t5[:], n)
}

// pointMult is EccPoint_mult: result = scalar * point, by the Montgomery
// ladder over numBits bits (co-Z formulas), with an optional initial Z.
func pointMult(result, point, scalar, initialZ []uint32, numBits int, c *Curve) {
	var rx, ry [2][numWords]uint32
	var z [numWords]uint32
	n := c.numWords
	vliSet(rx[1][:], point, n)
	vliSet(ry[1][:], point[n:], n)
	xycZInitialDouble(rx[1][:], ry[1][:], rx[0][:], ry[0][:], initialZ, c)
	for i := numBits - 2; i > 0; i-- {
		nb := b2w(vliTestBit(scalar, i) == 0)
		xycZAddC(rx[1-nb][:], ry[1-nb][:], rx[nb][:], ry[nb][:], c)
		xycZAdd(rx[nb][:], ry[nb][:], rx[1-nb][:], ry[1-nb][:], c)
	}
	nb := b2w(vliTestBit(scalar, 0) == 0)
	xycZAddC(rx[1-nb][:], ry[1-nb][:], rx[nb][:], ry[nb][:], c)

	// The final 1/Z.
	vliModSub(z[:], rx[1][:], rx[0][:], c.p[:], n) // X1 - X0
	vliModMultFast(z[:], z[:], ry[1-nb][:], c)     // Yb * (X1 - X0)
	vliModMultFast(z[:], z[:], point, c)           // xP * Yb * (X1 - X0)
	vliModInv(z[:], z[:], c.p[:], n)               // 1 / (xP * Yb * (X1 - X0))
	vliModMultFast(z[:], z[:], point[n:], c)       // yP / (xP * Yb * (X1 - X0))
	vliModMultFast(z[:], z[:], rx[1-nb][:], c)     // Xb * yP / (xP * Yb * (X1 - X0))

	xycZAdd(rx[nb][:], ry[nb][:], rx[1-nb][:], ry[1-nb][:], c)
	applyZ(rx[0][:], ry[0][:], z[:], c)
	vliSet(result, rx[0][:], n)
	vliSet(result[n:], ry[0][:], n)
}

// regularizeK is regularize_k: k0 = k + n and k1 = k + 2n, so the ladder
// always runs over numNBits+1 bits whatever k's leading zeros; the carry
// says which of the two has that top bit.
func regularizeK(k, k0, k1 []uint32, c *Curve) uint32 {
	nw := (c.numNBits + 31) / 32
	maxBits := nw * 32
	carry := vliAdd(k0, k, c.n[:], nw)
	if c.numNBits < maxBits {
		carry |= b2w(vliTestBit(k0, c.numNBits) != 0)
	}
	vliAdd(k1, k0, c.n[:], nw)
	return carry
}

// computePublicKey is EccPoint_compute_public_key: result = priv * G; 0
// for the point at infinity.
func computePublicKey(result, priv []uint32, c *Curve) uint32 {
	var tmp1, tmp2 [numWords]uint32
	carry := regularizeK(priv, tmp1[:], tmp2[:], c)
	pointMult(result, c.g[:], pick(tmp1[:], tmp2[:], carry^1), nil, c.numNBits+1, c)
	if pointIsZero(result, c) != 0 {
		return 0
	}
	return 1
}

// nativeToBytes is uECC_vli_nativeToBytes: big-endian bytes.
func nativeToBytes(b []byte, numBytes int, native []uint32) {
	for i := 0; i < numBytes; i++ {
		j := numBytes - 1 - i
		b[i] = byte(native[j/4] >> (8 * (j % 4)))
	}
}

// bytesToNative is uECC_vli_bytesToNative.
func bytesToNative(native []uint32, b []byte, numBytes int) {
	vliClear(native, (numBytes+3)/4)
	for i := 0; i < numBytes; i++ {
		j := numBytes - 1 - i
		native[j/4] |= uint32(b[i]) << (8 * (j % 4))
	}
}

// wordsFromRNG fills the first n words of w from rng, as the C's RNG
// writes into its words' memory (little-endian).
func wordsFromRNG[R RNG](rng R, w []uint32, n int) bool {
	var buf [4 * 2 * numWords]byte
	b := buf[:4*n]
	if !rng.Fill(b) {
		return false
	}
	for i := 0; i < n; i++ {
		w[i] = uint32(b[4*i]) | uint32(b[4*i+1])<<8 | uint32(b[4*i+2])<<16 | uint32(b[4*i+3])<<24
	}
	clear(buf[:])
	return true
}

// generateRandomInt is uECC_generate_random_int: a random number in
// [1, top).
func generateRandomInt[R RNG](rng R, random, top []uint32, n int) bool {
	mask := ^uint32(0)
	numBits := vliNumBits(top, n)
	for range rngTries {
		if !wordsFromRNG(rng, random, n) {
			return false
		}
		random[n-1] &= mask >> (n*32 - numBits)
		if vliIsZero(random, n) == 0 && vliCmp(top, random, n) == 1 {
			return true
		}
	}
	return false
}

// validPoint is uECC_valid_point: 0, or -1 (infinity), -2 (a coordinate
// not below p) or -3 (not on the curve).
func validPoint(point []uint32, c *Curve) int {
	var tmp1, tmp2 [numWords]uint32
	n := c.numWords
	if pointIsZero(point, c) != 0 {
		return -1
	}
	if vliCmpUnsafe(c.p[:], point, n) != 1 || vliCmpUnsafe(c.p[:], point[n:], n) != 1 {
		return -2
	}
	vliModSquareFast(tmp1[:], point[n:], c)
	xSide(tmp2[:], point, c) // x^3 + ax + b
	if vliDiffer(tmp1[:], tmp2[:], n) != 0 {
		return -3
	}
	return 0
}

// ValidPublicKey is uECC_valid_public_key: pub is x then y, big-endian,
// 2*c.Bytes() bytes. 0 if valid; negative if not: -4 for the generator
// itself, else as uECC_valid_point (-1 infinity, -2 out of range, -3 not
// on the curve).
func ValidPublicKey(pub []byte, c *Curve) int {
	var public [2 * numWords]uint32
	n := c.numWords
	bytesToNative(public[:], pub, c.numBytes)
	bytesToNative(public[n:], pub[c.numBytes:], c.numBytes)
	if vliCmpUnsafe(public[:], c.g[:], 2*n) == 0 {
		return -4
	}
	return validPoint(public[:], c)
}

// ComputePublicKey is uECC_compute_public_key: pub (x then y, big-endian)
// from priv (big-endian, c.Bytes() bytes); false if priv isn't in
// [1, n-1].
func ComputePublicKey(priv, pub []byte, c *Curve) bool {
	var private [numWords]uint32
	var public [2 * numWords]uint32
	nw := (c.numNBits + 31) / 32
	bytesToNative(private[:], priv, (c.numNBits+7)/8)
	if vliIsZero(private[:], nw) != 0 {
		return false
	}
	if vliCmp(c.n[:], private[:], nw) != 1 {
		return false
	}
	if computePublicKey(public[:], private[:], c) == 0 {
		return false
	}
	nativeToBytes(pub, c.numBytes, public[:])
	nativeToBytes(pub[c.numBytes:], c.numBytes, public[c.numWords:])
	clear(private[:])
	return true
}

// MakeKey is uECC_make_key: a new key pair from rng, the private key
// (big-endian, c.Bytes() bytes) reduced from twice its size of random
// bits (FIPS 186-4 B.4.1), the public key x then y (big-endian).
func MakeKey[R RNG](pub, priv []byte, c *Curve, rng R) bool {
	var random [2 * numWords]uint32
	var private [numWords]uint32
	var public [2 * numWords]uint32
	for range rngTries {
		if !wordsFromRNG(rng, random[:], 2*numWords) {
			return false
		}
		vliMmod(private[:], random[:], c.n[:], (c.numNBits+31)/32)
		if computePublicKey(public[:], private[:], c) != 0 {
			nativeToBytes(priv, (c.numNBits+7)/8, private[:])
			nativeToBytes(pub, c.numBytes, public[:])
			nativeToBytes(pub[c.numBytes:], c.numBytes, public[c.numWords:])
			clear(private[:])
			clear(random[:])
			return true
		}
	}
	return false
}

// SharedSecret is uECC_shared_secret: the x coordinate of priv * pub
// (big-endian, c.Bytes() bytes). rng gives the ladder a random initial Z
// (side-channel protection; it doesn't change the result). False if the
// RNG fails or the result is the point at infinity. pub isn't checked:
// call ValidPublicKey first, as the controllers' callers do.
func SharedSecret[R RNG](pub, priv, secret []byte, c *Curve, rng R) bool {
	var public [2 * numWords]uint32
	var private, tmp [numWords]uint32
	n := c.numWords
	bytesToNative(private[:], priv, (c.numNBits+7)/8)
	bytesToNative(public[:], pub, c.numBytes)
	bytesToNative(public[n:], pub[c.numBytes:], c.numBytes)
	// Regularise the private key's bit count, so its leading zeros don't
	// show in the time taken.
	carry := regularizeK(private[:], private[:], tmp[:], c)
	z := pick(private[:], tmp[:], carry)
	ok := generateRandomInt(rng, z, c.p[:], n)
	if ok {
		pointMult(public[:], public[:], pick(private[:], tmp[:], carry^1), z, c.numNBits+1, c)
		nativeToBytes(secret, c.numBytes, public[:])
		ok = pointIsZero(public[:], c) == 0
	}
	clear(public[:])
	clear(private[:])
	clear(tmp[:])
	return ok
}
