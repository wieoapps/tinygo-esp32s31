// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause
// Struct layouts from ESP-IDF's headers (https://github.com/espressif/esp-idf),
// Copyright Espressif Systems (Shanghai) CO LTD: SPDX-License-Identifier: Apache-2.0

//go:build esp32s31

package radio

// Our calls into the Wi-Fi blob's API that take ESP-IDF's structs
// (wifi_ap_record_t, wifi_config_t): scans, joining, the access point,
// promiscuous listening, the RX and TX-done callbacks. The structs are byte arrays here, at the offsets of
// esp_wifi_types_generic.h of the ESP-IDF the blob matches (worked out
// with clang for ilp32).

import (
	"sync/atomic"
	"unsafe"
)

//export esp_wifi_scan_get_ap_records
func espWifiScanGetAPRecords(number *uint16, records unsafe.Pointer) int32

//export esp_wifi_sta_get_rssi
func espWifiStaGetRSSI(rssi *int32) int32

//export esp_wifi_set_promiscuous_rx_cb
func espWifiSetPromiscuousRxCB(cb unsafe.Pointer) int32

//export esp_wifi_set_promiscuous_filter
func espWifiSetPromiscuousFilter(filter *uint32) int32

//export esp_wifi_set_promiscuous_ctrl_filter
func espWifiSetPromiscuousCtrlFilter(filter *uint32) int32

//export esp_wifi_set_promiscuous
func espWifiSetPromiscuous(en bool) int32

//export esp_wifi_set_channel
func espWifiSetChannel(primary uint8, second int32) int32

//export esp_wifi_set_config
func espWifiSetConfig(ifx int32, conf unsafe.Pointer) int32

//export esp_wifi_internal_reg_rxcb
func espWifiInternalRegRxCB(ifx int32, fn unsafe.Pointer) int32

//export esp_wifi_set_tx_done_cb
func espWifiSetTxDoneCB(cb unsafe.Pointer) int32

//export esp_wifi_connect_internal
func espWifiConnectInternal() int32

//export esp_wifi_disconnect_internal
func espWifiDisconnectInternal() int32

//export phy_read_hw_noisefloor
func phyReadHwNoisefloor() int16

//export phy_get_noise_floor
func phyGetNoiseFloor() int16

//export phy_read_pll_cap
func phyReadPLLCap() uint32

//export phy_get_vdd33
func phyGetVDD33() uint16

// wifi_ap_record_t: 92 bytes; bssid 0, ssid 6, primary 39, rssi 44
// (int8), authmode 48 (an enum, 4 bytes).
const (
	apRecSize     = 92
	apRecBSSID    = 0
	apRecSSID     = 6
	apRecPrimary  = 39
	apRecRSSI     = 44
	apRecAuthmode = 48
	maxAPRecords  = 24
)

// The blob's records, as the C kept them (a global: core 1's threads
// have small stacks).
var apRecords [maxAPRecords * apRecSize / 4]uint32

func apRecord(i int) []byte {
	return unsafe.Slice((*byte)(unsafe.Add(unsafe.Pointer(&apRecords), i*apRecSize)), apRecSize)
}

func getAPRecords(max int32) int32 {
	n := uint16(min(max, maxAPRecords))
	if max < 0 {
		n = 0
	}
	if err := espWifiScanGetAPRecords(&n, unsafe.Pointer(&apRecords)); err != 0 {
		return -err
	}
	return int32(n)
}

// scanResults copies up to max results as 36-byte records: SSID (32
// bytes, zero padded), RSSI, channel, auth mode, 0.
func scanResults(out *byte, max int32) int32 {
	n := getAPRecords(max)
	for i := 0; i < int(n); i++ {
		r := apRecord(i)
		o := unsafe.Slice((*byte)(unsafe.Add(unsafe.Pointer(out), 36*i)), 36)
		copy(o[:32], r[apRecSSID:apRecSSID+32])
		o[32], o[33], o[34], o[35] = r[apRecRSSI], r[apRecPrimary], r[apRecAuthmode], 0
	}
	return n
}

