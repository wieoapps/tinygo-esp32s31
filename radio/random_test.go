// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

package radio

// Every random hook the blobs call draws from the TRNG (random.go): with
// a fake TRNG, each hook reads it, and the same state with other TRNG
// words gives other output. The tables (built for the S31 only) are
// checked in their source: each random slot holds one of these hooks.

import (
	"bytes"
	"os"
	"regexp"
	"testing"
	"unsafe"
)

// fakeTRNG counts its reads and returns words from a sequence.
type fakeTRNG struct {
	reads int
	next  uint32
}

func (f *fakeTRNG) word() uint32 {
	f.reads++
	f.next = f.next*1664525 + 1013904223
	return f.next
}

// withTRNG runs fn from a fixed rngState with a fake TRNG seeded with
// seed, and says how many TRNG words it read.
func withTRNG(t *testing.T, seed uint32, fn func()) int {
	t.Helper()
	oldState, oldWord := rngState, trngWord
	defer func() { rngState, trngWord = oldState, oldWord }()
	f := &fakeTRNG{next: seed}
	rngState = 0x12345678
	trngWord = f.word
	fn()
	return f.reads
}

func TestRandomHooksUseTRNG(t *testing.T) {
	hooks := []struct {
		name  string
		words int // TRNG words the call must read
		run   func(out []byte)
	}{
		{"rand (_rand, _random, os_random)", 1, func(out []byte) {
			w := rand()
			copy(out, unsafe.Slice((*byte)(unsafe.Pointer(&w)), 4))
		}},
		{"wr_btdm_osal_rand", 1, func(out []byte) {
			w := btRand()
			copy(out, unsafe.Slice((*byte)(unsafe.Pointer(&w)), 4))
		}},
		{"_get_random (32 bytes)", 8, func(out []byte) { getRandom(&out[0], 32) }},
		{"esp_fill_random (13 bytes)", 4, func(out []byte) { espFillRandom(&out[0], 13) }},
		{"btRNG.Fill (64 bytes, pairing keys)", 16, func(out []byte) { btRNG{}.Fill(out[:64]) }},
	}
	for _, h := range hooks {
		var a, b [64]byte
		na := withTRNG(t, 1, func() { h.run(a[:]) })
		nb := withTRNG(t, 2, func() { h.run(b[:]) })
		if na != h.words || nb != h.words {
			t.Errorf("%s: read %d TRNG words, want %d", h.name, na, h.words)
		}
		if bytes.Equal(a[:], b[:]) {
			t.Errorf("%s: same output with other TRNG words", h.name)
		}
	}
}

// The same TRNG word twice (reads faster than the TRNG refills) still
// gives different outputs, and the state never sticks at zero.
func TestRandomStuckTRNG(t *testing.T) {
	withTRNG(t, 0, func() {
		trngWord = func() uint32 { return 0xdeadbeef }
		seen := map[uint32]bool{}
		for range 1000 {
			w := rand()
			if seen[w] || w == 0 {
				t.Fatalf("repeated or zero output %#x", w)
			}
			seen[w] = true
		}
		rngState = 0
		trngWord = func() uint32 { return 0 }
		if rand() == 0 || rand() == 0 {
			t.Fatal("stuck at zero")
		}
	})
}

// The blobs' tables point their random slots at these hooks.
func TestRandomTables(t *testing.T) {
	for _, c := range []struct {
		file string
		slot string // the slot's comment in the table
		fn   string
	}{
		{"wifitab.go", "_rand", "rand"},
		{"wifitab.go", "_random", "rand"},
		{"wifitab.go", "_get_random", "getRandom"},
		{"btosi.go", "os_random", "rand"},
	} {
		src, err := os.ReadFile(c.file)
		if err != nil {
			t.Fatal(err)
		}
		re := regexp.MustCompile(`cfunc\((\w+)\),\s*// (0x[0-9a-f]+ )?` + c.slot + `\n`)
		m := re.FindSubmatch(src)
		if m == nil {
			t.Errorf("%s: no %s slot", c.file, c.slot)
			continue
		}
		if string(m[1]) != c.fn {
			t.Errorf("%s: %s is %s, want %s", c.file, c.slot, m[1], c.fn)
		}
	}
	// No other random source in the package: rand's xorshift is the only
	// state, and nothing but random.go defines a random hook.
	for _, f := range []string{"osi.go", "btosi.go", "libc.go", "wifitab.go", "coexosi.go"} {
		src, _ := os.ReadFile(f)
		if regexp.MustCompile(`(?m)^func (rand|getRandom|btRand|espFillRandom)\(`).Match(src) {
			t.Errorf("%s defines a random hook outside random.go", f)
		}
	}
}
