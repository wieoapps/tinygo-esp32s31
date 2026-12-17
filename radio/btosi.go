// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause
// Register sequences ported from esp-hal (https://github.com/esp-rs/esp-hal),
// Copyright 2021 esp-rs: SPDX-License-Identifier: MIT OR Apache-2.0
// Struct layouts from ESP-IDF's headers (https://github.com/espressif/esp-idf),
// Copyright Espressif Systems (Shanghai) CO LTD: SPDX-License-Identifier: Apache-2.0

//go:build esp32s31

package radio

// The OS adapter of Espressif's ESP32-S31 Bluetooth controller (libble_app,
// libbredr_app, libbtdm_common, libbtbb: the "btdm2" controller, ESP-IDF's
// porting_btdm), its configuration and start-up, and HCI to and from the
// controller.
//
// The blob calls its OS adapter by name: wr_btdm_osal_*, wr_btdm_coex_*,
// wr_btdm_log_*, wr_btdm_external_*, e_btdm_lp_modem_clock_set. Every one
// of them is defined *weak* in libbtdm_common, as a call to
// wr_btdm_assert: a function we forget still links and only fails at run
// time. So every name the blob uses is defined here (//export), strong.
//
// Behaviour follows ESP-IDF's porting_btdm (Apache-2.0, ESP-IDF
// v6.1-255-g4dbfecac7e3, the version the blobs come from) and esp-radio's
// btdm2 adapter (esp-hal, MIT/Apache-2.0), with these rules from the
// Wi-Fi bring-up:
//   - a stub writes no output pointer unless esp-radio's does;
//   - no NULL function pointer goes into a table the blob calls through
//     (a call through NULL hangs the S31's bus rather than faulting).
//
// Everything runs on core 1 (blob threads, timer thread, interrupt trap):
// no GC heap, no goroutines.

import (
	"unsafe"

	"github.com/wieoapps/tinygo-esp32s31/radio/tinycrypt"
)

// The blob's API we call.

//export r_btdm_get_compile_version
func rBtdmGetCompileVersion() *byte

//export r_btdm_task_init
func rBtdmTaskInit(cfg unsafe.Pointer) int32

//export r_btdm_task_enable
func rBtdmTaskEnable() int32

//export r_btdm_hci_fc_env_init
func rBtdmHciFcEnvInit() int32

//export r_btdm_hci_fc_enable
func rBtdmHciFcEnable() int32

//export r_btdm_hal_rtc_freq_set
func rBtdmHalRtcFreqSet(freq uint64) int32

//export r_ble_ll_get_npl_element_info
func rBleLlGetNplElementInfo(cfg, elem unsafe.Pointer) int32

//export esp_register_ext_funcs
func espRegisterExtFuncs(funcs unsafe.Pointer) int32

//export esp_ble_register_bb_funcs
func espBleRegisterBbFuncs() int32

//export r_ble_controller_init
func rBleControllerInit(cfg unsafe.Pointer) int32

//export r_esp_ble_change_rtc_freq
func rEspBleChangeRtcFreq(freq uint32)

//export r_esp_ble_msys_init
func rEspBleMsysInit(size1, size2, cnt1, cnt2 uint16, fromHeap uint8) int32

//export r_esp_ble_ll_set_public_addr
func rEspBleLlSetPublicAddr(addr *byte) int32

//export r_base_stack_initEnv
func rBaseStackInitEnv() int32

//export r_base_stack_enable
func rBaseStackEnable() int32

//export r_conn_stack_initEnv
func rConnStackInitEnv() int32

//export r_conn_stack_enable
func rConnStackEnable() int32

//export r_sched_txn_bredrIsEnabled
func rSchedTxnBredrIsEnabled(en bool)

//export ble_controller_get_compile_version
func bleControllerGetCompileVersion() *byte

//export r_ble_hci_trans_cfg_hs
func rBleHciTransCfgHs(evt, evtArg, acl, aclArg unsafe.Pointer)

//export r_ble_hci_trans_buf_free
func rBleHciTransBufFree(buf *byte)

//export r_ble_hci_trans_hs_acl_tx
func rBleHciTransHsAclTx(om *mbuf) int32

//export r_os_msys_get_pkthdr
func rOsMsysGetPkthdr(dsize, userHdrLen uint16) *mbuf

//export r_os_mbuf_append
func rOsMbufAppend(om *mbuf, src unsafe.Pointer, n uint16) int32

//export r_os_mbuf_free_chain
func rOsMbufFreeChain(om *mbuf) int32

//export r_ble_lll_mmgmt_block_copy
func rBleLllMmgmtBlockCopy(dst, src unsafe.Pointer, size uint16)

//export r_btdm_hci_trans_buf_alloc
func rBtdmHciTransBufAlloc(typ uint8, connHandle uint16) *hciPkt

//export r_btdm_hci_trans_buf_free
func rBtdmHciTransBufFree(pkt *hciPkt)

//export r_btdm_hci_trans_rx
func rBtdmHciTransRx(pkt *hciPkt) int32

//export r_btdm_hci_trans_register_tx
func rBtdmHciTransRegisterTx(tx unsafe.Pointer, async bool) int32

//export co_orca_get_git_version_str
func coOrcaGetGitVersionStr() *byte

//export bredr_controller_init
func bredrControllerInit(cfg unsafe.Pointer) int32

//export bredr_register_setup_callback
func bredrRegisterSetupCallback(cb unsafe.Pointer)

//export bredr_register_ext_dep_callback
func bredrRegisterExtDepCallback(cb unsafe.Pointer)

//export bredr_register_crypto_funcs
func bredrRegisterCryptoFuncs(ops unsafe.Pointer) int32

//export bredr_register_bb_funcs
func bredrRegisterBbFuncs(ops unsafe.Pointer) int32

//export r_orca_log_set_printf
func rOrcaLogSetPrintf(fn unsafe.Pointer)

//export bredr_hci_trans_acl_rx
func bredrHciTransAclRx(pkt *hciPkt) int32

//export bredr_hci_trans_sync_rx
func bredrHciTransSyncRx(pkt *hciPkt) int32

//export bredr_hci_trans_register_tx
func bredrHciTransRegisterTx(acl, sync, evt unsafe.Pointer)

//export bredr_hci_trans_acl_tx_done
func bredrHciTransAclTxDone(pkt *hciPkt)

//export bredr_hci_trans_sync_tx_done
func bredrHciTransSyncTxDone(pkt *hciPkt)

//export bredr_hci_trans_evt_tx_done
func bredrHciTransEvtTxDone(pkt *hciPkt)

//export bredr_hci_trans_acl_free
func bredrHciTransAclFree(pkt *hciPkt) int32

//export bredr_hci_trans_sync_free
func bredrHciTransSyncFree(pkt *hciPkt) int32

//export bredr_hci_trans_evt_free
func bredrHciTransEvtFree(pkt *hciPkt) int32

//export bredr_ctrl_feat_coex_en
func bredrCtrlFeatCoexEn() int32

// libbtbb (esp-phy-lib).

//export bt_bb_v2_init_cmplx
func btBbV2InitCmplx(printVersion uint8)

//export coex_pti_v2
func coexPTIV2()

//export bt_bb_get_tx_pwr_table
func btBbGetTxPwrTable(length *uint8) *int8

//export bt_bb_tx_pwr_table_get
func btBbTxPwrTableGet(length *uint8, modemCfg uint8) *int8

//export bredr_tx_cca_set
func bredrTxCCASet(enable, threshLow, powerDrop0, powerHigh0, powerLow0, threshHighEn, threshHigh, powerDrop1, powerHigh1, powerLow1 uint32)

// The baseband functions the BR/EDR controller gets as a table: only
// their addresses are needed (a //go:linkname declaration may be taken
// as a value, an //export one may not).

//go:linkname bredrTxCCAFifoEmpty bredr_tx_cca_fifo_empty
func bredrTxCCAFifoEmpty() bool

//go:linkname bredrTxCCAFifoFull bredr_tx_cca_fifo_full
func bredrTxCCAFifoFull() bool

//go:linkname bredrTxCCAFifoCount bredr_tx_cca_fifo_count
func bredrTxCCAFifoCount() uint32

//go:linkname bredrTxCCAFifoRead bredr_tx_cca_fifo_read
func bredrTxCCAFifoRead() uint32

//go:linkname bredrTxCCAPeriod bredr_tx_cca_period
func bredrTxCCAPeriod(ruTime, ccaTime uint32)

//go:linkname bredrTxCCAFifoReset bredr_tx_cca_fifo_reset
func bredrTxCCAFifoReset()

