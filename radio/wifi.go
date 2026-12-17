// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

//go:build esp32s31

package radio

import (
	"unsafe"

	"github.com/wieoapps/tinygo-esp32s31/kernel"
)

// The blob's API (libnet80211); our helpers around it are in wifiapi.go.

//export esp_wifi_set_mode
func espWifiSetMode(mode int32) int32

//export esp_wifi_set_country_code
func espWifiSetCountryCode(country *byte, ieee80211d bool) int32

//export esp_wifi_start
func espWifiStart() int32

//export esp_wifi_set_ps
func espWifiSetPS(mode int32) int32

//export esp_wifi_internal_set_log_level
func espWifiSetLogLevel(level int32) int32

//export esp_wifi_internal_set_log_mod
func espWifiSetLogMod(module int32, sub uint32, enable bool) int32

// BlobLogLevel is the blob's own log level (wifi_log_level_t: 0 none,
// 1 error, 2 warn, 3 info, 4 debug, 5 verbose), set at Start.
var BlobLogLevel int32 = 3

//export esp_wifi_scan_start
func espWifiScanStart(config unsafe.Pointer, block bool) int32

// Wi-Fi events (ESP-IDF wifi_event_t).
const (
	EventWifiReady       = 0
	EventScanDone        = 1
	EventStaStart        = 2
	EventStaStop         = 3
	EventStaConnected    = 4
	EventStaDisconnected = 5
)

var arenaMem [160 << 10]byte

//export esp_supplicant_init
func espSupplicantInit() int32

// Start brings Wi-Fi up as a station; it runs in a kernel thread on
// core 1, after kernel.Run started. It returns the first error (ESP-IDF
// esp_err_t) and the step that failed.
func Start() (step string, err int32) {
	initArena()
	startTimers()
	initClocks()
	resetModem()
	modemUp = true
	// The TRNG, before the blob asks for its first random number (WPA
	// nonces): random.go.
	enableTRNG()
	// Coexistence before the blob: its init calls _coex_init (esp-radio
	// coex_initialize in radio init, ESP-IDF esp_coex start-up).
	if step, err := initCoex(); err != 0 {
		return step, err
	}
	espWifiSetLogLevel(BlobLogLevel)
	espWifiSetLogMod(0, 0, true) // all modules
	err = wifiInit()
	if err != 0 {
		return "esp_wifi_init_internal", err
	}
	// As esp-radio: mode NULL after init, the country (regulatory
	// domain), then the mode we want.
	espWifiSetMode(0)
	// The WPA supplicant registers its callbacks with the driver, which
	// calls them for every beacon it hears: without, the first frame
	// received read through a nil pointer, and on the S31 that hangs the
	// bus.
	if err = espSupplicantInit(); err != 0 {
		return "esp_supplicant_init", err
	}
	// The station's frame callback, before the start as esp-radio
	// registers it (wifi_init).
	if err = staRxRegister(); err != 0 {
		return "esp_wifi_internal_reg_rxcb", err
	}
	cc := [4]byte{'S', 'E', 0, 0}
	if err = espWifiSetCountryCode(&cc[0], false); err != 0 {
		return "esp_wifi_set_country_code", err
	}
	if err = espWifiSetMode(1); err != 0 { // WIFI_MODE_STA
		return "esp_wifi_set_mode", err
	}
	enableWifiClocks(true)
	if err = espWifiStart(); err != 0 {
		return "esp_wifi_start", err
	}
	// No modem sleep: latency matters more than power here.
	if err = espWifiSetPS(0); err != 0 { // WIFI_PS_NONE
		return "esp_wifi_set_ps", err
	}
	return "", 0
}

// Scan starts a scan of all channels; EventScanDone follows.
func Scan() int32 { return espWifiScanStart(nil, false) }

// AP is one scan result.
type AP struct {
	SSID    [32]byte
	RSSI    int8
	Channel uint8
	Auth    uint8
}

// ScanResults copies the last scan's results into aps (core 1 only).
func ScanResults(aps []AP) int {
	var raw [24 * 36]byte
	n := int(scanResults(&raw[0], int32(min(len(aps), 24))))
	for i := 0; i < n; i++ {
		r := raw[36*i:]
		copy(aps[i].SSID[:], r[:32])
		aps[i].RSSI, aps[i].Channel, aps[i].Auth = int8(r[32]), r[33], r[34]
	}
	return n
}

// keep the kernel import for Sleep in callers' threads.
var _ = kernel.Ticks

// Listen puts the radio in promiscuous mode (all frames, bad ones too)
// for the receiver check; then ListenOn picks a channel.
func Listen() int32 { return promiscStart() }

// ListenOn tunes to channel ch.
func ListenOn(ch uint8) int32 { return promiscChannel(ch) }

// Heard returns the frames heard since Listen and the strongest RSSI.
func Heard() (frames uint32, best int32) {
	return promiscFrames.Load(), promiscBest.Load()
}

// SoftAP switches to an open test access point "S31-TEST" on channel ch.
func SoftAP(ch uint8) int32 { return softAP(ch) }

// PhyHealth reads the PHY's hardware noise floor, its noise floor, the RF
// PLL capacitor code and VDD33, raw (bring-up).
func PhyHealth() (v [4]int32) {
	phyHealth(&v[0])
	return
}
