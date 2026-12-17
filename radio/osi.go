// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause
// Register sequences ported from esp-hal (https://github.com/esp-rs/esp-hal),
// Copyright 2021 esp-rs: SPDX-License-Identifier: MIT OR Apache-2.0

//go:build esp32s31

package radio

// The OS adapter Espressif's Wi-Fi blob calls (wifi_osi_funcs_t, the
// table in wifitab.go), on the radio kernel of core 1.
// Behaviour follows esp-radio's adapter (esp-hal, MIT/Apache-2.0).
//
// Everything here runs on core 1, in blob threads or the interrupt trap:
// no GC heap, no goroutines, no time, no println. The blob's objects
// (semaphores, queues, stacks, buffers) come from Arena.

import (
	"device/esp"
	"device/riscv"
	"runtime"
	"sync/atomic"
	"unsafe"

	"github.com/wieoapps/tinygo-esp32s31/kernel"
)

// Arena is the blobs' memory. Init gives it its bytes (radio.Start).
var Arena kernel.Arena

func envIsChip() bool { return true }

// Interrupts: the blob's handler 1 serves the Wi-Fi MAC and power
// sources (esp-radio esp32s31.rs: MODEM_WIFI_MAC, MODEM_WIFI_PWR).
const (
	srcWifiMAC = 120
	srcWifiPwr = 122
)

var (
	isrFn, isrArg   unsafe.Pointer
	wifiLines       [2]uint32
	wifiIntsEnabled bool
)

// SetIntrCalls records the blob's set_intr calls (bring-up): source,
// number, priority.
var (
	SetIntrCalls [8][3]uint32
	SetIntrN     atomic.Uint32
)

func setIntr(cpu int32, source, num uint32, prio int32) {
	if n := SetIntrN.Load(); n < 8 {
		SetIntrCalls[n] = [3]uint32{source, num, uint32(prio)}
		SetIntrN.Store(n + 1)
	}
}

func clearIntr(source, num uint32) {}

func setISR(n int32, f, arg unsafe.Pointer) {
	if n == 1 {
		isrFn, isrArg = f, arg
	}
}

// WifiIRQs counts the Wi-Fi MAC/power interrupts (bring-up).
var WifiIRQs atomic.Uint32

// WifiIRQsBy counts them by source: 0 the MAC's, 1 the power controller's.
var WifiIRQsBy [2]atomic.Uint32

func wifiISR(which uintptr) {
	WifiIRQs.Add(1)
	WifiIRQsBy[which&1].Add(1)
	if isrFn != nil {
		call1(isrFn, isrArg)
	}
}

// IntsOn, IntsOff count the blob's calls (bring-up).
var IntsOn, IntsOff atomic.Uint32

// WifiLines are the CLIC lines the Wi-Fi interrupts use (0: none yet).
func WifiLines() [2]uint32 { return wifiLines }

// IntsMask is the last mask the blob turned on (bring-up).
var IntsMask atomic.Uint32

func intsOn(mask uint32) {
	IntsOn.Add(1)
	IntsMask.Store(mask)
	if mask&2 == 0 || wifiIntsEnabled {
		return
	}
	wifiIntsEnabled = true
	if wifiLines[0] == 0 {
		wifiLines[0] = kernel.Attach(srcWifiMAC, wifiISR, 0)
		wifiLines[1] = kernel.Attach(srcWifiPwr, wifiISR, 1)
	} else {
		kernel.Enable(wifiLines[0], true)
		kernel.Enable(wifiLines[1], true)
	}
}

func intsOff(mask uint32) {
	IntsOff.Add(1)
	if mask&2 == 0 || !wifiIntsEnabled {
		return
	}
	wifiIntsEnabled = false
	kernel.Enable(wifiLines[0], false)
	kernel.Enable(wifiLines[1], false)
}

func isFromISR() bool { return kernel.InTrap }

func spinLockCreate() unsafe.Pointer { return Arena.Alloc(4) }

func spinLockDelete(p unsafe.Pointer) { Arena.Free(p) }

func wifiIntDisable(mux unsafe.Pointer) uint32 {
	return uint32(riscv.DisableInterrupts())
}

