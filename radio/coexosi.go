// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause
// Register sequences ported from esp-hal (https://github.com/esp-rs/esp-hal),
// Copyright 2021 esp-rs: SPDX-License-Identifier: MIT OR Apache-2.0
// Struct layouts from ESP-IDF's headers (https://github.com/espressif/esp-idf),
// Copyright Espressif Systems (Shanghai) CO LTD: SPDX-License-Identifier: Apache-2.0

//go:build esp32s31

package radio

// Coexistence: Espressif's libcoexist (esp-coex-lib) between the Wi-Fi
// and Bluetooth blobs, as ESP-IDF with CONFIG_SW_COEXIST_ENABLE and
// esp-radio with its "coex" feature wire it: its
// adapter, and the entries both blobs' tables call.
//
// coexOn: coexistence wired (radio.Coex, default on). Off, every entry
// behaves as before coexistence (esp-radio without "coex", ESP-IDF
// without CONFIG_SW_COEXIST_ENABLE), for comparing on the board. Set once
// before either radio starts.

import "unsafe"

var (
	coexOn  uint8 = 1
	coexErr int32 // libcoexist's error where coexInitialize stopped
)

// libcoexist (prototypes of esp-wifi-sys 5afc3a3 c/include/
// esp_coexist_internal.h; some resolve to the S31's ROM through
// esp32s31.rom.coexist.ld).

//export esp_coex_adapter_register
func espCoexAdapterRegister(funcs unsafe.Pointer) int32

//export coex_pre_init
func coexPreInit() int32

//export coex_init
func coexInit() int32

//export coex_deinit
func coexDeinit()

//export coex_enable
func coexEnable() int32

//export coex_disable
func coexDisable()

//export coex_status_get
func coexStatusGet(bitmap uint8) uint32

//export coex_wifi_request
func coexWifiRequest(event, latency, duration uint32) int32

//export coex_wifi_release
func coexWifiRelease(event uint32) int32

//export coex_wifi_channel_set
func coexWifiChannelSet(primary, secondary uint8) int32

//export coex_event_duration_get
func coexEventDurationGet(event uint32, duration *uint32) int32

//export coex_pti_get
func coexPTIGet(event uint32, pti *uint8) int32

//export coex_schm_status_bit_clear
func coexSchmStatusBitClear(typ, status uint32)

//export coex_schm_status_bit_set
func coexSchmStatusBitSet(typ, status uint32)

//export coex_schm_interval_set
func coexSchmIntervalSet(interval uint32) int32

//export coex_schm_interval_get
func coexSchmIntervalGet() uint32

//export coex_schm_curr_period_get
func coexSchmCurrPeriodGet() uint8

//export coex_schm_curr_phase_get
func coexSchmCurrPhaseGet() unsafe.Pointer

//export coex_schm_process_restart
func coexSchmProcessRestart() int32

//export coex_schm_register_callback
func coexSchmRegisterCallback(typ int32, cb unsafe.Pointer) int32

//export coex_register_start_cb
func coexRegisterStartCB(cb unsafe.Pointer) int32

//export coex_schm_flexible_period_set
func coexSchmFlexiblePeriodSet(period uint8) int32

//export coex_schm_flexible_period_get
func coexSchmFlexiblePeriodGet() uint8

//export coex_schm_get_phase_by_idx
func coexSchmGetPhaseByIdx(idx int32) unsafe.Pointer

//export esp_coex_configure_iso_end_wifi_cb
func espCoexConfigureISOEndWifiCB(isReg bool, funcs unsafe.Pointer) int32

//export coex_version_get_value
func coexVersionGetValue(v *[3]uint8) int32

//export coex_version_get
func coexVersion() *byte

//export esp_coex_status_bit_set
func espCoexStatusBitSet(typ, status uint32) int32

//export esp_coex_status_bit_clear
func espCoexStatusBitClear(typ, status uint32) int32

//export coex_register_wifi_channel_change_callback
func coexRegisterWifiChannelChangeCallback(cb unsafe.Pointer) int32

//export coex_wifi_channel_get
func coexWifiChannelGet(primary, secondary *uint8) int32

//export coex_ble_idle_time_inform
func coexBLEIdleTimeInform(start, duration uint32)

//export coex_register_ble_cb
func coexRegisterBLECB(typ uint8, fn unsafe.Pointer) int32

