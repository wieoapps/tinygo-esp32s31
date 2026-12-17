// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause
// Register sequences ported from esp-hal (https://github.com/esp-rs/esp-hal),
// Copyright 2021 esp-rs: SPDX-License-Identifier: MIT OR Apache-2.0
// Struct layouts from ESP-IDF's headers (https://github.com/espressif/esp-idf),
// Copyright Espressif Systems (Shanghai) CO LTD: SPDX-License-Identifier: Apache-2.0

//go:build esp32s31

package radio

// The Wi-Fi blob's OS adapter table (ESP-IDF's wifi_osi_funcs_t), its
// init config (wifi_init_config_t), the coexistence adapter, and the
// blob's log output.
//
// The layouts are those of the ESP-IDF headers the blobs were built
// against (esp_wifi/include/esp_private/wifi_os_adapter.h version 9 and
// esp-wifi-sys 5afc3a3's esp_coexist_adapter.h), checked word by word
// against a C build of the same tables. The blob checks the versions and magic numbers itself.

import (
	"runtime/volatile"
	"unsafe"
)

// g_wifi_osi_funcs and WIFI_EVENT are data the blobs import by name. Go
// can't give a global a C name, so the linker script reserves them
// (target/esp32s31-radio.ld, at the end of .bss) and init fills them in
// from wifiOSI before any blob code runs.
//
//go:extern g_wifi_osi_funcs
var gWifiOSIFuncs [wifiOSIWords]unsafe.Pointer

//go:extern WIFI_EVENT
var gWifiEvent *byte

// wifiEventBase is the Wi-Fi event base's name (esp_event's
// ESP_EVENT_DEFINE_BASE(WIFI_EVENT)), NUL terminated for C.
var wifiEventBase = [11]byte{'W', 'I', 'F', 'I', '_', 'E', 'V', 'E', 'N', 'T', 0}

const (
	wifiOSIVersion = 9          // ESP_WIFI_OS_ADAPTER_VERSION
	wifiOSIMagic   = 0xDEADBEAF // ESP_WIFI_OS_ADAPTER_MAGIC
	wifiOSIWords   = 128        // sizeof(wifi_osi_funcs_t) / 4
)

func init() {
	gWifiOSIFuncs = wifiOSI
	gWifiEvent = &wifiEventBase[0]
	wifiConfig.osiFuncs = unsafe.Pointer(&gWifiOSIFuncs)
}