func wifiIntRestore(mux unsafe.Pointer, m uint32) {
	riscv.EnableInterrupts(uintptr(m))
}

func taskYieldFromISR() {} // the trap switches on its way out

// Semaphores.

func semphrCreate(max, init uint32) unsafe.Pointer {
	s := (*kernel.Sem)(Arena.Alloc(unsafe.Sizeof(kernel.Sem{})))
	if s != nil {
		s.Init(init, max)
	}
	return unsafe.Pointer(s)
}

func semphrDelete(s unsafe.Pointer) { Arena.Free(s) }

func semphrTake(s unsafe.Pointer, ticks uint32) int32 {
	return b32((*kernel.Sem)(s).TakeFor(ticks))
}

func semphrGive(s unsafe.Pointer) int32 {
	return b32((*kernel.Sem)(s).Give())
}

var threadSems [kernel.MaxThreads]*kernel.Sem

func wifiThreadSemphrGet() unsafe.Pointer {
	n := kernel.Current()
	if threadSems[n] == nil {
		threadSems[n] = (*kernel.Sem)(semphrCreate(1, 0))
	}
	return unsafe.Pointer(threadSems[n])
}

func b32(b bool) int32 {
	if b {
		return 1
	}
	return 0
}

// Mutexes (all recursive: a plain one is never locked twice by its owner).

func mutexCreate() unsafe.Pointer {
	m := (*kernel.Mutex)(Arena.Alloc(unsafe.Sizeof(kernel.Mutex{})))
	if m != nil {
		m.Init()
	}
	return unsafe.Pointer(m)
}

func recursiveMutexCreate() unsafe.Pointer { return mutexCreate() }

func mutexDelete(m unsafe.Pointer) { Arena.Free(m) }

func mutexLock(m unsafe.Pointer) int32 { return b32((*kernel.Mutex)(m).Lock(kernel.Forever)) }

func mutexUnlock(m unsafe.Pointer) int32 { return b32((*kernel.Mutex)(m).Unlock()) }

// Queues: the struct and its items in one block.

func queueCreate(n, size uint32) unsafe.Pointer {
	qs := (unsafe.Sizeof(kernel.Queue{}) + 7) &^ 7
	p := Arena.Alloc(qs + uintptr(n*size))
	if p == nil {
		return nil
	}
	q := (*kernel.Queue)(p)
	q.Init(unsafe.Add(p, qs), n, size)
	return p
}

func queueDelete(q unsafe.Pointer) { Arena.Free(q) }

func queueSend(q, item unsafe.Pointer, ticks uint32) int32 {
	return b32((*kernel.Queue)(q).Send(item, ticks, false))
}

func queueSendFromISR(q, item, woken unsafe.Pointer) int32 {
	ok := (*kernel.Queue)(q).SendFromISR(item)
	if woken != nil {
		*(*int32)(woken) = 1
	}
	return b32(ok)
}

func queueSendToBack(q, item unsafe.Pointer, ticks uint32) int32 {
	return b32((*kernel.Queue)(q).Send(item, ticks, false))
}

func queueSendToFront(q, item unsafe.Pointer, ticks uint32) int32 {
	return b32((*kernel.Queue)(q).Send(item, ticks, true))
}

func queueRecv(q, item unsafe.Pointer, ticks uint32) int32 {
	return b32((*kernel.Queue)(q).Recv(item, ticks))
}

func queueMsgWaiting(q unsafe.Pointer) uint32 { return (*kernel.Queue)(q).Waiting() }

// The blob's own queues come wrapped: wifi_create_queue returns a pointer
// to the handle (ESP-IDF's wifi_static_queue_t, esp-radio's boxed handle).
func wifiCreateQueue(n, size int32) unsafe.Pointer {
	h := (*unsafe.Pointer)(Arena.Alloc(unsafe.Sizeof(unsafe.Pointer(nil))))
	if h == nil {
		return nil
	}
	*h = queueCreate(uint32(n), uint32(size))
	return unsafe.Pointer(h)
}

func wifiDeleteQueue(q unsafe.Pointer) {
	if q != nil {
		Arena.Free(*(*unsafe.Pointer)(q))
		Arena.Free(q)
	}
}