//go:linkname bredrSetTxOnDelay bredr_set_tx_on_delay
func bredrSetTxOnDelay(delayUs uint32)

// The coexistence PTI table pointer the ROM reads (esp-radio btdm2: a
// stale one leaves the baseband waiting for a PTI grant). coex_pti_tab
// lives in libcoexist, coex_pti_tab_ptr in ROM (esp32s31.rom.coexist.ld).
//
//go:extern coex_pti_tab
var coexPTITab uint8

//go:extern coex_pti_tab_ptr
var coexPTITabPtr uint32

//export ets_delay_us
func etsDelayUs(us uint32)

// ------------------------------------------------------------------
// Configuration: esp_bt.h of ESP-IDF v6.1-255-g4dbfecac7e3
// (components/bt/include/esp32s31/include/esp_bt.h), field by field. The
// blob checks the versions and magics. Offsets: clang for ilp32
// checked below.
// ------------------------------------------------------------------

const (
	bleConfigVersion   = 0x20241029
	bleConfigMagic     = 0x5A5AA5A5
	btdmConfigVersion  = 0x20260127
	btdmConfigMagic    = 0x5a5aa5a5
	bredrConfigVersion = 0x20250327
	bredrConfigMagic   = 0x5A5AA5A5

	btModeBLE     = 0x01
	btModeClassic = 0x02
)

type bredrCfg struct {
	bredrVersion       uint32
	sleepMode          uint8
	btTestModeEn       uint8
	aclCCAEn           uint8
	ccaRSSIThr         int8
	maxACLConn         uint8
	maxSyncConn        uint8
	cpbTxLinkNum       uint8
	cpbRxLinkNum       uint8
	btSCODatapath      uint8
	hciTLType          uint8
	hciTLFuncs         unsafe.Pointer
	cfgMask            uint32
	hwTargetCode       uint32
	aclMinTxPwr        int8
	aclMaxTxPwr        int8
	apbTxPwr           int8
	pageTxPwr          int8
	pscanTxPwr         int8
	iscanTxPwr         int8
	cpbTxPwr           int8
	strainTxPwr        int8
	rfHwType           uint8
	staticACLUTxBufNb  uint8
	dynamicACLUTxBufNb uint8
	aclURxBufNb        uint8
	syncTxBufNb        uint8
	syncRxBufNb        uint8
	bits               uint8 // esco_ev4_supp:1 ... dtm_en:1, the first in bit 0
	mempoolSize        uint32
	mempoolOps         unsafe.Pointer
	bredrMagic         uint32
}

// bredrCfg.bits: bt_legacy_auth_vs_evt (the sixth bit field).
const bredrLegacyAuthVsEvt = 1 << 5

type btdmCfg struct {
	version       uint32
	taskStackSize uint16
	taskPrio      uint8
	taskRunCPU    uint8
	hciCmdNum     uint8
	hciConnNum    uint8
	sleepEn       uint8
	versionNum    uint8
	bluetoothMode uint8
	magic         uint32
}

type bleCfg struct {
	configVersion             uint32
	llResolvListSize          uint16
	hciEvtHiBufCount          uint16
	hciEvtLoBufCount          uint16
	llSyncListCnt             uint8
	llSyncCnt                 uint8
	llRspDupListCount         uint16
	llAdvDupListCount         uint16
	llTxPwrDbm                uint8
	rtcFreq                   uint64
	llSCA                     uint16
	llScanPhyNumber           uint8
	llConnDefAuthPyldTmo      uint16
	llJitterUsecs             uint8
	llSchedMaxAdvPduUsecs     uint16
	llSchedDirectAdvMaxUsecs  uint16
	llSchedAdvMaxUsecs        uint16
	scanRspDataMaxLen         uint16
	llCfgNumHciCmdPkts        uint8
	llCtrlProcTimeoutMs       uint32
	nimbleMaxConnections      uint16
	whitelistSize             uint8
	aclBufSize                uint16
	aclBufCount               uint16
	hciEvtBufSize             uint16
	multiAdvInstances         uint16
	extAdvMaxSize             uint16
	controllerTaskStackSize   uint16
	controllerTaskPrio        uint8
	controllerRunCPU          uint8
	enableQATest              uint8
	enableBQBTest             uint8
	enableTxCCA               uint8
	ccaRSSIThresh             uint8
	sleepEn                   uint8
	coexPhyCodedTxRxTimeLimit uint8
	disScanBackoff            uint8
	scanClassifyFilterEnable  uint8
	ccaDropMode               uint8
	ccaLowTxPwr               int8
	mainXtalFreq              uint8
	ignoreWlForDirectAdv      uint8
	enablePCL                 uint8
	csa2Select                uint8
	enableCSR                 uint8
	backoffRSSI               int8
	isoEnabled                bool
	isoBQBTest                bool
	isoFraUnseg               bool
	isoNSFCEn                 bool
	isoNSFCNum                uint8
	isoBufCount               uint8
	isoBufSize                uint16
	isoBigCount               uint8
	isoBisCount               uint16
	isoBisPerBig              uint8
	isoCigCount               uint8
	isoCisCount               uint16
	isoCisPerCig              uint8
	configMagic               uint32
}

type btCfgAll struct {
	ble   bleCfg
	bredr bredrCfg
	btdm  btdmCfg
}

// The C layout (clang's offsets for ilp32).
var (
	_ = [1]struct{}{}[unsafe.Offsetof(bleCfg{}.rtcFreq)-24]
	_ = [1]struct{}{}[unsafe.Offsetof(bleCfg{}.llCtrlProcTimeoutMs)-52]
	_ = [1]struct{}{}[unsafe.Offsetof(bleCfg{}.mainXtalFreq)-84]
	_ = [1]struct{}{}[unsafe.Offsetof(bleCfg{}.isoBufSize)-96]
	_ = [1]struct{}{}[unsafe.Offsetof(bleCfg{}.configMagic)-108]
	_ = [1]struct{}{}[unsafe.Sizeof(bleCfg{})-112]
	_ = [1]struct{}{}[unsafe.Offsetof(bredrCfg{}.hciTLFuncs)-16]
	_ = [1]struct{}{}[unsafe.Offsetof(bredrCfg{}.rfHwType)-36]
	_ = [1]struct{}{}[unsafe.Offsetof(bredrCfg{}.bits)-42]
	_ = [1]struct{}{}[unsafe.Offsetof(bredrCfg{}.mempoolSize)-44]
	_ = [1]struct{}{}[unsafe.Offsetof(bredrCfg{}.bredrMagic)-52]
	_ = [1]struct{}{}[unsafe.Sizeof(bredrCfg{})-56]
	_ = [1]struct{}{}[unsafe.Offsetof(btdmCfg{}.bluetoothMode)-12]
	_ = [1]struct{}{}[unsafe.Offsetof(btdmCfg{}.magic)-16]
	_ = [1]struct{}{}[unsafe.Sizeof(btdmCfg{})-20]
	_ = [1]struct{}{}[unsafe.Offsetof(btCfgAll{}.bredr)-112]
	_ = [1]struct{}{}[unsafe.Offsetof(btCfgAll{}.btdm)-168]
	_ = [1]struct{}{}[unsafe.Sizeof(btCfgAll{})-192]
)

// hci_driver_packet_t (porting_btdm/transport/include/esp_hci_driver.h).
type hciPkt struct {
	next   *hciPkt
	data   *byte
	length uint16
	flags  uint8
	typ    uint8
}

// NimBLE's os_mbuf, as esp-radio reads it (one ACL packet may be a chain).
type mbuf struct {
	data      *byte
	flags     uint8
	pkthdrLen uint8
	len       uint16
	omp       unsafe.Pointer
	next      *mbuf
}

const (
	h4Cmd  = 0x01
	h4ACL  = 0x02
	h4Sync = 0x03
	h4Evt  = 0x04
)

// Classic Bluetooth links and their send buffers: the defaults for
// StartBT and for the zero fields of a BTConfig (ESP-IDF's: 2 links, 4
// buffers).
//
// Deprecated: set BTConfig.ClassicLinks and ClassicTxBuffers and call
// StartBTConfig.
var (
	BRACL   uint8 = 2
	BRTxBuf uint8 = 4

	// Set with -X by tools/radiobuild.sh for the old S31_CFLAGS
	// -DS31_BR_ACL=n -DS31_BR_TXBUF=n: override the above.
	brACLFlag, brTxBufFlag string
)

// What the controller is configured with (btInit, from StartBTConfig).
var classicLinks, classicTxBufs uint8

func flagUint8(s string, def uint8) uint8 {
	if s == "" {
		return def
	}
	n := 0
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return def
		}
		n = n*10 + int(s[i]-'0')
	}
	return uint8(n)
}