// wifiOSI is wifi_osi_funcs_t, field by field (offsets in bytes).
var wifiOSI = [wifiOSIWords]unsafe.Pointer{
	unsafe.Pointer(uintptr(wifiOSIVersion)), // 0x000 _version
	cfunc(envIsChip),                        // 0x004 _env_is_chip
	cfunc(setIntr),                          // 0x008 _set_intr
	cfunc(clearIntr),                        // 0x00c _clear_intr
	cfunc(setISR),                           // 0x010 _set_isr
	cfunc(intsOn),                           // 0x014 _ints_on
	cfunc(intsOff),                          // 0x018 _ints_off
	cfunc(isFromISR),                        // 0x01c _is_from_isr
	cfunc(spinLockCreate),                   // 0x020 _spin_lock_create
	cfunc(spinLockDelete),                   // 0x024 _spin_lock_delete
	cfunc(wifiIntDisable),                   // 0x028 _wifi_int_disable
	cfunc(wifiIntRestore),                   // 0x02c _wifi_int_restore
	cfunc(taskYieldFromISR),                 // 0x030 _task_yield_from_isr
	cfunc(semphrCreate),                     // 0x034 _semphr_create
	cfunc(semphrDelete),                     // 0x038 _semphr_delete
	cfunc(semphrTake),                       // 0x03c _semphr_take
	cfunc(semphrGive),                       // 0x040 _semphr_give
	cfunc(wifiThreadSemphrGet),              // 0x044 _wifi_thread_semphr_get
	cfunc(mutexCreate),                      // 0x048 _mutex_create
	cfunc(recursiveMutexCreate),             // 0x04c _recursive_mutex_create
	cfunc(mutexDelete),                      // 0x050 _mutex_delete
	cfunc(mutexLock),                        // 0x054 _mutex_lock
	cfunc(mutexUnlock),                      // 0x058 _mutex_unlock
	cfunc(queueCreate),                      // 0x05c _queue_create
	cfunc(queueDelete),                      // 0x060 _queue_delete
	cfunc(queueSend),                        // 0x064 _queue_send
	cfunc(queueSendFromISR),                 // 0x068 _queue_send_from_isr
	cfunc(queueSendToBack),                  // 0x06c _queue_send_to_back
	cfunc(queueSendToFront),                 // 0x070 _queue_send_to_front
	cfunc(queueRecv),                        // 0x074 _queue_recv
	cfunc(queueMsgWaiting),                  // 0x078 _queue_msg_waiting
	cfunc(eventGroupCreate),                 // 0x07c _event_group_create
	cfunc(eventGroupDelete),                 // 0x080 _event_group_delete
	cfunc(eventGroupSetBits),                // 0x084 _event_group_set_bits
	cfunc(eventGroupClearBits),              // 0x088 _event_group_clear_bits
	cfunc(eventGroupWaitBits),               // 0x08c _event_group_wait_bits
	cfunc(taskCreatePinned),                 // 0x090 _task_create_pinned_to_core
	cfunc(taskCreate),                       // 0x094 _task_create
	cfunc(taskDelete),                       // 0x098 _task_delete
	cfunc(taskDelay),                        // 0x09c _task_delay
	cfunc(taskMsToTick),                     // 0x0a0 _task_ms_to_tick
	cfunc(taskGetCurrentTask),               // 0x0a4 _task_get_current_task
	cfunc(taskGetMaxPriority),               // 0x0a8 _task_get_max_priority
	cfunc(malloc),                           // 0x0ac _malloc
	cfunc(free),                             // 0x0b0 _free
	cfunc(eventPost),                        // 0x0b4 _event_post
	cfunc(getFreeHeapSize),                  // 0x0b8 _get_free_heap_size
	cfunc(rand),                             // 0x0bc _rand
	cfunc(nothing),                          // 0x0c0 _dport_access_stall_other_cpu_start_wrap
	cfunc(nothing),                          // 0x0c4 _dport_access_stall_other_cpu_end_wrap
	cfunc(nothing),                          // 0x0c8 _wifi_pm_sleep_lock_acquire
	cfunc(nothing),                          // 0x0cc _wifi_pm_sleep_lock_release
	cfunc(phyDisableOSI),                    // 0x0d0 _phy_disable
	cfunc(phyEnableOSI),                     // 0x0d4 _phy_enable
	cfunc(phyUpdateCountryInfo),             // 0x0d8 _phy_update_country_info
	cfunc(readMAC),                          // 0x0dc _read_mac
	cfunc(timerArm),                         // 0x0e0 _timer_arm
	cfunc(timerDisarm),                      // 0x0e4 _timer_disarm
	cfunc(timerDone),                        // 0x0e8 _timer_done
	cfunc(timerSetfn),                       // 0x0ec _timer_setfn
	cfunc(timerArmUs),                       // 0x0f0 _timer_arm_us
	cfunc(wifiResetMAC),                     // 0x0f4 _wifi_reset_mac
	cfunc(wifiClockEnable),                  // 0x0f8 _wifi_clock_enable
	cfunc(wifiClockDisable),                 // 0x0fc _wifi_clock_disable
	cfunc(nothing),                          // 0x100 _wifi_rtc_enable_iso
	cfunc(nothing),                          // 0x104 _wifi_rtc_disable_iso
	cfunc(espTimerGetTime),                  // 0x108 _esp_timer_get_time
	cfunc(nvsFail),                          // 0x10c _nvs_set_i8
	cfunc(nvsFail),                          // 0x110 _nvs_get_i8
	cfunc(nvsFail),                          // 0x114 _nvs_set_u8
	cfunc(nvsFail),                          // 0x118 _nvs_get_u8
	cfunc(nvsFail),                          // 0x11c _nvs_set_u16
	cfunc(nvsFail),                          // 0x120 _nvs_get_u16
	cfunc(nvsFail),                          // 0x124 _nvs_open
	cfunc(nothing),                          // 0x128 _nvs_close
	cfunc(nvsFail),                          // 0x12c _nvs_commit
	cfunc(nvsFail),                          // 0x130 _nvs_set_blob
	cfunc(nvsFail),                          // 0x134 _nvs_get_blob
	cfunc(nvsFail),                          // 0x138 _nvs_erase_key
	cfunc(getRandom),                        // 0x13c _get_random
	cfunc(getTime),                          // 0x140 _get_time
	cfunc(rand),                             // 0x144 _random
	cfunc(slowclkCalGet),                    // 0x148 _slowclk_cal_get
	cfunc(logWrite),                         // 0x14c _log_write
	cfunc(logWritev),                        // 0x150 _log_writev
	cfunc(logTimestamp),                     // 0x154 _log_timestamp
	cfunc(malloc),                           // 0x158 _malloc_internal
	cfunc(realloc),                          // 0x15c _realloc_internal
	cfunc(calloc),                           // 0x160 _calloc_internal
	cfunc(zalloc),                           // 0x164 _zalloc_internal
	cfunc(malloc),                           // 0x168 _wifi_malloc
	cfunc(realloc),                          // 0x16c _wifi_realloc
	cfunc(calloc),                           // 0x170 _wifi_calloc
	cfunc(zalloc),                           // 0x174 _wifi_zalloc
	cfunc(wifiCreateQueue),                  // 0x178 _wifi_create_queue
	cfunc(wifiDeleteQueue),                  // 0x17c _wifi_delete_queue
	cfunc(wCoexInit),                        // 0x180 _coex_init
	cfunc(wCoexDeinit),                      // 0x184 _coex_deinit
	cfunc(wCoexEnable),                      // 0x188 _coex_enable
	cfunc(wCoexDisable),                     // 0x18c _coex_disable
	cfunc(wCoexStatusGet),                   // 0x190 _coex_status_get
	cfunc(nothing),                          // 0x194 _coex_condition_set (ESP-IDF's S31 table leaves it unset; never NULL)
	cfunc(wCoexWifiRequest),                 // 0x198 _coex_wifi_request
	cfunc(wCoexWifiRelease),                 // 0x19c _coex_wifi_release
	cfunc(wCoexWifiChannelSet),              // 0x1a0 _coex_wifi_channel_set
	cfunc(wCoexEventDurationGet),            // 0x1a4 _coex_event_duration_get
	cfunc(wCoexPTIGet),                      // 0x1a8 _coex_pti_get
	cfunc(wCoexSchmStatusBitClear),          // 0x1ac _coex_schm_status_bit_clear
	cfunc(wCoexSchmStatusBitSet),            // 0x1b0 _coex_schm_status_bit_set
	cfunc(wCoexSchmIntervalSet),             // 0x1b4 _coex_schm_interval_set
	cfunc(wCoexSchmIntervalGet),             // 0x1b8 _coex_schm_interval_get
	cfunc(wCoexSchmCurrPeriodGet),           // 0x1bc _coex_schm_curr_period_get
	cfunc(wCoexSchmCurrPhaseGet),            // 0x1c0 _coex_schm_curr_phase_get
	cfunc(wCoexSchmProcessRestart),          // 0x1c4 _coex_schm_process_restart
	cfunc(wCoexSchmRegisterCB),              // 0x1c8 _coex_schm_register_cb
	cfunc(wCoexRegisterStartCB),             // 0x1cc _coex_register_start_cb
	cfunc(nothing),                          // 0x1d0 _regdma_link_set_write_wait_content
	cfunc(null),                             // 0x1d4 _sleep_retention_find_link_by_id
	cfunc(wCoexSchmFlexiblePeriodSet),       // 0x1d8 _coex_schm_flexible_period_set
	cfunc(wCoexSchmFlexiblePeriodGet),       // 0x1dc _coex_schm_flexible_period_get
	cfunc(wCoexSchmGetPhaseByIdx),           // 0x1e0 _coex_schm_get_phase_by_idx
	cfunc(wCoexConfigurePreemptionEndCB),    // 0x1e4 _coex_configure_preemption_end_cb
	cfunc(zero),                             // 0x1e8 _wifi_disable_ac_ax (false)
	cfunc(zero),                             // 0x1ec _wifi_bb_sleep_retention_attach
	cfunc(zero),                             // 0x1f0 _wifi_bb_sleep_retention_detach
	cfunc(zero),                             // 0x1f4 _wifi_mac_sleep_retention_attach
	cfunc(zero),                             // 0x1f8 _wifi_mac_sleep_retention_detach
	unsafe.Pointer(uintptr(wifiOSIMagic)),   // 0x1fc _magic
}