// Event groups.

func eventGroupCreate() unsafe.Pointer {
	e := (*kernel.EventGroup)(Arena.Alloc(unsafe.Sizeof(kernel.EventGroup{})))
	if e != nil {
		e.Init()
	}
	return unsafe.Pointer(e)
}

func eventGroupDelete(e unsafe.Pointer) { Arena.Free(e) }

func eventGroupSetBits(e unsafe.Pointer, bits uint32) uint32 {
	return (*kernel.EventGroup)(e).Set(bits)
}

func eventGroupClearBits(e unsafe.Pointer, bits uint32) uint32 {
	return (*kernel.EventGroup)(e).Clear(bits)
}

func eventGroupWaitBits(e unsafe.Pointer, bits uint32, clear, all int32, ticks uint32) uint32 {
	return (*kernel.EventGroup)(e).Wait(bits, clear != 0, all != 0, ticks)
}

// Tasks: kernel threads; the handle is the thread number + 1.

var tasks [kernel.MaxThreads]struct {
	fn, arg unsafe.Pointer
	stack   unsafe.Pointer
}

func taskMain(n uintptr) {
	t := &tasks[n]
	call1(t.fn, t.arg)
	kernel.Exit()
}

// MaxPrio is the highest task priority the blobs may use; kernel
// priorities are the blobs' plus 1 (0 is the idle thread's).
const MaxPrio = 25

func taskCreatePinned(fn unsafe.Pointer, name *byte, stack uint32, arg unsafe.Pointer, prio uint32, handle unsafe.Pointer, core uint32) int32 {
	return taskCreate(fn, name, stack, arg, prio, handle)
}

func taskCreate(fn unsafe.Pointer, name *byte, stack uint32, arg unsafe.Pointer, prio uint32, handle unsafe.Pointer) int32 {
	if stack < 2048 {
		stack = 2048
	}
	mem := Arena.Alloc(uintptr(stack))
	if mem == nil {
		return 0
	}
	if prio > MaxPrio {
		prio = MaxPrio
	}
	// The slot is the thread's number: Spawn takes the lowest free one,
	// so find it first (interrupts off: nothing else spawns meanwhile).
	m := riscv.DisableInterrupts()
	slot := -1
	for i := 1; i < kernel.MaxThreads; i++ {
		if !kernel.Used(i) {
			slot = i
			break
		}
	}
	if slot < 0 {
		riscv.EnableInterrupts(m)
		Arena.Free(mem)
		return 0
	}
	tasks[slot].fn, tasks[slot].arg, tasks[slot].stack = fn, arg, mem
	n := kernel.Spawn(taskMain, uintptr(slot), unsafe.Slice((*byte)(mem), stack), uint8(prio+1))
	riscv.EnableInterrupts(m)
	if n != slot {
		return 0
	}
	TasksCreated.Add(1)
	if handle != nil {
		*(*uintptr)(handle) = uintptr(n + 1)
	}
	return 1
}

// TasksCreated counts the blobs' tasks (bring-up).
var TasksCreated atomic.Uint32

func taskDelete(h unsafe.Pointer) {
	n := int(uintptr(h)) - 1
	if h == nil || n == kernel.Current() {
		kernel.Exit()
	}
	kernel.Kill(n)
}

func taskDelay(ticks uint32) { kernel.Sleep(ticks) }

func taskMsToTick(ms uint32) int32 { return int32(ms * kernel.TickHz / 1000) }

func taskGetCurrentTask() unsafe.Pointer { return unsafe.Pointer(uintptr(kernel.Current() + 1)) }

func taskGetMaxPriority() int32 { return MaxPrio }

// Memory.

func malloc(n uintptr) unsafe.Pointer { return Arena.Alloc(n) }

func inArena(p unsafe.Pointer) bool {
	a := uintptr(p)
	b := uintptr(unsafe.Pointer(&arenaMem[0]))
	return a >= b && a < b+uintptr(len(arenaMem))
}

func free(p unsafe.Pointer) { Arena.Free(p) }

func zalloc(n uintptr) unsafe.Pointer {
	p := Arena.Alloc(n)
	if p != nil {
		clear(unsafe.Slice((*byte)(p), n))
	}
	return p
}

