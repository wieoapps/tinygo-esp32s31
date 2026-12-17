// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

//go:build esp32s31

package main

// The operations, on radio/tinycrypt.

import "github.com/wieoapps/tinygo-esp32s31/radio/tinycrypt"

type rng struct{}

func (rng) Fill(b []byte) bool { benchFill(b); return true }

func curve(p256 bool) *tinycrypt.Curve {
	if p256 {
		return tinycrypt.P256()
	}
	return tinycrypt.P192()
}

func makeKey(p256 bool, pub, priv []byte) bool {
	return tinycrypt.MakeKey(pub, priv, curve(p256), rng{})
}

func ecdh(p256 bool, pub, priv, out []byte) bool {
	return tinycrypt.SharedSecret(pub, priv, out, curve(p256), rng{})
}

func valid(p256 bool, pub []byte) int { return tinycrypt.ValidPublicKey(pub, curve(p256)) }

func sha256(m []byte, d *[32]byte) {
	var s tinycrypt.SHA256
	s.Init()
	s.Update(m)
	s.Final(d)
}

func hmac(k, m []byte, d *[32]byte) bool {
	var h tinycrypt.HMAC
	if !h.SetKey(k) {
		return false
	}
	h.Init()
	h.Update(m)
	h.Final(d)
	return true
}

var sched tinycrypt.AESKey

func aesSetKey(k *[16]byte)      { sched.SetEncryptKey(k) }
func aesBlock(out, in *[16]byte) { sched.Encrypt(out, in) }

func cmac(k *[16]byte, m []byte, t *[16]byte) bool {
	var s tinycrypt.CMAC
	s.Setup(k)
	if !s.Update(m) {
		return false
	}
	s.Final(t)
	return true
}