// wifiInitConfig is wifi_init_config_t as esp_wifi.h of the ESP-IDF the
// blob matches; wpa_crypto_funcs_t (13 words) is copied from the
// supplicant's table at start. Its last two words depend on the blob
// (wificfg.go): the magic at 0x98, or wifi_task_stack_size there and the
// magic at 0x9c; setWifiCfgLayout fills them in.
type wifiInitConfig struct {
	osiFuncs           unsafe.Pointer
	wpaCryptoFuncs     [13]uint32
	staticRxBufNum     int32
	dynamicRxBufNum    int32
	txBufType          int32
	staticTxBufNum     int32
	dynamicTxBufNum    int32
	rxMgmtBufType      int32
	rxMgmtBufNum       int32
	cacheTxBufNum      int32
	csiEnable          int32
	ampduRxEnable      int32
	ampduTxEnable      int32
	amsduTxEnable      int32
	nvsEnable          int32
	nanoEnable         int32
	rxBaWin            int32
	wifiTaskCoreID     int32
	beaconMaxLen       int32
	mgmtSbufNum        int32
	featureCaps        uint64
	staDisconnectedPM  bool
	espnowMaxEncrypt   int32
	txHetbQueueNum     int32
	dumpHesigbEnable   bool
	privacyEnhancement bool
	rmacAutoResetInt   uint8
	tail               [2]int32 // magic, padding; or task stack size, magic
}

