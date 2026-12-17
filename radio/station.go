// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

//go:build esp32s31

package radio

// The station: joining a network and its Ethernet frames, between the
// blob on core 1 and the network stack on core 0. The cores share three
// rings: received frames (core 1 → 0), frames to send and commands
// (core 0 → 1). Core 0 kicks core 1 after each put; the station thread on
// core 1 does the blob calls, since only core 1's kernel threads may call
// into the blob.

import (
	"sync/atomic"
	"unsafe"

	"github.com/wieoapps/tinygo-esp32s31/kernel"
	"github.com/wieoapps/tinygo-esp32s31/ring"
)

// The blob's station calls (libnet80211, libpp) and our C helpers.

//export esp_wifi_internal_tx
func espWifiInternalTx(ifx int32, buf unsafe.Pointer, n uint16) int32

//export esp_wifi_internal_free_rx_buffer
func espWifiInternalFreeRxBuffer(eb unsafe.Pointer)

//export esp_wifi_internal_set_sta_ip
func espWifiInternalSetStaIP() int32

const (
	ifSTA      = 0     // WIFI_IF_STA
	errNoMem   = 0x101 // ESP_ERR_NO_MEM
	maxFrame   = 1536  // an Ethernet frame (1514), VLAN tag and room
	cmdConnect = 1
	cmdLeave   = 2
	cmdGotIP   = 3
	cmdRSSI    = 4 // read the joined access point's signal (linkRSSI)
	cmdScan    = 5 // scan all channels; the records go to scanAPs
	cmdStartAP = 6 // be an open access point (ap.go)
	cmdA2DP    = 7 // tell coexistence about the A2DP stream (coex.go)
)

// The rings and their memory: globals, never the GC heap (core 1 must
// not see a pointer into it).
var (
	rxRing, txRing, cmdRing ring.Ring
	rxMem                   [24 << 10]byte // ~15 full frames (until the heap moves to PSRAM)
	txMem                   [16 << 10]byte
	cmdMem                  [512]byte
)

// Station counters, for core 0 (bring-up and the watchdog).
var (
	RxFrames, RxDropped atomic.Uint32 // dropped: the ring was full
	TxFrames, TxDropped atomic.Uint32 // dropped: not connected, or the blob refused
	TxErr               atomic.Int32  // the blob's last refusal
)

// Link state, from the blob's events (eventPost, on core 1).
var (
	linkUp       atomic.Bool
	linkChannel  atomic.Uint32
	linkBSSID    [2]atomic.Uint32 // 4 + 2 bytes
	disconnects  atomic.Uint32    // disconnect events so far
	lastReason   atomic.Uint32    // wifi_err_reason_t of the last one
	connects     atomic.Uint32    // connect events so far
	commandsDone atomic.Uint32
	connectErr   atomic.Int32 // esp_err_t of the last connect command
)

// noteStation follows the station's events (wifi_event_sta_connected_t,
// wifi_event_sta_disconnected_t), on core 1 in the blob's thread.
func noteStation(id int32, data unsafe.Pointer, size uintptr) {
	switch id {
	case EventStaConnected:
		if data != nil && size >= 40 {
			d := unsafe.Slice((*byte)(data), 40)
			linkBSSID[0].Store(uint32(d[33]) | uint32(d[34])<<8 | uint32(d[35])<<16 | uint32(d[36])<<24)
			linkBSSID[1].Store(uint32(d[37]) | uint32(d[38])<<8)
			linkChannel.Store(uint32(d[39]))
		}
		linkUp.Store(true)
		connects.Add(1)
	case EventStaDisconnected:
		r := uint32(0)
		if data != nil && size >= 40 {
			r = uint32(*(*byte)(unsafe.Add(data, 39)))
		}
		lastReason.Store(r)
		linkUp.Store(false)
		disconnects.Add(1)
	case EventStaStop:
		linkUp.Store(false)
	case EventScanDone:
		scanEvents.Add(1) // the station thread copies the records
	default:
		noteAP(id, data, size)
	}
}

// staRx is the blob's station RX callback (wifi_rxcb_t), on core 1 in
// the blob's thread. The frame is copied out and the blob's buffer given
// back at once, as ESP-IDF's wlanif does with L2_TO_L3_COPY: holding
// them would starve the blob (10 static + 32 dynamic buffers). Not in a
// critical section, which matters: freeing takes the blob's mutex.
func staRx(buf unsafe.Pointer, n uint16, eb unsafe.Pointer) int32 {
	if buf != nil && n > 0 {
		if rxRing.Put(unsafe.Slice((*byte)(buf), n)) {
			RxFrames.Add(1)
		} else {
			RxDropped.Add(1)
		}
	}
	if eb != nil {
		espWifiInternalFreeRxBuffer(eb)
	}
	return 0
}