// ------------------------------------------------------------------
// Logs
// ------------------------------------------------------------------

var btTag = [3]byte{'b', 't', 0}

// btLogS logs prefix, the C string s and "]" at info level.
func btLogS(prefix string, s *byte) {
	var b [100]byte
	n := copy(b[:], prefix)
	n += copy(b[n:], cstrN(s, 80))
	n += copy(b[n:], "]")
	logLine(3, &btTag[0], &b[0], int32(n))
}

var orcaTag = [5]byte{'o', 'r', 'c', 'a', 0}

// The BR/EDR controller's printf (ESP-IDF bredr.c bredr_log_printf: "[L] "
// level prefix, then "%s: " and the tag as the first argument).
func btBredrPrintf(format *byte, a1, a2, a3, a4, a5, a6, a7, s0, s1, s2, s3, s4, s5, s6, s7 uint32) int32 {
	if format == nil {
		return -1
	}
	f := unsafe.Slice(format, 4)
	level := uint32(3)
	if f[0] == '[' && f[1] != 0 && f[2] == ']' && f[3] == ' ' {
		switch f[1] {
		case 'E':
			level = 1
		case 'W':
			level = 2
		case 'D':
			level = 4
		case 'V':
			level = 5
		}
		format = (*byte)(unsafe.Add(unsafe.Pointer(format), 4))
		f = unsafe.Slice(format, 4)
	}
	var v vaWords
	v.put([16]uint32{0, a1, a2, a3, a4, a5, a6, a7, s0, s1, s2, s3, s4, s5, s6, s7})
	tag, first := &orcaTag[0], 1
	if f[0] == '%' && f[1] == 's' && f[2] == ':' && f[3] == ' ' {
		tag, first = (*byte)(unsafe.Pointer(uintptr(a1))), 2
		format = (*byte)(unsafe.Add(unsafe.Pointer(format), 4))
	}
	logWritev(level, tag, format, v.at(first))
	return 0
}

// ------------------------------------------------------------------
// OSAL: critical sections, time, memory, tasks, interrupts
// ------------------------------------------------------------------

// Nesting count; the blob doesn't always pass enter's return value back
// to exit (esp-radio), so the saved state is ours.
var (
	btCritNest  uint32
	btCritSaved uint32
)

//export wr_btdm_osal_hw_enter_critical
func btEnterCritical() uint32 {
	m := wifiIntDisable(nil)
	if btCritNest == 0 {
		btCritSaved = m
	}
	btCritNest++
	return 0
}

//export wr_btdm_osal_hw_exit_critical
func btExitCritical(ctx uint32) {
	if btCritNest == 0 {
		return
	}
	btCritNest--
	if btCritNest == 0 {
		wifiIntRestore(nil, btCritSaved)
	}
}

//export wr_btdm_osal_hw_is_in_critical
func btIsInCritical() uint8 { return uint8(btCritNest) }

// One tick is one millisecond (ESP-IDF's BTDM_OSAL_USE_ESP_TIMER, and our
// kernel's tick).

//export wr_btdm_osal_time_get
func btTimeGet() uint32 { return btTicks() }

//export wr_btdm_osal_time_ms_to_ticks
func btMsToTicks(ms uint32, out *uint32) int32 { *out = ms; return 0 }

//export wr_btdm_osal_time_ticks_to_ms
func btTicksToMs(ticks uint32, out *uint32) int32 { *out = ticks; return 0 }

//export wr_btdm_osal_time_ms_to_ticks32
func btMsToTicks32(ms uint32) uint32 { return ms }

//export wr_btdm_osal_time_ticks_to_ms32
func btTicksToMs32(ticks uint32) uint32 { return ticks }

//export wr_btdm_osal_get_time_forever
func btTimeForever() uint32 { return 0xFFFFFFFF }

//export wr_btdm_osal_ets_delay_us
func btDelayUs(us uint32) { etsDelayUs(us) }

func btMalloc(size, flags uint32) unsafe.Pointer { return malloc(uintptr(size)) }

func btFree(p unsafe.Pointer) {
	if p != nil {
		free(p)
	}
}

//export wr_btdm_osal_malloc
func wrBtMalloc(size, flags uint32) unsafe.Pointer { return btMalloc(size, flags) }

//export wr_btdm_osal_free
func wrBtFree(p unsafe.Pointer) { btFree(p) }

func btCalloc(size uintptr) unsafe.Pointer { return zalloc(size) }

// Not referenced by this blob (BT_CTRL_MULTI_LINK_ENABLED), kept for an
// older one; as ESP-IDF.
//
//export wr_btdm_osal_mmgmt_block_malloc
func btBlockMalloc(size uint32) unsafe.Pointer {
	a := (*uint32)(btMalloc(size+4, 0))
	if a == nil {
		return nil
	}
	*a = 5<<29 | (size+4)>>2
	return unsafe.Add(unsafe.Pointer(a), 4)
}

//export wr_btdm_osal_mmgmt_block_free
func btBlockFree(p unsafe.Pointer) {
	if p != nil {
		btFree(unsafe.Add(p, -4))
	}
}

//export wr_btdm_osal_mmgmt_block_copy
func btBlockCopy(dst, src unsafe.Pointer, size uint16) { rBleLllMmgmtBlockCopy(dst, src, size) }

//export wr_btdm_osal_task_create
func btTaskCreate(fn unsafe.Pointer, name *byte, stack uint32, arg unsafe.Pointer, prio uint32, handle unsafe.Pointer, core uint32) int32 {
	if taskCreatePinned(fn, name, stack, arg, prio, handle, core) == 1 {
		return 0
	}
	return 12
}

//export wr_btdm_osal_task_delete
func btTaskDelete(h unsafe.Pointer) { taskDelete(h) }

// As esp-radio: the handle isn't written (we never free).
//
//export wr_btdm_osal_intr_alloc
func btOsalIntrAlloc(src, flags int32, fn, arg, handle unsafe.Pointer) int32 {
	if fn == nil {
		return 3 // BTDM_OSAL_INVALID_PARM
	}
	return btIntrAlloc(uint32(src), fn, arg)
}

//export wr_btdm_osal_intr_free
func btIntrFree(h unsafe.Pointer) int32 { return 0 }

//export wr_btdm_osal_read_efuse_mac
func btReadEfuseMAC(mac *byte) int32 { return readMAC(mac, 2) }

//export wr_btdm_osal_srand
func btSrand(seed uint32) {}

// wr_btdm_osal_rand: random.go.

// ------------------------------------------------------------------
// OSAL: events, event queues, callouts (NimBLE's NPL model)
// ------------------------------------------------------------------

// The blob's handles are one pointer each (struct btdm_osal_event { void
// *event; } etc.); the objects behind them are ours, from the arena.
type btHandle struct{ p unsafe.Pointer }

type btEvent struct {
	queued bool
	fn     unsafe.Pointer // void (*)(struct btdm_osal_event *)
	arg    unsafe.Pointer
}

// An event queue: a ring of event handles and a semaphore counting them
// (the kernel's queue can't take an item out of the middle); the items
// follow the header.
type btEventQ struct {
	sem                unsafe.Pointer
	head, count, depth uint16
}

const btEventQItems = (unsafe.Sizeof(btEventQ{}) + 3) &^ 3

func (q *btEventQ) item(i uint16) **btHandle {
	return (**btHandle)(unsafe.Add(unsafe.Pointer(q), btEventQItems+uintptr(i)*4))
}

var btEvQDepth uint16 = 128

func evOf(ev *btHandle) *btEvent {
	if ev == nil {
		return nil
	}
	return (*btEvent)(ev.p)
}

//export wr_btdm_osal_event_init
func btEventInit(ev *btHandle, fn, arg unsafe.Pointer) {
	if ev == nil {
		return
	}
	if ev.p == nil {
		ev.p = btCalloc(unsafe.Sizeof(btEvent{}))
	}
	e := (*btEvent)(ev.p)
	if e == nil {
		btAssert(0, &noMemEvent[0], 0, 0)
		return
	}
	e.queued, e.fn, e.arg = false, fn, arg
}

var (
	noMemEvent  = [21]byte{'e', 'v', 'e', 'n', 't', '_', 'i', 'n', 'i', 't', ':', ' ', 'n', 'o', ' ', 'm', 'e', 'm', 'o', 'r', 0}
	noMemEventQ = [22]byte{'e', 'v', 'e', 'n', 't', 'q', '_', 'i', 'n', 'i', 't', ':', ' ', 'n', 'o', ' ', 'm', 'e', 'm', 'o', 'r', 0}
	evqNoQueue  = [29]byte{'e', 'v', 'e', 'n', 't', 'q', '_', 'p', 'u', 't', ':', ' ', 'n', 'o', ' ', 'q', 'u', 'e', 'u', 'e', ' ', 'o', 'r', ' ', 'e', 'v', 'n', 't', 0}
	evqFull     = [16]byte{'e', 'v', 'e', 'n', 't', 'q', '_', 'p', 'u', 't', ':', ' ', 'f', 'u', 'l', 0}
)