// The C layout (ilp32): feature_caps at 0x80, then the magic at 0x98, or
// the task stack size at 0x98 and the magic at 0x9c; 160 bytes in all.
var _ = [1]struct{}{}[unsafe.Offsetof(wifiInitConfig{}.featureCaps)-0x80]
var _ = [1]struct{}{}[unsafe.Offsetof(wifiInitConfig{}.tail)-magicOffsetPinned]
var _ = [1]struct{}{}[unsafe.Sizeof(wifiInitConfig{})-160]

// esp-radio's defaults (ControllerConfig) and ESP-IDF's for the rest.
var wifiConfig = wifiInitConfig{
	staticRxBufNum:    10,
	dynamicRxBufNum:   32,
	txBufType:         1, // dynamic
	dynamicTxBufNum:   32,
	rxMgmtBufNum:      5,
	ampduRxEnable:     1,
	ampduTxEnable:     1,
	rxBaWin:           6,
	wifiTaskCoreID:    1,
	beaconMaxLen:      752,
	mgmtSbufNum:       32,
	featureCaps:       1, // WPA3 SAE
	staDisconnectedPM: true,
	espnowMaxEncrypt:  7,
	txHetbQueueNum:    3,
}

// wifi_menuconfig_init's first instructions (wificfg.go reads the
// magic's offset from them).
//
//go:extern wifi_menuconfig_init
var wifiMenuconfigInit [64]uint16

// wifiCfgFlag is set with -X by tools/radiobuild.sh: "new" for
// S31_CFLAGS=-DS31_NEW_CFG, "old" for -DS31_OLD_CFG; it overrides the
// layout found in the blob.
var wifiCfgFlag string

var (
	wifiCfgOffset uint32
	wifiCfgHow    string
)

// setWifiCfgLayout fills in the init config's last two words for the
// blob linked.
func setWifiCfgLayout() {
	wifiCfgOffset, wifiCfgHow = wifiCfgLayout(wifiCfgFlag, magicOffset(wifiMenuconfigInit[:]))
	if wifiCfgOffset == magicOffsetStack {
		wifiConfig.tail = [2]int32{6144, wifiInitConfigMagic} // ESP-IDF's default stack
	} else {
		wifiConfig.tail = [2]int32{wifiInitConfigMagic, 0}
	}
}

// WiFiConfigLayout says which layout of the Wi-Fi init config Start
// gave the blob: the magic's offset (0x98: the pinned blobs'; 0x9c: with
// wifi_task_stack_size, newer blobs), and whether it was found in the
// blob's code ("blob"), set by the build ("build setting"), or not found
// ("default", the pinned blobs'). Zero and "" before Start.
func WiFiConfigLayout() (magicOffset uint32, how string) {
	return wifiCfgOffset, wifiCfgHow
}

// The supplicant's crypto (libwpa_supplicant.a), as esp-radio passes it:
// with an empty table the WPA2 4-way handshake never ran.
//
//go:extern g_wifi_default_wpa_crypto_funcs
var gWifiDefaultWPACryptoFuncs [13]uint32