var (
	wake           kernel.Sem
	staStack       [4096]byte
	txFrame        [maxFrame]byte
	cmdBuf         [128]byte
	stationStarted bool
)

// The rings are ready before core 1 starts: core 0 may queue a command
// while core 1 is still bringing Wi-Fi up.
func init() {
	rxRing.Init(rxMem[:])
	txRing.Init(txMem[:])
	cmdRing.Init(cmdMem[:])
}

// StartStation sets up the frame path; call it on core 1, in a kernel
// thread, after Start. It returns the blob's error registering the RX
// callback, or -1 when no thread was free.
func StartStation() int32 {
	if stationStarted {
		return 0
	}
	wake.Init(0, 1)
	if err := staRxRegister(); err != 0 {
		return err
	}
	crossInit()
	// Below the blob's own tasks, as ESP-IDF's tcpip task (18) is; kernel
	// priorities are the blob's plus 1.
	if kernel.Spawn(stationThread, 0, staStack[:], 19) < 0 {
		return -1
	}
	stationStarted = true
	return 0
}

// stationThread runs core 0's commands and sends its frames.
func stationThread(uintptr) {
	for {
		// Woken by core 0's kick; the timeout covers a kick that came
		// before the take (the semaphore keeps one) and is cheap.
		wake.TakeFor(10)
		for {
			n := cmdRing.Get(cmdBuf[:])
			if n <= 0 {
				break
			}
			runCommand(cmdBuf[:n])
		}
		for {
			n := txRing.Get(txFrame[:])
			if n <= 0 {
				break
			}
			send(txFrame[:n])
		}
		apRegister()
		if scanWaiting && scanEvents.Load() != scanSeen {
			// The scan finished: its records, for core 0. Here, in our
			// thread, not in the event's: the blob's thread posts it.
			scanWaiting = false
			copyScan()
		}
	}
}

// The scan for core 0 (ScanAPs): started by cmdScan, the records copied
// when EventScanDone comes. scanAPs and scanCount are written by core 1
// before scansDone counts up, and read by core 0 after it did.
var (
	scanEvents  atomic.Uint32 // EventScanDone so far (the blob's thread)
	scansDone   atomic.Uint32 // scans whose records are in scanAPs
	scanCount   atomic.Int32  // records in scanAPs; < 0: the blob's error
	scanSeen    uint32        // core 1: scanEvents when the scan started
	scanWaiting bool          // core 1: a scan of ours is running
	scanRaw     [24 * 44]byte
	scanAPs     [24]ScanAP
	linkRSSI    atomic.Int32  // the last signal read (dBm), 1: unknown
	rssiReads   atomic.Uint32 // cmdRSSI run so far
)

// ScanAP is an access point a scan heard.
type ScanAP struct {
	BSSID   [6]byte
	SSID    [32]byte
	RSSI    int8
	Channel uint8
	Auth    uint8
}

func copyScan() {
	n := scanRecords(&scanRaw[0], int32(len(scanAPs)))
	for i := int32(0); i < n; i++ {
		r := scanRaw[44*i:]
		a := &scanAPs[i]
		copy(a.BSSID[:], r[:6])
		copy(a.SSID[:], r[6:38])
		a.RSSI, a.Channel, a.Auth = int8(r[38]), r[39], r[40]
	}
	scanCount.Store(n)
	scansDone.Add(1)
}

func startScan() {
	scanSeen = scanEvents.Load()
	if err := espWifiScanStart(nil, false); err != 0 {
		scanCount.Store(-err)
		scansDone.Add(1)
		return
	}
	scanWaiting = true
}

func runCommand(c []byte) {
	switch c[0] {
	case cmdConnect:
		// op, len(ssid), ssid, password
		sl := int(c[1])
		ssid, pass := c[2:2+sl], c[2+sl:]
		var p *byte
		if len(pass) > 0 {
			p = &pass[0]
		}
		staTried = true
		connectErr.Store(staConnect(&ssid[0], int32(len(ssid)), p, int32(len(pass))))
	case cmdLeave:
		staDisconnect()
	case cmdGotIP:
		espWifiInternalSetStaIP()
	case cmdRSSI:
		linkRSSI.Store(staRSSI())
		rssiReads.Add(1)
	case cmdScan:
		if !scanWaiting {
			startScan()
		}
	case cmdStartAP:
		runStartAP(c)
	case cmdA2DP:
		if len(c) > 1 {
			setA2DP(c[1])
		}
	}
	commandsDone.Add(1)
}