//export wr_btdm_osal_event_deinit
func btEventDeinit(ev *btHandle) {
	if ev != nil && ev.p != nil {
		free(ev.p)
		ev.p = nil
	}
}

//export wr_btdm_osal_event_reset
func btEventReset(ev *btHandle) {
	if e := evOf(ev); e != nil {
		e.queued = false
	}
}

//export wr_btdm_osal_event_is_queued
func btEventIsQueued(ev *btHandle) bool {
	e := evOf(ev)
	return e != nil && e.queued
}

//export wr_btdm_osal_event_get_arg
func btEventGetArg(ev *btHandle) unsafe.Pointer {
	if e := evOf(ev); e != nil {
		return e.arg
	}
	return nil
}

//export wr_btdm_osal_event_set_arg
func btEventSetArg(ev *btHandle, arg unsafe.Pointer) {
	if e := evOf(ev); e != nil {
		e.arg = arg
	}
}

//export wr_btdm_osal_event_run
func btEventRun(ev *btHandle) {
	if e := evOf(ev); e != nil && e.fn != nil {
		call1(e.fn, unsafe.Pointer(ev))
	}
}

//export wr_btdm_osal_eventq_init
func btEventQInit(evq *btHandle) {
	if evq == nil {
		return
	}
	if q := (*btEventQ)(evq.p); q != nil { // ESP-IDF: an existing queue is emptied
		m := btEnterCritical()
		q.head, q.count = 0, 0
		for semphrTake(q.sem, 0) != 0 {
		}
		btExitCritical(m)
		return
	}
	q := (*btEventQ)(btCalloc(btEventQItems + uintptr(btEvQDepth)*4))
	if q == nil {
		btAssert(0, &noMemEventQ[0], 0, 0)
		return
	}
	q.depth = btEvQDepth
	q.sem = semphrCreate(0, 0) // no limit, empty
	evq.p = unsafe.Pointer(q)
}

//export wr_btdm_osal_eventq_deinit
func btEventQDeinit(evq *btHandle) {
	if evq != nil && evq.p != nil {
		q := (*btEventQ)(evq.p)
		semphrDelete(q.sem)
		free(evq.p)
		evq.p = nil
	}
}

func btEvqPut(evq, ev *btHandle, front bool) {
	var q *btEventQ
	if evq != nil {
		q = (*btEventQ)(evq.p)
	}
	e := evOf(ev)
	if q == nil || e == nil {
		btAssert(0, &evqNoQueue[0], uint32(uintptr(unsafe.Pointer(evq))), uint32(uintptr(unsafe.Pointer(ev))))
		return
	}
	m := btEnterCritical()
	if e.queued { // ESP-IDF: already in
		btExitCritical(m)
		return
	}
	if q.count == q.depth {
		btExitCritical(m)
		btAssert(0, &evqFull[0], uint32(q.depth), 0)
		return
	}
	if front {
		q.head = (q.head + q.depth - 1) % q.depth
		*q.item(q.head) = ev
	} else {
		*q.item((q.head + q.count) % q.depth) = ev
	}
	q.count++
	e.queued = true
	btExitCritical(m)
	semphrGive(q.sem) // interrupt-safe
}

//export wr_btdm_osal_eventq_put
func btEventQPut(evq, ev *btHandle) { btEvqPut(evq, ev, false) }

//export wr_btdm_osal_eventq_put_to_front
func btEventQPutFront(evq, ev *btHandle) { btEvqPut(evq, ev, true) }

//export wr_btdm_osal_eventq_get
func btEventQGet(evq *btHandle, tmo uint32) *btHandle {
	if evq == nil || evq.p == nil {
		return nil
	}
	q := (*btEventQ)(evq.p)
	if isFromISR() {
		tmo = 0 // ESP-IDF asserts tmo == 0 here
	}
	if semphrTake(q.sem, tmo) == 0 {
		return nil
	}
	var ev *btHandle
	m := btEnterCritical()
	if q.count != 0 { // 0 when eventq_remove took it meanwhile
		ev = *q.item(q.head)
		q.head = (q.head + 1) % q.depth
		q.count--
		if e := evOf(ev); e != nil {
			e.queued = false
		}
	}
	btExitCritical(m)
	return ev
}

//export wr_btdm_osal_eventq_remove
func btEventQRemove(evq, ev *btHandle) {
	e := evOf(ev)
	if evq == nil || evq.p == nil || e == nil {
		return
	}
	q := (*btEventQ)(evq.p)
	m := btEnterCritical()
	if e.queued {
		n, k := q.count, uint16(0)
		for i := uint16(0); i < n; i++ {
			x := *q.item((q.head + i) % q.depth)
			if x != ev {
				*q.item((q.head + k) % q.depth) = x
				k++
			}
		}
		if k != n {
			q.count = k
			semphrTake(q.sem, 0) // may fail if a getter holds it: see eventq_get
		}
		e.queued = false
	}
	btExitCritical(m)
}

//export wr_btdm_osal_eventq_is_empty
func btEventQIsEmpty(evq *btHandle) bool {
	return evq == nil || evq.p == nil || (*btEventQ)(evq.p).count == 0
}

// Callouts: an ETSTimer of timer.go (its struct is ours: next, expire,
// period, fn, arg) that posts the event, or runs it without a queue.
// Timer functions run in timer.go's thread, not in an interrupt.
type btCallout struct {
	timer  [5]uint32
	evq    *btHandle
	ev     btHandle
	expiry uint32
}

func btCalloutOf(co *btHandle) *btCallout {
	if co == nil {
		return nil
	}
	return (*btCallout)(co.p)
}

func btCalloutFire(arg unsafe.Pointer) {
	c := (*btCallout)(arg)
	if c.evq != nil {
		btEventQPut(c.evq, &c.ev)
	} else {
		btEventRun(&c.ev)
	}
}

//export wr_btdm_osal_callout_init
func btCalloutInit(co, evq *btHandle, fn, arg unsafe.Pointer) int32 {
	if co == nil {
		return -1
	}
	if co.p == nil {
		c := (*btCallout)(btCalloc(unsafe.Sizeof(btCallout{})))
		if c == nil {
			return -1
		}
		timerSetfn(unsafe.Pointer(&c.timer), cfunc(btCalloutFire), unsafe.Pointer(c))
		co.p = unsafe.Pointer(c)
	}
	c := (*btCallout)(co.p)
	c.evq = evq
	btEventInit(&c.ev, fn, arg)
	return 0
}

//export wr_btdm_osal_callout_deinit
func btCalloutDeinit(co *btHandle) {
	c := btCalloutOf(co)
	if c == nil {
		return
	}
	timerDone(unsafe.Pointer(&c.timer))
	if c.evq != nil {
		btEventQRemove(c.evq, &c.ev)
	}
	btEventDeinit(&c.ev)
	free(co.p)
	co.p = nil
}

//export wr_btdm_osal_callout_reset
func btCalloutReset(co *btHandle, ticks uint32) int32 {
	c := btCalloutOf(co)
	if c == nil {
		return 3
	}
	timerDisarm(unsafe.Pointer(&c.timer))
	if c.evq != nil {
		btEventQRemove(c.evq, &c.ev)
	}
	if ticks == 0 {
		ticks = 1
	}
	c.expiry = btTicks() + ticks
	timerArm(unsafe.Pointer(&c.timer), ticks, false)
	return 0
}

//export wr_btdm_osal_callout_mem_reset
func btCalloutMemReset(co *btHandle) {
	if c := btCalloutOf(co); c != nil {
		btEventReset(&c.ev)
	}
}

//export wr_btdm_osal_callout_stop
func btCalloutStop(co *btHandle) {
	c := btCalloutOf(co)
	if c == nil {
		return
	}
	timerDisarm(unsafe.Pointer(&c.timer))
	if c.evq != nil {
		btEventQRemove(c.evq, &c.ev)
	}
}

//export wr_btdm_osal_callout_is_active
func btCalloutIsActive(co *btHandle) bool {
	c := btCalloutOf(co)
	return c != nil && btTimerArmed(unsafe.Pointer(&c.timer))
}

//export wr_btdm_osal_callout_get_ticks
func btCalloutGetTicks(co *btHandle) uint32 {
	if c := btCalloutOf(co); c != nil {
		return c.expiry
	}
	return 0
}