//export esp_wifi_init_internal
func espWifiInitInternal(config unsafe.Pointer) int32

// regSink keeps the regulatory tables (regulatory.go) linked: the blob
// reads them by their C names, which the linker script gives their
// sections, and nothing in Go reads them.
var regSink [2]uint32

func keepRegulatory() {
	volatile.StoreUint32(&regSink[0], uint32(uintptr(unsafe.Pointer(&regdomainTable))))
	volatile.StoreUint32(&regSink[1], uint32(uintptr(unsafe.Pointer(&regulatoryData))))
}

func wifiInit() int32 {
	keepRegulatory()
	wifiConfig.wpaCryptoFuncs = gWifiDefaultWPACryptoFuncs
	setWifiCfgLayout()
	return espWifiInitInternal(unsafe.Pointer(&wifiConfig))
}

// Logs. The blob's log_write/log_writev and printf hooks (net80211_printf,
// pp_printf, coexist_printf) are formatted by the C library's vsnprintf
// (picolibc, TinyGo's libc) into logBuf, then go to logLine.

//export vsnprintf
func vsnprintf(buf *byte, n uintptr, format *byte, ap unsafe.Pointer) int32

var logBuf [192]byte

func logWritev(level uint32, tag, format *byte, ap unsafe.Pointer) {
	n := vsnprintf(&logBuf[0], uintptr(len(logBuf)), format, ap)
	if n < 0 {
		return
	}
	if n >= int32(len(logBuf)) {
		n = int32(len(logBuf)) - 1
	}
	logLine(level, tag, &logBuf[0], n)
}

// log_write(level, tag, format, ...): the arguments from a3 on.
func logWrite(level uint32, tag, format *byte, a3, a4, a5, a6, a7, s0, s1, s2, s3, s4, s5, s6, s7 uint32) {
	var v vaWords
	v.put([16]uint32{level, uint32(uintptr(unsafe.Pointer(tag))), uint32(uintptr(unsafe.Pointer(format))), a3, a4, a5, a6, a7, s0, s1, s2, s3, s4, s5, s6, s7})
	logWritev(level, tag, format, v.at(3))
}

var (
	tagNet80211 = [16]byte{'n', 'e', 't', '8', '0', '2', '1', '1', '_', 'p', 'r', 'i', 'n', 't', 'f', 0}
	tagPP       = [10]byte{'p', 'p', '_', 'p', 'r', 'i', 'n', 't', 'f', 0}
	tagCoexist  = [15]byte{'c', 'o', 'e', 'x', 'i', 's', 't', '_', 'p', 'r', 'i', 'n', 't', 'f', 0}
)

// blobPrintf is one of the blob's printf hooks: format in a0, arguments
// from a1 on; logged at info level under tag.
func blobPrintf(tag *byte, format *byte, a1, a2, a3, a4, a5, a6, a7, s0, s1, s2, s3, s4, s5, s6, s7 uint32) int32 {
	var v vaWords
	v.put([16]uint32{uint32(uintptr(unsafe.Pointer(format))), a1, a2, a3, a4, a5, a6, a7, s0, s1, s2, s3, s4, s5, s6, s7})
	logWritev(3, tag, format, v.at(1))
	return 0
}

//export net80211_printf
func net80211Printf(format *byte, a1, a2, a3, a4, a5, a6, a7, s0, s1, s2, s3, s4, s5, s6, s7 uint32) int32 {
	return blobPrintf(&tagNet80211[0], format, a1, a2, a3, a4, a5, a6, a7, s0, s1, s2, s3, s4, s5, s6, s7)
}

//export pp_printf
func ppPrintf(format *byte, a1, a2, a3, a4, a5, a6, a7, s0, s1, s2, s3, s4, s5, s6, s7 uint32) int32 {
	return blobPrintf(&tagPP[0], format, a1, a2, a3, a4, a5, a6, a7, s0, s1, s2, s3, s4, s5, s6, s7)
}

//export coexist_printf
func coexistPrintf(format *byte, a1, a2, a3, a4, a5, a6, a7, s0, s1, s2, s3, s4, s5, s6, s7 uint32) int32 {
	return blobPrintf(&tagCoexist[0], format, a1, a2, a3, a4, a5, a6, a7, s0, s1, s2, s3, s4, s5, s6, s7)
}
