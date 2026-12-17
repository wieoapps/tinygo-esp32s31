// Copyright (c) 2026, Wieo AB (the Go port)
// SPDX-License-Identifier: BSD-3-Clause
// Ported from TinyCrypt as ESP-IDF has it (https://github.com/espressif/esp-idf,
// components/bt/common/tinycrypt), Copyright (c) 2017 Intel Corporation:
// SPDX-License-Identifier: BSD-3-Clause; Espressif's changes Copyright
// 2025-2026 Espressif Systems (Shanghai) CO LTD: SPDX-License-Identifier: Apache-2.0

package tinycrypt

// HMAC-SHA-256: TinyCrypt's hmac.c.

// HMAC is tc_hmac_state_struct: the hash, then the inner and outer padded
// keys.
type HMAC struct {
	hash SHA256
	key  [2 * SHA256BlockSize]byte
}

func (h *HMAC) rekey(newKey []byte) {
	const innerPad, outerPad = 0x36, 0x5c
	i := 0
	for ; i < len(newKey); i++ {
		h.key[i] = innerPad ^ newKey[i]
		h.key[i+SHA256BlockSize] = outerPad ^ newKey[i]
	}
	for ; i < SHA256BlockSize; i++ {
		h.key[i] = innerPad
		h.key[i+SHA256BlockSize] = outerPad
	}
}

// zeroBlock is the dummy hash's input (never written; a local array of
// it went to TinyGo's heap).
var zeroBlock [SHA256BlockSize]byte

// SetKey is tc_hmac_set_key; false for an empty key (TC_CRYPTO_FAIL).
func (h *HMAC) SetKey(key []byte) bool {
	if len(key) == 0 {
		return false
	}
	if len(key) <= SHA256BlockSize {
		// As the C: a dummy hash of as many zeros, so the time taken
		// doesn't tell whether the key was longer than a block.
		var dummy SHA256
		var out [SHA256DigestSize]byte
		dummy.Init()
		dummy.Update(zeroBlock[:len(key)])
		dummy.Final(&out)
		h.rekey(key)
	} else {
		var d [SHA256DigestSize]byte
		h.hash.Init()
		h.hash.Update(key)
		h.hash.Final(&d)
		h.rekey(d[:])
		clear(d[:])
	}
	return true
}

// Init is tc_hmac_init.
func (h *HMAC) Init() {
	h.hash.Init()
	h.hash.Update(h.key[:SHA256BlockSize])
}

// Update is tc_hmac_update.
func (h *HMAC) Update(data []byte) {
	h.hash.Update(data)
}

// Final is tc_hmac_final (the tag is always the whole digest); the state
// is destroyed.
func (h *HMAC) Final(tag *[SHA256DigestSize]byte) {
	h.hash.Final(tag)
	h.hash.Init()
	h.hash.Update(h.key[SHA256BlockSize:])
	h.hash.Update(tag[:])
	h.hash.Final(tag)
	*h = HMAC{}
}
