// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

//go:build esp32s31

package main

// A TCP throughput measurement: with tput=host:port set (-X main.tput=...),
// wifijoin sends zeros to host:port for 20 s, then reads from host:port+1
// for 20 s, and prints both rates. On the other end, for example:
// nc -l port >/dev/null and nc -l port+1 </dev/zero.

import (
	"context"
	"net/netip"
	"time"
)

var tput string

func throughput(ns *netStack) {
	ap, err := netip.ParseAddrPort(tput)
	if err != nil {
		println("tput: bad address", tput)
		return
	}
	d := ns.dialer(8192, 8192)
	up := netip.AddrPortFrom(ap.Addr(), ap.Port())
	c, err := d.dial(context.Background(), up)
	if err != nil {
		println("tput: up dial FAILED:", err.Error())
		return
	}
	buf := make([]byte, 1460)
	var n int64
	t0 := time.Now()
	for time.Since(t0) < 20*time.Second {
		k, err := c.Write(buf)
		n += int64(k)
		if err != nil {
			println("tput: up write:", err.Error())
			break
		}
	}
	dt := time.Since(t0)
	c.Close()
	println("tput: up", n, "bytes in", dt.Milliseconds(), "ms =", n*8/dt.Milliseconds(), "kbit/s")
	time.Sleep(2 * time.Second)
	down := netip.AddrPortFrom(ap.Addr(), ap.Port()+1)
	c, err = d.dial(context.Background(), down)
	if err != nil {
		println("tput: down dial FAILED:", err.Error())
		return
	}
	n = 0
	t0 = time.Now()
	for time.Since(t0) < 20*time.Second {
		k, err := c.Read(buf)
		n += int64(k)
		if err != nil {
			println("tput: down read:", err.Error())
			break
		}
	}
	dt = time.Since(t0)
	c.Close()
	println("tput: down", n, "bytes in", dt.Milliseconds(), "ms =", n*8/dt.Milliseconds(), "kbit/s")
}
