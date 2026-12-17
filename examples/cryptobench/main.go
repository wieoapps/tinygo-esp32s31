// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

//go:build esp32s31

// Command cryptobench times the Bluetooth pairing crypto on core 1 under
// the kernel, where the controller calls it: P-192/P-256 key generation,
// ECDH and public key validation, SHA-256, HMAC-SHA-256, an AES-128 block
// and AES-CMAC, each over 100 runs, min/median/max from the SYSTIMER
// (runtime.Ticks, 16 MHz). Core 0 prints the results.
//
//	tools/radiobuild.sh examples/cryptobench out/cryptobench
package main

import (
	"runtime"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/wieoapps/tinygo-esp32s31/kernel"
)

const runs = 100

// A result: ticks per operation, min/median/max over the runs.
type result struct {
	name          string
	min, med, max uint64 // ticks*100 (hundredths of a tick) per op
	fail          bool
}

var (
	results [24]result
	nres    atomic.Uint32
	done    atomic.Uint32
	stack   [32 * 1024]byte
	samples [runs]uint64

	// Buffers: globals, so nothing escapes to the GC heap (core 1 has
	// none).
	msg           [16 * 1024]byte
	key16         [16]byte
	key32         [32]byte
	digest        [32]byte
	tag16         [16]byte
	blkIn, blkOut [16]byte
	pubA, pubB    [64]byte
	privA, privB  [32]byte
	secret        [32]byte
	rngX          uint32 = 0x9E3779B9
)

// benchRand is the benches' random source: a xorshift (repeatable runs;
// the speed of the hardware RNG isn't what is measured).
func benchRand() uint32 {
	x := rngX
	x ^= x << 13
	x ^= x >> 17
	x ^= x << 5
	rngX = x
	return x
}

func benchFill(b []byte) {
	for i := range b {
		b[i] = byte(benchRand())
	}
}

// The operations; op runs one. No closures (their contexts would go on
// the GC heap, which core 1 doesn't have).
const (
	opKeygen = iota
	opECDH
	opValidate
	opSHA64
	opSHA1K
	opSHA16K
	opHMAC64
	opHMAC1K
	opAES
	opCMAC64
	opCMAC1K
)

var (
	curP256 bool
	curN    = 24
)

func op(id int) bool {
	n := curN
	switch id {
	case opKeygen:
		return makeKey(curP256, pubA[:2*n], privA[:n])
	case opECDH:
		return ecdh(curP256, pubB[:2*n], privA[:n], secret[:n])
	case opValidate:
		return valid(curP256, pubB[:2*n]) == 0
	case opSHA64:
		sha256(msg[:64], &digest)
	case opSHA1K:
		sha256(msg[:1024], &digest)
	case opSHA16K:
		sha256(msg[:], &digest)
	case opHMAC64:
		return hmac(key32[:], msg[:64], &digest)
	case opHMAC1K:
		return hmac(key32[:], msg[:1024], &digest)
	case opAES:
		aesBlock(&blkOut, &blkIn)
	case opCMAC64:
		return cmac(&key16, msg[:64], &tag16)
	case opCMAC1K:
		return cmac(&key16, msg[:1024], &tag16)
	}
	return true
}

// measure runs op id runs times (each sample k calls) and records the
// result.
func measure(name string, k int, id int) {
	ok := true
	for r := range runs {
		t0 := runtime.Ticks()
		for range k {
			if !op(id) {
				ok = false
			}
		}
		samples[r] = (runtime.Ticks() - t0) * 100 / uint64(k)
	}
	// Insertion sort: no allocation.
	for i := 1; i < runs; i++ {
		for j := i; j > 0 && samples[j] < samples[j-1]; j-- {
			samples[j], samples[j-1] = samples[j-1], samples[j]
		}
	}
	i := nres.Load()
	results[i] = result{name, samples[0], samples[runs/2], samples[runs-1], !ok}
	nres.Store(i + 1)
}

func bench(uintptr) {
	benchFill(msg[:])
	benchFill(key16[:])
	benchFill(key32[:])
	benchFill(blkIn[:])
	curP256, curN = false, 24
	makeKey(false, pubB[:48], privB[:24])
	measure("P-192 keygen", 1, opKeygen)
	measure("P-192 ECDH", 1, opECDH)
	measure("P-192 validate", 1, opValidate)
	curP256, curN = true, 32
	makeKey(true, pubB[:64], privB[:32])
	measure("P-256 keygen", 1, opKeygen)
	measure("P-256 ECDH", 1, opECDH)
	measure("P-256 validate", 1, opValidate)
	measure("SHA-256 64 B", 10, opSHA64)
	measure("SHA-256 1 KB", 1, opSHA1K)
	measure("SHA-256 16 KB", 1, opSHA16K)
	measure("HMAC-SHA-256 64 B", 10, opHMAC64)
	measure("HMAC-SHA-256 1 KB", 1, opHMAC1K)
	aesSetKey(&key16)
	measure("AES-128 block", 10, opAES)
	measure("AES-CMAC 64 B", 10, opCMAC64)
	measure("AES-CMAC 1 KB", 1, opCMAC1K)
	done.Store(1)
	for {
		kernel.Sleep(1000)
	}
}

// us formats hundredths of a tick (16 MHz) as microseconds with two
// decimals (core 0 only: it allocates).
func us(h uint64) string {
	v := h / 16 // hundredths of a µs
	f := strconv.FormatUint(v%100+100, 10)
	return strconv.FormatUint(v/100, 10) + "." + f[1:]
}

func main() {
	time.Sleep(2 * time.Second)
	println("cryptobench: runs", runs, "start")
	runtime.StartCore1(func() {
		kernel.Run(func() { kernel.Spawn(bench, 0, stack[:], 5) })
	})
	shown := uint32(0)
	for {
		for n := nres.Load(); shown < n; shown++ {
			r := &results[shown]
			fail := ""
			if r.fail {
				fail = " FAILED"
			}
			println("cryptobench:", r.name+": us min", us(r.min), "median", us(r.med), "max", us(r.max)+fail)
		}
		if done.Load() != 0 && shown == nres.Load() {
			println("cryptobench: done")
			time.Sleep(10 * time.Second)
			continue
		}
		time.Sleep(100 * time.Millisecond)
	}
}