// coexAdapter is coex_adapter_funcs_t as libcoexist was built against
// (esp-wifi-sys 5afc3a3 c/include/esp_coexist_adapter.h, RISC-V, whose
// MD5 starts 6964e7f, the string the library carries in
// g_coex_adapter_funcs_md5): esp_coex_adapter_register checks version 2
// at offset 0 and the magic at 0x4C. The Wi-Fi adapter's primitives, as
// esp-radio's G_COEX_ADAPTER_FUNCS uses its own.
var coexAdapter = [20]unsafe.Pointer{
	unsafe.Pointer(uintptr(2)),          // 0x00 _version
	cfunc(taskYieldFromISR),             // 0x04 _task_yield_from_isr
	cfunc(semphrCreate),                 // 0x08 _semphr_create
	cfunc(semphrDelete),                 // 0x0c _semphr_delete
	cfunc(coexSemTakeFromISR),           // 0x10 _semphr_take_from_isr
	cfunc(coexSemGiveFromISR),           // 0x14 _semphr_give_from_isr
	cfunc(semphrTake),                   // 0x18 _semphr_take
	cfunc(semphrGive),                   // 0x1c _semphr_give
	cfunc(coexIsInISR),                  // 0x20 _is_in_isr
	cfunc(malloc),                       // 0x24 _malloc_internal
	cfunc(free),                         // 0x28 _free
	cfunc(espTimerGetTime),              // 0x2c _esp_timer_get_time
	cfunc(envIsChip),                    // 0x30 _env_is_chip
	cfunc(timerDisarm),                  // 0x34 _timer_disarm
	cfunc(timerDone),                    // 0x38 _timer_done
	cfunc(timerSetfn),                   // 0x3c _timer_setfn
	cfunc(timerArmUs),                   // 0x40 _timer_arm_us
	cfunc(coexDebugMatrixInit),          // 0x44 _debug_matrix_init
	cfunc(coexXtalFreqGet),              // 0x48 _xtal_freq_get
	unsafe.Pointer(uintptr(0xDEADBEAF)), // 0x4c _magic
}

// FreeRTOS only ever sets *hptw to true; our trap switches threads on its
// way out anyway, so it is left alone.
func coexSemTakeFromISR(s, hptw unsafe.Pointer) int32 { return semphrTake(s, 0) }

func coexSemGiveFromISR(s, hptw unsafe.Pointer) int32 { return semphrGive(s) }

func coexIsInISR() int32 { return b32(isFromISR()) }

// CONFIG_ESP_COEX_GPIO_DEBUG off: ESP_ERR_NOT_SUPPORTED (esp-radio).
func coexDebugMatrixInit(event, signal int32, rev bool) int32 { return 0x106 }

// The main crystal: 40 MHz.
func coexXtalFreqGet() int32 { return 40 }

var coexInitDone bool

// coexInitialize is esp-radio's coex_initialize (ESP-IDF's esp_coex
// start-up): the adapter, then coex_pre_init (the scheme, its lock and
// timer, the ROM's data pointers: coex_rom_osi_funcs_init). Once, before
// either radio's blob starts. 0, or the step that failed (coexErr:
// libcoexist's error).
func coexInitialize() int32 {
	if coexOn == 0 || coexInitDone {
		return 0
	}
	if r := espCoexAdapterRegister(unsafe.Pointer(&coexAdapter)); r != 0 {
		coexErr = r
		return 1
	}
	if r := coexPreInit(); r != 0 {
		coexErr = r
		return 2
	}
	coexInitDone = true
	return 0
}

// For the BT adapter: ESP-IDF btdm_coex_init/_enable.
func coexInitBT() int32 {
	if coexOn == 0 {
		return 0
	}
	return coexInit()
}

func coexEnableBT() int32 {
	if coexOn == 0 {
		return 0
	}
	return coexEnable()
}

// The A2DP stream's state (A2DPState): libcoexist's
// esp_coex_status_bit_set/_clear, as Bluedroid calls them (btc_av.c).
func coexStatusBitSet(t, s uint32) {
	if coexOn != 0 {
		espCoexStatusBitSet(t, s)
	}
}

func coexStatusBitClear(t, s uint32) {
	if coexOn != 0 {
		espCoexStatusBitClear(t, s)
	}
}

