// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

package ring

import (
	"bytes"
	"math/rand"
	"runtime"
	"sync"
	"testing"
)

// Random packet sizes through a small ring, one goroutine each side: every
// packet arrives whole and in order.
func TestRingOrder(t *testing.T) {
	for _, size := range []int{9, 64, 101, 1024} {
		var r Ring
		r.Init(make([]byte, size))
		const n = 50000
		rng := rand.New(rand.NewSource(int64(size)))
		lens := make([]int, n)
		for i := range lens {
			lens[i] = 1 + rng.Intn(r.MaxPacket())
		}
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			p := make([]byte, size)
			for i := 0; i < n; i++ {
				for k := 0; k < lens[i]; k++ {
					p[k] = byte(i + k)
				}
				for !r.Put(p[:lens[i]]) {
					runtime.Gosched()
				}
			}
		}()
		got := make([]byte, size)
		want := make([]byte, size)
		for i := 0; i < n; i++ {
			m := r.Get(got)
			for m == 0 {
				runtime.Gosched()
				m = r.Get(got)
			}
			for k := 0; k < lens[i]; k++ {
				want[k] = byte(i + k)
			}
			if m != lens[i] || !bytes.Equal(got[:m], want[:m]) {
				t.Fatalf("size %d packet %d: got %d bytes, want %d", size, i, m, lens[i])
			}
		}
		wg.Wait()
		if !r.Empty() {
			t.Fatalf("size %d: not empty at the end", size)
		}
	}
}