//export wr_btdm_osal_callout_remaining_ticks
func btCalloutRemainingTicks(co *btHandle, now uint32) uint32 {
	c := btCalloutOf(co)
	if c == nil || !btTimerArmed(unsafe.Pointer(&c.timer)) {
		return 0
	}
	if left := int32(c.expiry - now); left > 0 {
		return uint32(left)
	}
	return 0
}

//export wr_btdm_osal_callout_set_arg
func btCalloutSetArg(co *btHandle, arg unsafe.Pointer) {
	if c := btCalloutOf(co); c != nil {
		btEventSetArg(&c.ev, arg)
	}
}

// ------------------------------------------------------------------
// OSAL: mutexes and semaphores
// ------------------------------------------------------------------

const (
	osalOK      = 0
	osalInvalid = 3
	osalTimeout = 6
)

//export wr_btdm_osal_mutex_init
func btMutexInit(mu *btHandle) int32 {
	if mu == nil {
		return osalInvalid
	}
	if mu.p == nil {
		mu.p = mutexCreate()
	}
	if mu.p == nil {
		return osalInvalid
	}
	return osalOK
}

//export wr_btdm_osal_mutex_deinit
func btMutexDeinit(mu *btHandle) int32 {
	if mu == nil || mu.p == nil {
		return osalInvalid
	}
	mutexDelete(mu.p)
	mu.p = nil
	return osalOK
}

//export wr_btdm_osal_mutex_pend
func btMutexPend(mu *btHandle, timeout uint32) int32 {
	if mu == nil || mu.p == nil || isFromISR() {
		return osalInvalid
	}
	if btMutexLockFor(mu.p, timeout) != 0 {
		return osalOK
	}
	return osalTimeout
}

//export wr_btdm_osal_mutex_release
func btMutexRelease(mu *btHandle) int32 {
	if mu == nil || mu.p == nil || isFromISR() {
		return osalInvalid
	}
	if mutexUnlock(mu.p) != 0 {
		return osalOK
	}
	return osalTimeout
}

// esp-radio: a counting semaphore with room for 128.
//
//export wr_btdm_osal_sem_init
func btSemInit(sem *btHandle, tokens uint16) int32 {
	if sem == nil {
		return osalInvalid
	}
	if sem.p == nil {
		sem.p = semphrCreate(128, uint32(tokens))
	}
	if sem.p == nil {
		return osalInvalid
	}
	return osalOK
}

//export wr_btdm_osal_sem_deinit
func btSemDeinit(sem *btHandle) int32 {
	if sem == nil || sem.p == nil {
		return osalInvalid
	}
	semphrDelete(sem.p)
	sem.p = nil
	return osalOK
}

//export wr_btdm_osal_sem_pend
func btSemPend(sem *btHandle, timeout uint32) int32 {
	if sem == nil || sem.p == nil {
		return osalInvalid
	}
	if isFromISR() && timeout != 0 {
		return osalInvalid
	}
	if semphrTake(sem.p, timeout) != 0 {
		return osalOK
	}
	return osalTimeout
}

//export wr_btdm_osal_sem_release
func btSemRelease(sem *btHandle) int32 {
	if sem == nil || sem.p == nil {
		return osalInvalid
	}
	if semphrGive(sem.p) != 0 {
		return osalOK
	}
	return osalTimeout
}

//export wr_btdm_osal_sem_get_count
func btSemGetCount(sem *btHandle) uint16 {
	if sem == nil || sem.p == nil {
		return 0
	}
	return uint16(btSemCount(sem.p))
}

// ------------------------------------------------------------------
// Asserts, logs, coexistence, external functions
// ------------------------------------------------------------------

//export wr_btdm_assert
func wrBtdmAssert(file *byte, line, p0, p1 int32, typ uint8) {
	btAssert(uint32(line), file, uint32(p0), uint32(p1))
}

// The controller's binary log: off (ESP-IDF without
// CONFIG_BT_LE_CONTROLLER_LOG_ENABLED).

//export wr_btdm_log_set_flags
func btLogSetFlags(f uint8) {}

//export wr_btdm_log_reset_flags
func btLogResetFlags(f uint8) {}

//export wr_btdm_log_internal_x0
func btLogX0(a uint32) {}

//export wr_btdm_log_internal_x1
func btLogX1(a, b uint32) {}

//export wr_btdm_log_internal_x2
func btLogX2(a, b, c uint32) {}

//export wr_btdm_log_internal_x3
func btLogX3(a, b, c, d uint32) {}

//export wr_btdm_log_internal_hex
func btLogHex(a, b, c uint32) {}

//export wr_btdm_log_raw_export
func btLogRawExport(a uint16, b, c uint32) {}

// Coexistence: ESP-IDF's btdm_coex.c with CONFIG_SW_COEXIST_ENABLE (and
// esp-radio's btdm2 with its coex feature): libcoexist, through the
// adapter coexosi.go registers. With Coex off, ESP-IDF's values without
// coexistence: the *_get ones report failure and write nothing. See

const coexSchmCallbackTypeBT = 1

//export wr_btdm_coex_schm_status_bit_set
func btCoexBitSet(t, s uint32) {
	if coexOn != 0 {
		coexSchmStatusBitSet(t, s)
	}
}

//export wr_btdm_coex_schm_status_bit_clear
func btCoexBitClear(t, s uint32) {
	if coexOn != 0 {
		coexSchmStatusBitClear(t, s)
	}
}

//export wr_btdm_coex_schm_register_btdm_callback
func btCoexRegisterCallback(cb unsafe.Pointer) int32 {
	if coexOn == 0 {
		return 0
	}
	return coexSchmRegisterCallback(coexSchmCallbackTypeBT, cb)
}

//export wr_btdm_coex_schm_interval_get
func btCoexIntervalGet() uint32 {
	if coexOn == 0 {
		return 0
	}
	return coexSchmIntervalGet()
}

// esp-radio clamps to 1: before a scheme runs the scheduler reports 0,
// and 1 is what the controller sees without coexistence.
//
//export wr_btdm_coex_schm_curr_period_get
func btCoexPeriodGet() uint8 {
	if coexOn == 0 {
		return 1
	}
	if p := coexSchmCurrPeriodGet(); p != 0 {
		return p
	}
	return 1
}

//export wr_btdm_coex_schm_curr_phase_get
func btCoexPhaseGet() unsafe.Pointer {
	if coexOn == 0 {
		return nil
	}
	return coexSchmCurrPhaseGet()
}

//export wr_btdm_coex_register_wifi_channel_change_callback
func btCoexRegisterChannelCB(cb unsafe.Pointer) int32 {
	if coexOn == 0 {
		return -1
	}
	return coexRegisterWifiChannelChangeCallback(cb)
}

//export wr_btdm_coex_wifi_channel_get
func btCoexWifiChannelGet(p, s *uint8) int32 {
	if coexOn == 0 {
		return -1
	}
	return coexWifiChannelGet(p, s)
}

// ESP-IDF returns 0 here and leaves the outputs as they were (its
// coex_version_get_value call is #if 0); esp-radio fills them in from
// libcoexist, and so do we: the outputs are the controller's,
// uninitialised.
//
//export wr_btdm_coex_version_get
func btCoexVersionGet(a, b, c *uint32) int32 {
	if coexOn == 0 {
		return -1
	}
	var v [3]uint8
	r := coexVersionGetValue(&v)
	if r == 0 {
		if a != nil {
			*a = uint32(v[0])
		}
		if b != nil {
			*b = uint32(v[1])
		}
		if c != nil {
			*c = uint32(v[2])
		}
	}
	return r
}

// The ISO hooks: ESP-IDF only with CONFIG_BT_LE_ISO_SUPPORT, which our
// LE configuration leaves off (iso_enabled false).

//export wr_btdm_coex_iso_start
func btCoexISOStart(info unsafe.Pointer) int32 { return 0 }

//export wr_btdm_coex_iso_stop
func btCoexISOStop(h uint16) int32 { return 0 }

//export wr_btdm_coex_iso_protect_frame_thres_get
func btCoexISOThres() uint16 { return 0 }

//export wr_btdm_coex_iso_start_int_handle
func btCoexISOStartInt(h uint16, d uint32) {}

//export wr_btdm_coex_iso_end_int_handle
func btCoexISOEndInt(h uint16, d uint32) {}

//export wr_btdm_coex_ble_idle_time_inform
func btCoexBLEIdle(s, d uint32) {
	if coexOn != 0 {
		coexBLEIdleTimeInform(s, d)
	}
}