// The Wi-Fi blob's coexistence entries (ESP-IDF esp_wifi/esp32s31/
// esp_adapter.c coex_*_wrapper with CONFIG_SW_COEXIST_ENABLE; with coexOn
// off, esp-radio's values without coex).

func wCoexInit() int32 {
	if coexOn == 0 {
		return 0
	}
	return coexInit()
}

func wCoexDeinit() {
	if coexOn != 0 {
		coexDeinit()
	}
}

func wCoexEnable() int32 {
	if coexOn == 0 {
		return 0
	}
	return coexEnable()
}

func wCoexDisable() {
	if coexOn != 0 {
		coexDisable()
	}
}

// COEX_STATUS_GET_WIFI_BITMAP = 1 << COEX_SCHM_ST_TYPE_WIFI.
func wCoexStatusGet() uint32 {
	if coexOn == 0 {
		return 0
	}
	return coexStatusGet(1)
}

func wCoexWifiRequest(e, l, d uint32) int32 {
	if coexOn == 0 {
		return 0
	}
	return coexWifiRequest(e, l, d)
}

func wCoexWifiRelease(e uint32) int32 {
	if coexOn == 0 {
		return 0
	}
	return coexWifiRelease(e)
}

func wCoexWifiChannelSet(p, s uint8) int32 {
	if coexOn == 0 {
		return 0
	}
	return coexWifiChannelSet(p, s)
}

// Off: the outputs stay as the blob set them (its defaults); a PTI of 0
// left the radio without RF. On: libcoexist's, as ESP-IDF.
func wCoexEventDurationGet(e uint32, d *uint32) int32 {
	if coexOn == 0 {
		return 0
	}
	return coexEventDurationGet(e, d)
}

func wCoexPTIGet(e uint32, p *uint8) int32 {
	if coexOn == 0 {
		return 0
	}
	return coexPTIGet(e, p)
}

func wCoexSchmStatusBitClear(t, s uint32) {
	if coexOn != 0 {
		coexSchmStatusBitClear(t, s)
	}
}

func wCoexSchmStatusBitSet(t, s uint32) {
	if coexOn != 0 {
		coexSchmStatusBitSet(t, s)
	}
}

func wCoexSchmIntervalSet(i uint32) int32 {
	if coexOn == 0 {
		return 0
	}
	return coexSchmIntervalSet(i)
}

func wCoexSchmIntervalGet() uint32 {
	if coexOn == 0 {
		return 0
	}
	return coexSchmIntervalGet()
}

func wCoexSchmCurrPeriodGet() uint8 {
	if coexOn == 0 {
		return 0
	}
	return coexSchmCurrPeriodGet()
}

func wCoexSchmCurrPhaseGet() unsafe.Pointer {
	if coexOn == 0 {
		return nil
	}
	return coexSchmCurrPhaseGet()
}

func wCoexSchmProcessRestart() int32 {
	if coexOn == 0 {
		return 0
	}
	return coexSchmProcessRestart()
}

func wCoexSchmRegisterCB(t int32, cb unsafe.Pointer) int32 {
	if coexOn == 0 {
		return 0
	}
	return coexSchmRegisterCallback(t, cb)
}

func wCoexRegisterStartCB(cb unsafe.Pointer) int32 {
	if coexOn == 0 {
		return 0
	}
	return coexRegisterStartCB(cb)
}

// esp-radio with coex calls libcoexist here; ESP-IDF only with
// CONFIG_ESP_COEX_POWER_MANAGEMENT (else 0 and 1).
func wCoexSchmFlexiblePeriodSet(p uint8) int32 {
	if coexOn == 0 {
		return 0
	}
	return coexSchmFlexiblePeriodSet(p)
}

func wCoexSchmFlexiblePeriodGet() uint8 {
	if coexOn == 0 {
		return 0
	}
	return coexSchmFlexiblePeriodGet()
}

func wCoexSchmGetPhaseByIdx(i int32) unsafe.Pointer {
	if coexOn == 0 {
		return nil
	}
	return coexSchmGetPhaseByIdx(i)
}

// ESP-IDF: libcoexist when SW coex and SOC_BLE_ISO_SUPPORTED (the S31 has
// it); esp-radio: 0.
func wCoexConfigurePreemptionEndCB(reg bool, cb unsafe.Pointer) int32 {
	if coexOn == 0 {
		return 0
	}
	return espCoexConfigureISOEndWifiCB(reg, cb)
}