func calloc(n, size uintptr) unsafe.Pointer { return zalloc(n * size) }

func realloc(p unsafe.Pointer, n uintptr) unsafe.Pointer {
	if p == nil {
		return Arena.Alloc(n)
	}
	old := Arena.Size(p)
	if n <= old {
		return p
	}
	q := Arena.Alloc(n)
	if q != nil {
		copy(unsafe.Slice((*byte)(q), old), unsafe.Slice((*byte)(p), old))
		Arena.Free(p)
	}
	return q
}

func getFreeHeapSize() uint32 { return uint32(Arena.Available()) }

// Events: the blob posts Wi-Fi events (wifi_event_t ids); core 0 reads
// them from Events.

// Event is one posted event: its id and up to 48 bytes of its data.
type Event struct {
	ID   int32
	Len  uint32
	Data [48]byte
}

// Events is a ring the blob's thread writes and core 0 reads.
var (
	Events     [16]Event
	EventsHead atomic.Uint32 // written by core 1
)

func eventPost(base *byte, id int32, data unsafe.Pointer, size uintptr, ticks uint32) int32 {
	n := EventsHead.Load()
	e := &Events[n%uint32(len(Events))]
	e.ID, e.Len = id, uint32(size)
	if data != nil {
		copy(e.Data[:], unsafe.Slice((*byte)(data), min(size, uintptr(len(e.Data)))))
	}
	EventsHead.Store(n + 1)
	if isBase(base, "WIFI_EVENT") {
		noteStation(id, data, size)
	}
	return 0
}

// Randomness (random.go): every hook draws from the TRNG. The xorshift
// state starts from the counter and the MAC; trngWord is the TRNG's
// output register.
func init() {
	rngState = uint32(runtime.Ticks()) ^ esp.EFUSE.RD_MAC_SYS0.Get() | 1
	trngWord = trngRead
}

// trngRead is the TRNG's output word (ESP-IDF rng_ll_read_data:
// TRNG_CRC_SYNC_DATA_REG). esp_random waits 16 APB cycles between reads
// so each word gets fresh entropy; the xorshift state in rand() makes up
// for reads that come faster than that.
func trngRead() uint32 {
	const trngCRCSyncData = 0x20814000 + 0x48
	return reg(trngCRCSyncData).Get()
}

func nothing() {}

func zero() int32 { return 0 }

func null() unsafe.Pointer { return nil }

func nvsFail() int32 { return 0x1102 } // ESP_ERR_NVS_NOT_FOUND

// The PHY, for the Wi-Fi blob (esp-radio phy_enable: PHY on, then the
// baseband watchdog as ESP-IDF sets it on the S31).

//export set_bb_wdg
func setBBWdg(busyChk, srchChk bool, maxBusy, maxSrch uint16, rstEn, intEn, clr bool)

// PhyEnables counts the blob's PHY enables (bring-up).
var PhyEnables atomic.Uint32

//export phy_wifi_enable_set
func phyWifiEnableSet(on uint8)

// ESP-IDF's esp_phy_enable_wrapper for the S31 (esp_wifi/esp32s31/
// esp_adapter.c): the PHY, then the radio into the Wi-Fi RX state, then
// the baseband watchdog. Without the RX state it sent but never heard
// (scans found nothing); esp-radio leaves it out on the S31.
func phyEnableOSI() {
	PhyEnables.Add(1)
	phyRefs++
	if phyRefs > 1 {
		return
	}
	EnablePhy()
	if PhyWifiEnableSet {
		phyWifiEnableSet(1)
	}
	setBBWdg(true, false, 0x18, 0xaa, false, false, false)
}

func phyDisableOSI() {
	PhyDisables.Add(1)
	if PhyWifiEnableSet {
		phyWifiEnableSet(0)
	}
	if phyRefs == 0 {
		return
	}
	phyRefs--
	if phyRefs == 0 {
		// esp-phy decrease_ref_count: RF off, temperature sensor off; the
		// next enable runs phy_wakeup_init.
		phyCloseRF()
		phyXpdTsens()
	}
}

