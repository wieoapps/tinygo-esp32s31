// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

package radio

// Randomness for the blobs: every hook they call (Wi-Fi's _rand, _random
// and _get_random, esp_fill_random for the WPA supplicant's nonces and
// keys, the BT controller's wr_btdm_osal_rand and the LE os_random) and
// the pairing keys (btRNG) come from rand(), which mixes a TRNG word into
// every output. (Earlier versions used a xorshift seeded from the tick
// counter and the MAC alone, so WPA nonces and Bluetooth randoms could be
// predicted.)
//
// No build tag: the host test (random_test.go) runs these with a fake
// TRNG. On the S31, osi.go sets trngWord to the TRNG's output register
// and seeds rngState; enableTRNG (bt.go) starts the TRNG before Wi-Fi or
// Bluetooth start.

import "unsafe"

var (
	// rngState is the xorshift state, fed back from every output.
	rngState uint32
	// trngWord reads a TRNG word.
	trngWord func() uint32
)

// rand is a TRNG word mixed with a xorshift step of the state (so reads
// faster than the TRNG refills still differ); the result is the next
// state.
func rand() uint32 {
	x := rngState
	x ^= x << 13
	x ^= x >> 17
	x ^= x << 5
	x ^= trngWord()
	if x == 0 {
		x = 1 // xorshift's fixed point
	}
	rngState = x
	return x
}

// fillRandom fills b, four bytes per rand().
func fillRandom(b []byte) {
	for len(b) > 0 {
		w := rand()
		n := min(len(b), 4)
		for i := range n {
			b[i] = byte(w >> (8 * i))
		}
		b = b[n:]
	}
}

// getRandom is the Wi-Fi blob's _get_random.
func getRandom(buf *byte, n uintptr) int32 {
	fillRandom(unsafe.Slice(buf, n))
	return 0
}

//export esp_fill_random
func espFillRandom(buf *byte, n uintptr) { fillRandom(unsafe.Slice(buf, n)) }

//export wr_btdm_osal_rand
func btRand() int32 { return int32(rand()) }

// btRNG is the pairing keys' and ECDH's random source (tinycrypt.RNG).
type btRNG struct{}

func (btRNG) Fill(b []byte) bool {
	fillRandom(b)
	return true
}
