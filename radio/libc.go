// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

//go:build esp32s31

package radio

// What the WPA supplicant (libwpa_supplicant.a) and the blobs ask of the
// C library and of ESP-IDF beyond the adapters' tables.

import "unsafe"

//export vTaskDelay
func vTaskDelay(ticks uint32) { taskDelay(ticks) }

// struct timeval as picolibc has it: a 64-bit tv_sec, then tv_usec.
type timeval struct {
	sec  int64
	usec int32
}

//export gettimeofday
func gettimeofday(tv *timeval, tz unsafe.Pointer) int32 {
	if tv != nil {
		us := espTimerGetTime()
		tv.sec = us / 1000000
		tv.usec = int32(us % 1000000)
	}
	return 0
}

// esp_fill_random: random.go.

//export usleep
func usleep(us uint32) int32 {
	ms := (us + 999) / 1000
	if ms == 0 {
		ms = 1
	}
	taskDelay(uint32(taskMsToTick(ms)))
	return 0
}

//export sleep
func sleep(s uint32) uint32 {
	taskDelay(uint32(taskMsToTick(s * 1000)))
	return 0
}

//export esp_event_post
func espEventPost(base *byte, id int32, data unsafe.Pointer, size uintptr, ticks uint32) int32 {
	return eventPost(base, id, data, size, ticks)
}

var assertTag = [7]byte{'a', 's', 's', 'e', 'r', 't', 0}

// An assert in the supplicant: logged (its expression), then the thread
// spins, as C's did.
//
//export __assert_func
func assertFunc(file *byte, line int32, fn, expr *byte) {
	if expr == nil {
		expr = &assertTag[0]
	}
	logLine(1, &assertTag[0], expr, int32(len(cstrN(expr, 100))))
	for {
	}
}

// The C library's allocator, for the blobs and the supplicant (they call
// malloc/free directly, e.g. hal_crypto_set_key_entry): linked with
// --wrap so it takes from the radio arena, never TinyGo's GC heap, which
// core 1 must not touch. A pointer from elsewhere goes back where it came
// from.

//export __real_free
func realFree(p unsafe.Pointer)

//export __real_realloc
func realRealloc(p unsafe.Pointer, n uintptr) unsafe.Pointer

//export __wrap_malloc
func wrapMalloc(n uintptr) unsafe.Pointer { return malloc(n) }

//export __wrap_calloc
func wrapCalloc(n, size uintptr) unsafe.Pointer { return calloc(n, size) }

//export __wrap_realloc
func wrapRealloc(p unsafe.Pointer, n uintptr) unsafe.Pointer {
	if p != nil && !inArena(p) {
		return realRealloc(p, n)
	}
	return realloc(p, n)
}

//export __wrap_free
func wrapFree(p unsafe.Pointer) {
	if p == nil {
		return
	}
	if inArena(p) {
		free(p)
	} else {
		realFree(p)
	}
}