// send hands one frame to the blob, which copies it (as for lwIP in
// ESP-IDF: no reference-counted buffers registered). Out of buffers, it
// waits a tick and tries again a few times: TCP would only send it again.
func send(f []byte) {
	ifx := int32(ifSTA)
	if apMode.Load() {
		// Access point mode: frames go out through the access point,
		// once it beacons.
		ifx = ifAP
		if !apUp.Load() {
			TxDropped.Add(1)
			return
		}
	} else if !linkUp.Load() {
		TxDropped.Add(1) // esp-radio: the blob may crash sending unconnected
		return
	}
	for try := 0; ; try++ {
		err := espWifiInternalTx(ifx, unsafe.Pointer(&f[0]), uint16(len(f)))
		if err == 0 {
			TxFrames.Add(1)
			return
		}
		if err != errNoMem || try == 4 {
			TxErr.Store(err)
			TxDropped.Add(1)
			return
		}
		kernel.Sleep(1)
	}
}

// Core 0's side.

// Connect asks core 1 to join the network ssid (WPA2 or better when
// pass is set, open when not). It returns false if the command didn't
// fit; the outcome comes as events (Link, Disconnects).
func Connect(ssid, pass string) bool {
	if len(ssid) == 0 || len(ssid) > 32 || len(pass) > 64 {
		return false
	}
	var c [2 + 32 + 64]byte
	c[0], c[1] = cmdConnect, byte(len(ssid))
	n := 2 + copy(c[2:], ssid)
	n += copy(c[n:], pass)
	return command(c[:n])
}

// Leave disconnects from the network.
func Leave() bool { return command([]byte{cmdLeave}) }

// GotIP tells the blob the station has an address, as ESP-IDF's netif
// does on IP_EVENT_STA_GOT_IP.
func GotIP() bool { return command([]byte{cmdGotIP}) }

func command(c []byte) bool {
	ok := cmdRing.Put(c)
	kernel.Kick()
	return ok
}

// Link is the station's state.
type Link struct {
	Up          bool
	Channel     uint8
	BSSID       [6]byte
	Connects    uint32 // connected events so far
	Disconnects uint32 // disconnected events so far
	Reason      uint8  // the last disconnect's wifi_err_reason_t
	Commands    uint32 // commands core 1 has run
	ConnectErr  int32  // esp_err_t of the last connect command
}

// StationLink reads the station's state (any core).
func StationLink() Link {
	a, b := linkBSSID[0].Load(), linkBSSID[1].Load()
	return Link{
		Up:          linkUp.Load(),
		Channel:     uint8(linkChannel.Load()),
		BSSID:       [6]byte{byte(a), byte(a >> 8), byte(a >> 16), byte(a >> 24), byte(b), byte(b >> 8)},
		Connects:    connects.Load(),
		Disconnects: disconnects.Load(),
		Reason:      uint8(lastReason.Load()),
		Commands:    commandsDone.Load(),
		ConnectErr:  connectErr.Load(),
	}
}

// RecvFrame copies the next received Ethernet frame into p (core 0) and
// returns its length: 0 when none waits, -1 when p is too small.
func RecvFrame(p []byte) int { return rxRing.Get(p) }

// SendFrame queues an Ethernet frame for core 1 to send (core 0); false
// when the ring is full.
func SendFrame(f []byte) bool {
	if !txRing.Put(f) {
		return false
	}
	kernel.Kick()
	return true
}

// TxDone returns the blob's TX-done reports, fine and failed.
func TxDone() (ok, fail uint32) { return txDoneCount(), txFailCount() }

// RSSI asks core 1 for the joined access point's signal and waits up to
// wait for it (core 0); ok is false when it didn't come or the blob
// couldn't say (not joined).
func RSSI(wait func() bool) (dBm int8, ok bool) {
	before := rssiReads.Load()
	if !command([]byte{cmdRSSI}) {
		return 0, false
	}
	for rssiReads.Load() == before {
		if !wait() {
			return 0, false
		}
	}
	r := linkRSSI.Load()
	if r > 0 || r < -128 {
		return 0, false
	}
	return int8(r), true
}

// ScanAPs scans all channels and copies what was heard into aps (core 0),
// waiting with wait (which returns false to give up). It returns how
// many there are, or -1 when the scan failed or was given up.
func ScanAPs(aps []ScanAP, wait func() bool) int {
	before := scansDone.Load()
	if !command([]byte{cmdScan}) {
		return -1
	}
	for scansDone.Load() == before {
		if !wait() {
			return -1
		}
	}
	n := int(scanCount.Load())
	if n < 0 {
		return -1
	}
	n = min(n, len(aps))
	copy(aps, scanAPs[:n])
	return n
}