//export wr_btdm_coex_register_ble_cb
func btCoexRegisterBLECB(t uint32, f unsafe.Pointer) int32 {
	if coexOn == 0 {
		return 0
	}
	return coexRegisterBLECB(uint8(t), f)
}

// ESP-IDF btdm_external.c.
//
//export wr_btdm_external_bb_get_tx_pwr_table
func btTxPwrTable(length *uint8, modemCfg uint8) *int8 {
	if modemCfg == 2 { // TX_PWR_TABLE_MODEM_CFG_BREDR
		return btBbTxPwrTableGet(length, modemCfg)
	}
	return btBbGetTxPwrTable(length)
}

// ESP-IDF btdm_lp.c turns the BT modem clocks on and off here around
// sleep; ours stay on while the controller runs (esp-radio: a no-op).
//
//export e_btdm_lp_modem_clock_set
func btLpModemClockSet(enable bool) {}

// libble_app calls abs; TinyGo's picolibc build leaves it out.
//
//export abs
func cAbs(x int32) int32 {
	if x < 0 {
		return -x
	}
	return x
}

var restartTag = [12]byte{'e', 's', 'p', '_', 'r', 'e', 's', 't', 'a', 'r', 't', 0}

//export esp_restart
func espRestart() { btAssert(0, &restartTag[0], 0, 0) }

// ------------------------------------------------------------------
// Pairing crypto, as ESP-IDF's bredr.c and NimBLE's ble_sm_alg do it with
// tinycrypt (radio/tinycrypt, its Go port): keys and
// coordinates go to and from the controllers little-endian, tinycrypt
// works big-endian. The controllers call these on core 1: nothing here
// allocates (fixed-size arrays and state structs on the stack).
// ------------------------------------------------------------------

func btSwap(dst, src []byte) {
	n := len(src)
	for i := range n {
		dst[n-1-i] = src[i]
	}
}

func btSwapInPlace(b []byte) {
	n := len(b)
	for i := range n / 2 {
		b[i], b[n-1-i] = b[n-1-i], b[i]
	}
}

func btCurve(p256 bool) *tinycrypt.Curve {
	if p256 {
		return tinycrypt.P256()
	}
	return tinycrypt.P192()
}

func btKeypair(p256 bool, public, private *byte) int32 {
	c := btCurve(p256)
	n := c.Bytes()
	var pub [tinycrypt.PublicKeySize]byte
	priv := unsafe.Slice(private, n)
	if !tinycrypt.MakeKey(pub[:2*n], priv, c, btRNG{}) {
		return -1
	}
	out := unsafe.Slice(public, 2*n)
	btSwap(out[:n], pub[:n])
	btSwap(out[n:], pub[n:2*n])
	btSwapInPlace(priv)
	return 0
}

func btDHKey(p256 bool, x, y, privLE, out *byte) int32 {
	c := btCurve(p256)
	n := c.Bytes()
	var dh, priv [tinycrypt.PrivateKeySize]byte
	var pk [tinycrypt.PublicKeySize]byte
	btSwap(pk[:n], unsafe.Slice(x, n))
	btSwap(pk[n:2*n], unsafe.Slice(y, n))
	btSwap(priv[:n], unsafe.Slice(privLE, n))
	ok := tinycrypt.ValidPublicKey(pk[:2*n], c) >= 0 &&
		tinycrypt.SharedSecret(pk[:2*n], priv[:n], dh[:n], c, btRNG{})
	clear(priv[:])
	if !ok {
		return -1
	}
	btSwap(unsafe.Slice(out, n), dh[:n])
	return 0
}

func btECCGenKeyPair(pub, priv *byte) int32     { return btKeypair(true, pub, priv) }
func btECCGenDHKey(x, y, priv, out *byte) int32 { return btDHKey(true, x, y, priv, out) }
func btKeypair192(pub, priv *byte) int32        { return btKeypair(false, pub, priv) }
func btDHKey192(x, y, priv, out *byte) int32    { return btDHKey(false, x, y, priv, out) }

func btAESCMAC(key, in *byte, n uintptr, out *byte) int32 {
	var s tinycrypt.CMAC
	s.Setup((*[tinycrypt.AESKeySize]byte)(unsafe.Pointer(key)))
	if !s.Update(unsafe.Slice(in, n)) {
		return -1
	}
	s.Final((*[tinycrypt.AESBlockSize]byte)(unsafe.Pointer(out)))
	return 0
}

func btSHA256(msg *byte, n uint32, digest *byte) int32 {
	var s tinycrypt.SHA256
	s.Init()
	s.Update(unsafe.Slice(msg, n))
	s.Final((*[tinycrypt.SHA256DigestSize]byte)(unsafe.Pointer(digest)))
	return 0
}

func btHMAC(key *byte, kl uint32, msg *byte, ml uint32, digest *byte) int32 {
	var h tinycrypt.HMAC
	if !h.SetKey(unsafe.Slice(key, kl)) {
		return -1
	}
	h.Init()
	h.Update(unsafe.Slice(msg, ml))
	h.Final((*[tinycrypt.SHA256DigestSize]byte)(unsafe.Pointer(digest)))
	return 0
}

// BLE ext funcs (ESP-IDF ble.c struct ext_funcs_t, EXT_FUNC_VERSION).
var btExtFuncs = [10]unsafe.Pointer{
	unsafe.Pointer(uintptr(0x20250819)), // ext_version
	cfunc(btMalloc),                     // malloc
	cfunc(btFree),                       // free
	cfunc(btAssert),                     // osi_assert
	cfunc(rand),                         // os_random
	cfunc(btECCGenKeyPair),              // ecc_gen_key_pair
	cfunc(btECCGenDHKey),                // ecc_gen_dh_key
	cfunc(nothing),                      // reset_rpa
	cfunc(btAESCMAC),                    // ecc_aes_cmac
	unsafe.Pointer(uintptr(0xA5A5A5A5)), // magic
}

// BR/EDR: crypto, baseband and memory pool operations (ESP-IDF bredr.c).
// The crypto is for Secure Simple Pairing (P-192/P-256 ECDH, SHA-256,
// HMAC-SHA-256).
var btBredrCrypto = [6]unsafe.Pointer{
	cfunc(btECCGenKeyPair), // ecc256_gen_key_pair
	cfunc(btECCGenDHKey),   // ecc256_gen_dhkey
	cfunc(btKeypair192),    // ecc192_gen_key_pair
	cfunc(btDHKey192),      // ecc192_gen_dhkey
	cfunc(btSHA256),        // sha256
	cfunc(btHMAC),          // hmac
}

// cca_set takes its ten values as a struct.
func btCCASet(p *[10]uint32) {
	bredrTxCCASet(p[0], p[1], p[2], p[3], p[4], p[5], p[6], p[7], p[8], p[9])
}

var btBredrBB = [8]unsafe.Pointer{
	cfunc(bredrTxCCAFifoEmpty),
	cfunc(bredrTxCCAFifoFull),
	cfunc(bredrTxCCAFifoCount),
	cfunc(bredrTxCCAFifoRead),
	cfunc(bredrTxCCAPeriod),
	cfunc(btCCASet),
	cfunc(bredrTxCCAFifoReset),
	cfunc(bredrSetTxOnDelay),
}

// ESP-IDF hands the controller a TLSF pool over the memory it gives
// create_with_pool. The controller checks that every buffer it frees lies
// in that memory (r_orca_mempool_contains_mem, else an assert), so ours
// allocates there too: first fit over a free list, blocks with an 8-byte
// header (size, next), neighbours merged on free.
type poolBlk struct {
	size uint32 // whole block, header included
	next *poolBlk
}

type pool struct{ free *poolBlk }

func poolCreate(mem unsafe.Pointer, size, max uintptr) unsafe.Pointer {
	if mem == nil || size < 64 {
		return nil
	}
	p := (uintptr(mem) + 7) &^ 7
	end := (uintptr(mem) + size) &^ 7
	h := (*pool)(unsafe.Pointer(p))
	b := (*poolBlk)(unsafe.Pointer(p + 8))
	b.size = uint32(end - (p + 8))
	b.next = nil
	h.free = b
	return unsafe.Pointer(h)
}

func poolDestroy(p unsafe.Pointer) {}

