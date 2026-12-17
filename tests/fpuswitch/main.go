// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

// Command fpuswitch checks that goroutine switches keep the callee-saved
// float registers (fs0-fs11) on an ilp32f target: several goroutines keep
// float sums live across runtime.Gosched (so the compiler holds them in
// fs registers), and compare against the expected result. Run on QEMU with
// the qemu-hardfloat test target (tests/fpuswitch.sh). With TinyGo's
// unpatched task switch it is expected to fail.
package main

import "runtime"

//go:noinline
func work(seed float32, n int) float32 {
	a, b, c, d := seed, seed*2, seed*3, seed*4
	for i := 0; i < n; i++ {
		a = a*1.0001 + 1
		b = b*0.9999 + 2
		runtime.Gosched()
		c = c + a*0.5
		d = d - b*0.25
	}
	return a + b + c + d
}

func main() {
	const workers, n = 4, 200
	var want [workers]float32
	for i := range want {
		want[i] = workReference(float32(i+1), n)
	}
	done := make(chan [2]float32, workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			done <- [2]float32{float32(i), work(float32(i+1), n)}
		}(i)
	}
	ok := true
	for i := 0; i < workers; i++ {
		r := <-done
		w := want[int(r[0])]
		if r[1] != w {
			ok = false
			println("worker", int(r[0]), "got", r[1], "want", w)
		}
	}
	if ok {
		println("fpuswitch: PASS")
	} else {
		println("fpuswitch: FAIL")
	}
}

// workReference is work without the goroutine switches.
//
//go:noinline
func workReference(seed float32, n int) float32 {
	a, b, c, d := seed, seed*2, seed*3, seed*4
	for i := 0; i < n; i++ {
		a = a*1.0001 + 1
		b = b*0.9999 + 2
		nop()
		c = c + a*0.5
		d = d - b*0.25
	}
	return a + b + c + d
}

//go:noinline
func nop() {}