// scanRecords is scanResults with the access points' BSSIDs, for the
// station (ScanAPs): 44-byte records, BSSID (6), SSID (32, zero
// padded), RSSI, channel, auth mode, 3 zero bytes.
func scanRecords(out *byte, max int32) int32 {
	n := getAPRecords(max)
	for i := 0; i < int(n); i++ {
		r := apRecord(i)
		o := unsafe.Slice((*byte)(unsafe.Add(unsafe.Pointer(out), 44*i)), 44)
		copy(o[:6], r[apRecBSSID:apRecBSSID+6])
		copy(o[6:38], r[apRecSSID:apRecSSID+32])
		o[38], o[39], o[40] = r[apRecRSSI], r[apRecPrimary], r[apRecAuthmode]
		o[41], o[42], o[43] = 0, 0, 0
	}
	return n
}

// staRSSI is the joined access point's signal in dBm, or 1 when the blob
// can't say (not joined).
func staRSSI() int32 {
	var r int32
	if espWifiStaGetRSSI(&r) != 0 {
		return 1
	}
	return r
}

// Promiscuous listening, to tell a dead receiver from a deaf one: every
// frame the MAC passes up (bad FCS too) is counted, with the strongest
// RSSI seen.
var (
	promiscFrames atomic.Uint32
	promiscBest   atomic.Int32
	promiscAll    uint32 = 0xFFFFFFFF // WIFI_PROMIS_FILTER_MASK_ALL, FCS fail included
)

func init() { promiscBest.Store(-128) }

// wifi_promiscuous_pkt_t: rx_ctrl first; its first field is rssi:8,
// signed. rx_state (0 = fine) sits in the third word's top byte on the HE
// MACs, so count by type only and keep the RSSI.
func promiscCB(buf unsafe.Pointer, typ int32) {
	rssi := int32(*(*int8)(buf))
	promiscFrames.Add(1)
	if rssi > promiscBest.Load() {
		promiscBest.Store(rssi)
	}
}

func promiscStart() int32 {
	if e := espWifiSetPromiscuousRxCB(cfunc(promiscCB)); e != 0 {
		return e
	}
	if e := espWifiSetPromiscuousFilter(&promiscAll); e != 0 {
		return e
	}
	if e := espWifiSetPromiscuousCtrlFilter(&promiscAll); e != 0 {
		return e
	}
	return espWifiSetPromiscuous(true)
}

func promiscChannel(ch uint8) int32 { return espWifiSetChannel(ch, 0) }

// wifi_config_t: 184 bytes, a union of the AP and station configs.
const (
	cfgSize = 184

	apCfgSSID           = 0
	apCfgSSIDLen        = 96
	apCfgChannel        = 97
	apCfgAuthmode       = 100 // enum, 4 bytes
	apCfgMaxConnection  = 105
	apCfgBeaconInterval = 106 // uint16
	apCfgCSACount       = 108
	apCfgDTIMPeriod     = 109

	staCfgSSID        = 0
	staCfgPassword    = 32
	staCfgScanMethod  = 96  // enum
	staCfgSortMethod  = 112 // enum
	staCfgThreshRSSI  = 116 // int8
	staCfgThreshAuth  = 120 // enum
	staCfgPMFCapable  = 128 // bool
	staCfgPMFRequired = 129 // bool
	staCfgSAEPWEH2E   = 136 // enum

	wifiAuthOpen    = 0 // WIFI_AUTH_OPEN
	wifiAuthWPA2PSK = 3 // WIFI_AUTH_WPA2_PSK
	wifiAllChannel  = 1 // WIFI_ALL_CHANNEL_SCAN
	wifiByRSSI      = 0 // WIFI_CONNECT_AP_BY_SIGNAL
	wpa3SAEPWEBoth  = 3 // WPA3_SAE_PWE_BOTH
	wifiModeAP      = 2 // WIFI_MODE_AP
)

// wifiCfg is the config handed to esp_wifi_set_config (copied by it).
var wifiCfg [cfgSize / 4]uint32

func cfgBytes() []byte { return unsafe.Slice((*byte)(unsafe.Pointer(&wifiCfg)), cfgSize) }

func cfgPut32(b []byte, off int, v uint32) {
	b[off], b[off+1], b[off+2], b[off+3] = byte(v), byte(v>>8), byte(v>>16), byte(v>>24)
}