func poolMalloc(pl unsafe.Pointer, n uintptr) unsafe.Pointer {
	h := (*pool)(pl)
	if h == nil {
		return nil
	}
	need := uint32((n + unsafe.Sizeof(poolBlk{}) + 7) &^ 7)
	m := wifiIntDisable(nil)
	pp := &h.free
	for b := *pp; b != nil; pp, b = &b.next, b.next {
		if b.size < need {
			continue
		}
		if b.size-need >= 2*uint32(unsafe.Sizeof(poolBlk{})) {
			r := (*poolBlk)(unsafe.Add(unsafe.Pointer(b), need))
			r.size = b.size - need
			r.next = b.next
			b.size = need
			*pp = r
		} else {
			*pp = b.next
		}
		wifiIntRestore(nil, m)
		return unsafe.Add(unsafe.Pointer(b), unsafe.Sizeof(poolBlk{}))
	}
	wifiIntRestore(nil, m)
	return nil
}

func poolFree(pl, x unsafe.Pointer) {
	h := (*pool)(pl)
	if h == nil || x == nil {
		return
	}
	b := (*poolBlk)(unsafe.Add(x, -int(unsafe.Sizeof(poolBlk{}))))
	m := wifiIntDisable(nil)
	// Insert in address order and merge with the neighbours.
	var prev *poolBlk
	cur := h.free
	for cur != nil && uintptr(unsafe.Pointer(cur)) < uintptr(unsafe.Pointer(b)) {
		prev, cur = cur, cur.next
	}
	b.next = cur
	if cur != nil && uintptr(unsafe.Pointer(b))+uintptr(b.size) == uintptr(unsafe.Pointer(cur)) {
		b.size += cur.size
		b.next = cur.next
	}
	if prev != nil {
		prev.next = b
		if uintptr(unsafe.Pointer(prev))+uintptr(prev.size) == uintptr(unsafe.Pointer(b)) {
			prev.size += b.size
			prev.next = b.next
		}
	} else {
		h.free = b
	}
	wifiIntRestore(nil, m)
}

var btPoolOps = [4]unsafe.Pointer{
	cfunc(poolCreate),
	cfunc(poolDestroy),
	cfunc(poolMalloc),
	cfunc(poolFree),
}

// With every optional BR/EDR feature off (Kconfig defaults), ESP-IDF's
// setup callback enables only coexistence (CONFIG_SW_COEXIST_ENABLE:
// bredr_ctrl_feat_coex_en, bredr.c bredr_ctrl_setup_callback).
func btBredrSetup() int32 {
	if coexOn == 0 {
		return 0
	}
	return bredrCtrlFeatCoexEn()
}

func btBredrExtDep() int32 {
	if r := bredrRegisterCryptoFuncs(unsafe.Pointer(&btBredrCrypto)); r != 0 {
		return r
	}
	return bredrRegisterBbFuncs(unsafe.Pointer(&btBredrBB))
}

// ------------------------------------------------------------------
// HCI: controller to host
// ------------------------------------------------------------------

// One H4 packet (type byte first) at a time into HostRX.
var (
	btRxBuf   [1 + 4 + 1024 + 16]byte
	btRxDrops uint32
)

func btDeliver(typ uint8, p *byte, n uint32) int32 {
	if 1+n > uint32(len(btRxBuf)) {
		btRxDrops++
		return -1
	}
	m := btEnterCritical()
	btRxBuf[0] = typ
	if n != 0 {
		copy(btRxBuf[1:1+n], unsafe.Slice(p, n))
	}
	r := btRx(&btRxBuf[0], 1+n)
	btExitCritical(m)
	if r != 0 {
		btRxDrops++
	}
	return r
}

// Packets of the BTDM-common path (most Command Complete/Status events,
// esp-radio btdm_hci_controller_tx).
func btBtdmTx(pkt *hciPkt) int32 {
	if pkt == nil {
		return -1
	}
	btDeliver(pkt.typ, pkt.data, uint32(pkt.length))
	rBtdmHciTransBufFree(pkt)
	return 0
}

// BLE events: event code, length, parameters.
func btLEEvt(ev *byte, arg unsafe.Pointer) int32 {
	if ev == nil {
		return -1
	}
	btDeliver(h4Evt, ev, 2+uint32(*(*byte)(unsafe.Add(unsafe.Pointer(ev), 1))))
	rBleHciTransBufFree(ev)
	return 0
}

// BLE ACL: an mbuf chain.
var btACLBuf [4 + 1024]byte

func btLEACL(om *mbuf, arg unsafe.Pointer) int32 {
	n := uint32(0)
	fits := true
	for m := om; m != nil; m = m.next {
		if n+uint32(m.len) > uint32(len(btACLBuf)) {
			fits = false
			break
		}
		copy(btACLBuf[n:n+uint32(m.len)], unsafe.Slice(m.data, m.len))
		n += uint32(m.len)
	}
	if fits {
		btDeliver(h4ACL, &btACLBuf[0], n)
	} else {
		btRxDrops++
	}
	rOsMbufFreeChain(om)
	return 0
}

// BR/EDR ACL, SCO and events (ESP-IDF hci_driver_standard.c: delivered,
// then tx_done and free).
func btBredrACL(pkt *hciPkt, arg unsafe.Pointer) int32 {
	btDeliver(h4ACL, pkt.data, uint32(pkt.length))
	bredrHciTransAclTxDone(pkt)
	bredrHciTransAclFree(pkt)
	return 0
}

func btBredrSync(pkt *hciPkt, arg unsafe.Pointer) int32 {
	btDeliver(h4Sync, pkt.data, uint32(pkt.length))
	bredrHciTransSyncTxDone(pkt)
	bredrHciTransSyncFree(pkt)
	return 0
}

func btBredrEvt(pkt *hciPkt, arg unsafe.Pointer) int32 {
	btDeliver(h4Evt, pkt.data, uint32(pkt.length))
	bredrHciTransEvtTxDone(pkt)
	bredrHciTransEvtFree(pkt)
	return 0
}

// ------------------------------------------------------------------
// HCI: host to controller
// ------------------------------------------------------------------

var (
	btStatus uint8 // 0 idle, 1 initialised, 2 enabled
	btMode   uint8
)

// btSend hands one H4 packet (type byte first) to the controller
// (ESP-IDF hci_driver_vhci_host_tx + hci_transport_controller_rx). It
// returns 0, or a negative error. Core 1, thread context.
func btSend(p *byte, n uint32) int32 {
	if btStatus != 2 {
		return -1
	}
	if n < 2 {
		return -2
	}
	b := unsafe.Slice(p, n)
	body := b[1:]
	ln := n - 1
	switch b[0] {
	case h4Cmd:
		pkt := rBtdmHciTransBufAlloc(h4Cmd, 0)
		if pkt == nil {
			return -3
		}
		copy(unsafe.Slice(pkt.data, ln), body)
		pkt.length = uint16(ln)
		pkt.typ = h4Cmd
		return rBtdmHciTransRx(pkt)
	case h4ACL:
		if n < 5 {
			return -2
		}
		hf := uint16(b[1]) | uint16(b[2])<<8
		conn := hf & 0x0fff
		bredr := (hf>>14)&3 == 1 || conn&0x0800 != 0
		if !bredr {
			if btMode&btModeBLE == 0 {
				return -4
			}
			om := rOsMsysGetPkthdr(uint16(ln), 4)
			if om == nil {
				return -3
			}
			if rOsMbufAppend(om, unsafe.Pointer(&body[0]), uint16(ln)) != 0 {
				rOsMbufFreeChain(om)
				return -3
			}
			return rBleHciTransHsAclTx(om)
		}
		if btMode&btModeClassic == 0 {
			return -4
		}
		pkt := rBtdmHciTransBufAlloc(h4ACL, conn)
		if pkt == nil {
			return -3
		}
		copy(unsafe.Slice(pkt.data, ln), body) // TODO: check against the buffer's size
		pkt.length = uint16(ln)
		return bredrHciTransAclRx(pkt)
	case h4Sync:
		if n < 4 || btMode&btModeClassic == 0 {
			return -4
		}
		conn := (uint16(b[1]) | uint16(b[2])<<8) & 0x0fff
		pkt := rBtdmHciTransBufAlloc(h4Sync, conn)
		if pkt == nil {
			return -3
		}
		copy(unsafe.Slice(pkt.data, ln), body)
		pkt.length = uint16(ln)
		return bredrHciTransSyncRx(pkt)
	}
	return -5
}

// ------------------------------------------------------------------
// Controller start-up
// ------------------------------------------------------------------

var btCfg btCfgAll

// The BLE low-power (RTC) clock: XTAL / 400 = 100 kHz (bt.go sets the
// divider: MODEM_LPCON lp_timer_conf). ESP-IDF's S31 porting still hard
// codes 32000; esp-radio found advertising busy-waits on cputime unless
// the real frequency is given.
const btLPClkHz = 100000

// Where btInit stopped: the blob's error there.
var btErr int32