// PhyDisables counts the blob's PHY disables (bring-up).
var (
	PhyDisables atomic.Uint32
	phyRefs     int
)

//export phy_close_rf
func phyCloseRF()

//export phy_xpd_tsens
func phyXpdTsens()

// PhyWifiEnableSet: call the ROM's phy_wifi_enable_set on PHY enable and
// disable, as ESP-IDF's S31 adapter does; esp-phy calls it only on combo
// PHYs, which the S31's isn't (esp-metadata phy.combo_module = false).
var PhyWifiEnableSet = false

func phyUpdateCountryInfo(country *byte) int32 { return 0 }

// MAC returns the chip's base MAC (eFuse), the Wi-Fi station's.
func MAC() [6]byte {
	lo, hi := esp.EFUSE.RD_MAC_SYS0.Get(), esp.EFUSE.RD_MAC_SYS1.Get()
	return [6]byte{byte(hi >> 8), byte(hi), byte(lo >> 24), byte(lo >> 16), byte(lo >> 8), byte(lo)}
}

func readMAC(mac *byte, kind uint32) int32 {
	m := MAC()
	if kind > 2 {
		return -1
	}
	m[5] += byte(kind) // STA, AP +1, BT +2 (ESP-IDF's default derivation)
	copy(unsafe.Slice(mac, 6), m[:])
	return 0
}

func wifiResetMAC() { resetWifiMAC() }

func wifiClockEnable() { enableWifiClocks(true) }

// The blob turns its clocks off at every doze; as ESP-IDF
// (modem_clock_configure_wifi_status) and esp-radio do, they stay on
// while the driver is up: turned off, the radio no longer heard anything
// (a scan found no networks).
func wifiClockDisable() {}

// Time: microseconds since boot (the SYSTIMER counts at 16 MHz).
func espTimerGetTime() int64 { return int64(runtime.Ticks() / 16) }

func getTime(t unsafe.Pointer) int32 { return -1 }

// slowclk_cal_get: the RTC slow clock's period in µs with 12 fractional
// bits; the RC slow oscillator runs near 136 kHz.
func slowclkCalGet() uint32 { return 1_000_000 << 12 / 136_000 }

func logTimestamp() uint32 { return kernel.Ticks() }

// Logs: lines from the blob (logWritev formats them) into a ring that
// core 0 prints.

// LogLine is one line of the blobs' log.
type LogLine struct {
	Tick  uint32 // kernel ticks (ms) when logged
	Level uint32
	Len   uint32
	Text  [120]byte
}

var (
	Logs     [32]LogLine
	LogsHead atomic.Uint32
)

func logLine(level uint32, tag *byte, text *byte, n int32) {
	if level > LogLevel || n <= 1 {
		return
	}
	// ESP-IDF's log macros arrive in three calls: "D (226) wifi:", the
	// message, "\n". Keep the message.
	if t := unsafe.Slice(text, n); n < 24 && t[1] == ' ' && t[2] == '(' {
		return
	}
	i := LogsHead.Load()
	l := &Logs[i%uint32(len(Logs))]
	l.Tick = kernel.Ticks()
	l.Level = level
	k := copy(l.Text[:], cstr(tag))
	k += copy(l.Text[k:], ": ")
	k += copy(l.Text[k:], unsafe.Slice(text, n))
	l.Len = uint32(k)
	LogsHead.Store(i + 1)
}

// LogLevel is the most verbose blob log level kept (ESP_LOG_*: 1 error,
// 2 warn, 3 info, 4 debug, 5 verbose).
var LogLevel uint32 = 5

// isBase compares an event base with name byte by byte: a string
// conversion could take the GC heap, which core 1 must not.
func isBase(base *byte, name string) bool {
	b := cstr(base)
	if len(b) != len(name) {
		return false
	}
	for i := range b {
		if b[i] != name[i] {
			return false
		}
	}
	return true
}

func cstr(s *byte) []byte {
	if s == nil {
		return nil
	}
	n := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(s), n)) != 0 && n < 40 {
		n++
	}
	return unsafe.Slice(s, n)
}

func disable() uintptr { return riscv.DisableInterrupts() }
func enable(m uintptr) { riscv.EnableInterrupts(m) }