// apConfig fills wifiCfg for an open access point named ssid on channel
// ch. The fields ESP-IDF's soft-AP defaults set are set (dtim_period 1,
// csa_count 3, beacon_interval 100): zero is out of range for some.
func apConfig(ssid []byte, ch uint8, maxConn uint8, full bool) {
	b := cfgBytes()
	clear(b)
	n := copy(b[apCfgSSID:apCfgSSID+32], ssid)
	b[apCfgSSIDLen] = byte(n)
	b[apCfgChannel] = ch
	cfgPut32(b, apCfgAuthmode, wifiAuthOpen)
	b[apCfgMaxConnection] = maxConn
	b[apCfgBeaconInterval], b[apCfgBeaconInterval+1] = 100, 0
	if full {
		b[apCfgCSACount] = 3
		b[apCfgDTIMPeriod] = 1
	}
}

var testAPName = [8]byte{'S', '3', '1', '-', 'T', 'E', 'S', 'T'}

// softAP is a test soft-AP, open, on channel ch: to see from a phone
// whether the radio really transmits.
func softAP(ch uint8) int32 {
	apConfig(testAPName[:], ch, 2, false)
	if e := espWifiSetPromiscuous(false); e != 0 {
		return e
	}
	if e := espWifiSetMode(wifiModeAP); e != 0 {
		return e
	}
	return espWifiSetConfig(ifAP, unsafe.Pointer(&wifiCfg))
}

// apStart makes the radio an open access point named ssid on channel ch,
// alone (WIFI_MODE_AP; Go leaves the station first), for a
// setup network (cmdStartAP). The blob posts WIFI_EVENT_AP_START once it
// beacons; then apRxRegister.
func apStart(ssid *byte, ssidLen int32, ch uint8) int32 {
	apConfig(unsafe.Slice(ssid, max(min(ssidLen, 32), 0)), ch, 4, true)
	if e := espWifiSetMode(wifiModeAP); e != 0 {
		return e
	}
	return espWifiSetConfig(ifAP, unsafe.Pointer(&wifiCfg))
}

// apRxRegister sends the access point's received frames to the
// station's callback (and ring): only one of the two runs at a time.
func apRxRegister() int32 { return espWifiInternalRegRxCB(ifAP, cfunc(staRx)) }

// The blob's TX-done callback, as esp-radio registers it: counted.
var txDone, txDoneFail atomic.Uint32

func txDoneCB(ifidx uint8, data *uint8, n *uint16, ok bool) {
	if ok {
		txDone.Add(1)
	} else {
		txDoneFail.Add(1)
	}
}

func txDoneCount() uint32 { return txDone.Load() }
func txFailCount() uint32 { return txDoneFail.Load() }

func staRxRegister() int32 {
	espWifiSetTxDoneCB(cfunc(txDoneCB))
	return espWifiInternalRegRxCB(ifSTA, cfunc(staRx))
}

// staConnect sets the station's network and joins it. With a password,
// WPA2-PSK is the weakest accepted (WPA3 too, PMF when the access point
// offers it), as esp-radio; without, an open network. The strongest
// access point of that name is taken.
func staConnect(ssid *byte, ssidLen int32, pass *byte, passLen int32) int32 {
	b := cfgBytes()
	clear(b)
	copy(b[staCfgSSID:staCfgSSID+32], unsafe.Slice(ssid, max(min(ssidLen, 32), 0)))
	copy(b[staCfgPassword:staCfgPassword+64], unsafe.Slice(pass, max(min(passLen, 64), 0)))
	cfgPut32(b, staCfgScanMethod, wifiAllChannel)
	cfgPut32(b, staCfgSortMethod, wifiByRSSI)
	b[staCfgThreshRSSI] = byte(0x100 - 99) // -99
	auth := uint32(wifiAuthOpen)
	if passLen > 0 {
		auth = wifiAuthWPA2PSK
	}
	cfgPut32(b, staCfgThreshAuth, auth)
	b[staCfgPMFCapable] = 1
	b[staCfgPMFRequired] = 0
	cfgPut32(b, staCfgSAEPWEH2E, wpa3SAEPWEBoth)
	if e := espWifiSetConfig(ifSTA, unsafe.Pointer(&wifiCfg)); e != 0 {
		return e
	}
	return espWifiConnectInternal()
}

func staDisconnect() int32 { return espWifiDisconnectInternal() }

// phyHealth: the PHY's hardware noise floor, its noise floor, the RF
// PLL's capacitor code and VDD33, raw (bring-up).
func phyHealth(out *int32) {
	o := unsafe.Slice(out, 4)
	o[0] = int32(phyReadHwNoisefloor())
	o[1] = int32(phyGetNoiseFloor())
	o[2] = int32(phyReadPLLCap())
	o[3] = int32(phyGetVDD33())
}