func btConfig(mode, prio uint8) {
	c := &btCfg
	*c = btCfgAll{}
	le, br := mode&btModeBLE != 0, mode&btModeClassic != 0
	if le { // esp-radio create_ble_config, esp-wifi-sys sdkconfig values
		b := &c.ble
		b.configVersion = bleConfigVersion
		b.llResolvListSize = 4
		b.hciEvtHiBufCount = 30
		b.hciEvtLoBufCount = 8
		b.llSyncListCnt = 5
		b.llSyncCnt = 1
		b.llRspDupListCount = 20
		b.llAdvDupListCount = 20
		b.llTxPwrDbm = 9
		b.rtcFreq = btLPClkHz
		b.llSCA = 60
		b.llScanPhyNumber = 2
		b.llConnDefAuthPyldTmo = 3000
		b.llJitterUsecs = 16
		b.llSchedMaxAdvPduUsecs = 376
		b.llSchedDirectAdvMaxUsecs = 502
		b.llSchedAdvMaxUsecs = 852
		b.scanRspDataMaxLen = 1650
		b.llCfgNumHciCmdPkts = 1
		b.llCtrlProcTimeoutMs = 40000
		b.nimbleMaxConnections = 3
		b.whitelistSize = 12
		b.aclBufSize = 517
		b.aclBufCount = 10
		b.hciEvtBufSize = 257
		b.multiAdvInstances = 1
		b.extAdvMaxSize = 1650
		b.controllerTaskStackSize = 4096
		b.controllerTaskPrio = prio
		b.controllerRunCPU = 0
		b.ccaRSSIThresh = 256 - 50
		b.scanClassifyFilterEnable = 1
		b.mainXtalFreq = 40
		b.csa2Select = 1
		b.backoffRSSI = -100
		b.configMagic = bleConfigMagic
	}
	if br { // ESP-IDF Kconfig defaults (porting_btdm/controller/bredr/Kconfig.in)
		r := &c.bredr
		r.bredrVersion = bredrConfigVersion
		r.ccaRSSIThr = -20
		r.maxACLConn = classicLinks
		r.maxSyncConn = 0
		r.aclMinTxPwr = -13
		r.aclMaxTxPwr = 4
		r.pageTxPwr = 4
		r.pscanTxPwr = 4
		r.iscanTxPwr = 4
		r.staticACLUTxBufNb = classicTxBufs
		r.aclURxBufNb = 6
		r.bits = bredrLegacyAuthVsEvt // esco_ev3_2_supp 0: only with sync connections
		r.mempoolSize = 1024 * (uint32(r.maxACLConn) + 2)
		r.mempoolOps = unsafe.Pointer(&btPoolOps)
		r.bredrMagic = bredrConfigMagic
	}
	d := &c.btdm
	d.version = btdmConfigVersion
	d.taskStackSize = 4096
	d.taskPrio = prio
	d.taskRunCPU = 0
	d.hciCmdNum = 5
	if le {
		d.hciConnNum += 3
	}
	if br {
		d.hciConnNum += classicLinks
	}
	d.sleepEn = 0
	d.versionNum = 0
	d.bluetoothMode = mode
	d.magic = btdmConfigMagic
}

func btVersion() *byte { return rBtdmGetCompileVersion() }

// btInit is ESP-IDF's esp_bt_controller_init (bt.c) for mode (1 BLE, 2
// BR/EDR, 3 both), with esp-radio's S31 changes, with links Classic
// links and txBufs send buffers for them. The Go side did the clocks and
// the PHY first. It returns 0, or the step that failed (btErr holds the
// blob's code).
func btInit(mode, prio, links, txBufs uint8) int32 {
	le, br := mode&btModeBLE != 0, mode&btModeClassic != 0
	if btStatus != 0 || !(le || br) {
		return 99
	}
	btMode = mode
	classicLinks, classicTxBufs = links, txBufs
	btConfig(mode, prio)
	btLogS("BTDM version [", rBtdmGetCompileVersion())

	// Event queue depth: ESP-IDF's seed (3 + 100), what the BLE
	// controller says it needs (+10), BR/EDR's 4.
	var elem [5]uint16 // evt, evtq, co, sem, mutex
	depth := uint32(113)
	if le {
		rBleLlGetNplElementInfo(unsafe.Pointer(&btCfg), unsafe.Pointer(&elem))
		depth += uint32(elem[0])
	}
	if br {
		depth += 4
	}
	btEvQDepth = uint16(min(depth, 1024))

	// ESP-IDF btdm_coex_init, before the task (libcoexist's coex_init;
	// the adapter and coex_pre_init came first, initCoex).
	if r := coexInitBT(); r != 0 {
		btErr = r
		return 10
	}
	if r := rBtdmTaskInit(unsafe.Pointer(&btCfg.btdm)); r != 0 {
		btErr = r
		return 1
	}
	// btdm_lp_init (no sleep: no sleep callbacks).
	rBtdmHalRtcFreqSet(btLPClkHz)
	if r := rBtdmHciFcEnvInit(); r != 0 {
		btErr = r
		return 2
	}
	// esp-radio: the baseband and the PTI table before the stacks.
	btBbV2InitCmplx(1)
	coexPTIV2()
	coexPTITabPtr = uint32(uintptr(unsafe.Pointer(&coexPTITab)))

	if le { // ESP-IDF ble.c ble_stack_init
		btLogS("BLE controller [", bleControllerGetCompileVersion())
		if r := espRegisterExtFuncs(unsafe.Pointer(&btExtFuncs)); r != 0 {
			btErr = r
			return 3
		}
		btCfg.ble.rtcFreq = btLPClkHz
		if r := espBleRegisterBbFuncs(); r != 0 {
			btErr = r
			return 4
		}
		if r := rBleControllerInit(unsafe.Pointer(&btCfg.ble)); r != 0 {
			btErr = r
			return 5
		}
		rEspBleChangeRtcFreq(btLPClkHz)
		if r := rEspBleMsysInit(256, 320, 12, 24, 1); r != 0 {
			btErr = r
			return 6
		}
		var mac, rev [6]byte
		btReadEfuseMAC(&mac[0])
		for i := range 6 {
			rev[i] = mac[5-i]
		}
		rEspBleLlSetPublicAddr(&rev[0])
		if r := rBaseStackInitEnv(); r != 0 {
			btErr = r
			return 7
		}
		if r := rConnStackInitEnv(); r != 0 {
			btErr = r
			return 8
		}
	}
	if br { // ESP-IDF bredr.c esp_bredr_controller_init
		btLogS("BR/EDR controller [", coOrcaGetGitVersionStr())
		bredrRegisterSetupCallback(cfunc(btBredrSetup))
		bredrRegisterExtDepCallback(cfunc(btBredrExtDep))
		if r := bredrControllerInit(unsafe.Pointer(&btCfg.bredr)); r != 0 {
			btErr = r
			return 9
		}
		rOrcaLogSetPrintf(cfunc(btBredrPrintf))
	}
	// ESP-IDF hci_transport_init (VHCI).
	if le {
		rBleHciTransCfgHs(cfunc(btLEEvt), nil, cfunc(btLEACL), nil)
	}
	if br {
		bredrHciTransRegisterTx(cfunc(btBredrACL), cfunc(btBredrSync), cfunc(btBredrEvt))
	}
	// Returns the previous callback, not an error (esp-radio).
	rBtdmHciTransRegisterTx(cfunc(btBtdmTx), false)
	btStatus = 1
	return 0
}

// btEnable is esp_bt_controller_enable: 0, or the step that failed.
func btEnable() int32 {
	le, br := btMode&btModeBLE != 0, btMode&btModeClassic != 0
	if btStatus != 1 {
		return 99
	}
	// btdm_lp_reset(true): the PHY (Go did it) and esp_btbb_enable.
	btBbV2InitCmplx(1)
	// ESP-IDF btdm_coex_enable, after btdm_lp_reset(true), before the
	// stacks (esp-radio: coex_enable before esp_bt_controller_enable).
	// libcoexist counts enables: with Wi-Fi already enabled this one
	// starts the scheme.
	if r := coexEnableBT(); r != 0 {
		btErr = r
		return 23
	}
	if le {
		if br {
			rSchedTxnBredrIsEnabled(true) // BT_CTRL_MULTI_LINK_ENABLED
		}
		if r := rBaseStackEnable(); r != 0 {
			btErr = r
			return 20
		}
		// A two-byte "c.jr ra" in this blob: its return value is junk
		// (esp-radio).
		rConnStackEnable()
	}
	if r := rBtdmHciFcEnable(); r != 0 {
		btErr = r
		return 21
	}
	if r := rBtdmTaskEnable(); r != 0 {
		btErr = r
		return 22
	}
	btStatus = 2
	return 0
}
