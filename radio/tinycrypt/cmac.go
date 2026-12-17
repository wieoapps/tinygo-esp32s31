// Copyright (c) 2026, Wieo AB (the Go port)
// SPDX-License-Identifier: BSD-3-Clause
// Ported from TinyCrypt as ESP-IDF has it (https://github.com/espressif/esp-idf,
// components/bt/common/tinycrypt), Copyright (c) 2017 Intel Corporation:
// SPDX-License-Identifier: BSD-3-Clause; Espressif's changes Copyright
// 2025-2026 Espressif Systems (Shanghai) CO LTD: SPDX-License-Identifier: Apache-2.0

package tinycrypt

// AES-CMAC (NIST SP 800-38B): TinyCrypt's cmac_mode.c.

// cmacMaxCalls is the number of updates before the key must change
// (2^48).
const cmacMaxCalls = 1 << 48

// CMAC is tc_cmac_struct, with the key schedule inside rather than
// pointed to.
type CMAC struct {
	iv             [AESBlockSize]byte
	k1, k2         [AESBlockSize]byte
	leftover       [AESBlockSize]byte
	leftoverOffset int
	countdown      uint64
	sched          AESKey
}

// gfDouble doubles in in GF(2^128) (byte 0 most significant), reduced by
// X^128 + X^7 + X^2 + X + 1.
func gfDouble(out, in *[AESBlockSize]byte) {
	var carry byte
	if in[0]>>7 != 0 {
		carry = 0x87
	}
	for i := AESBlockSize - 1; ; i-- {
		out[i] = in[i]<<1 ^ carry
		if i == 0 {
			break
		}
		carry = in[i] >> 7
	}
}

// Setup is tc_cmac_setup: the key schedule and the subkeys K1, K2.
func (s *CMAC) Setup(key *[AESKeySize]byte) {
	*s = CMAC{}
	s.sched.SetEncryptKey(key)
	s.sched.Encrypt(&s.iv, &s.iv)
	gfDouble(&s.k1, &s.iv)
	gfDouble(&s.k2, &s.k1)
	s.Init()
}

// Erase is tc_cmac_erase.
func (s *CMAC) Erase() { *s = CMAC{} }

// Init is tc_cmac_init: a new message with the same key.
func (s *CMAC) Init() {
	clear(s.iv[:])
	clear(s.leftover[:])
	s.leftoverOffset = 0
	s.countdown = cmacMaxCalls
}

// Update is tc_cmac_update; false once the key has been used 2^48 times.
// As the C, a call whose data fills a block left over from the call
// before encrypts it at once, as a block that isn't the last: a message
// given in pieces must not end exactly there (the MAC would be wrong).
// The controllers' callers give the whole message in one call.
func (s *CMAC) Update(data []byte) bool {
	if len(data) == 0 {
		return true
	}
	if s.countdown == 0 {
		return false
	}
	s.countdown--
	if s.leftoverOffset > 0 {
		// The last data didn't end on a block boundary.
		remaining := AESBlockSize - s.leftoverOffset
		if len(data) < remaining {
			copy(s.leftover[s.leftoverOffset:], data)
			s.leftoverOffset += len(data)
			return true
		}
		copy(s.leftover[s.leftoverOffset:], data[:remaining])
		data = data[remaining:]
		s.leftoverOffset = 0
		for i := range s.iv {
			s.iv[i] ^= s.leftover[i]
		}
		s.sched.Encrypt(&s.iv, &s.iv)
	}
	// CBC over every block but the last.
	for len(data) > AESBlockSize {
		for i := range s.iv {
			s.iv[i] ^= data[i]
		}
		s.sched.Encrypt(&s.iv, &s.iv)
		data = data[AESBlockSize:]
	}
	if len(data) > 0 {
		copy(s.leftover[:], data)
		s.leftoverOffset = len(data)
	}
	return true
}

// Final is tc_cmac_final: the tag, and the state erased.
func (s *CMAC) Final(tag *[AESBlockSize]byte) {
	k := &s.k1
	if s.leftoverOffset != AESBlockSize {
		// A short last block: padded, and K2.
		clear(s.leftover[s.leftoverOffset:])
		s.leftover[s.leftoverOffset] = 0x80
		k = &s.k2
	}
	for i := range s.iv {
		s.iv[i] ^= s.leftover[i] ^ k[i]
	}
	s.sched.Encrypt(tag, &s.iv)
	s.Erase()
}
