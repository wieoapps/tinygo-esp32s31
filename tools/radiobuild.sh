#!/bin/sh
# Copyright (c) 2026, Wieo AB
# SPDX-License-Identifier: BSD-3-Clause
#
# Builds a program with Espressif's radio blobs (Wi-Fi, PHY, coexistence,
# and the Bluetooth controller), code from flash (target/esp32s31-radio.ld).
#
#   tools/radiobuild.sh PACKAGE OUT   -> OUT.elf, OUT.bin + OUT.xip.bin
#
# Flash OUT.bin at 0x2000 and OUT.xip.bin at 0x20000.
#
# Environment:
#   S31_BLOBS   where tools/fetchblobs.sh put the blobs and ESP-IDF files
#               (default: ./ext; fetched there when missing)
#   S31_ROM     the ROM's linker scripts (default: esp-hal's esp-rom-sys
#               in S31_BLOBS)
#   S31_BT=0    leave the Bluetooth controller out (and set the build tag
#               s31nobt, for programs with Bluetooth parts of their own)
#   S31_CFLAGS  -DS31_NEW_CFG, -DS31_OLD_CFG (and the deprecated
#               -DS31_BR_ACL=n, -DS31_BR_TXBUF=n): overrides, mapped to Go
#               below (nothing is compiled as C)
#   S31_TAGS    more build tags ("a b")
#   RADIO_WRAP  "f g": link with --wrap=f --wrap=g and the build tag
#               phywrap (a program's own wrappers, for tracing the blobs)
# and those of build.sh (S31_STACK, S31_LDFLAGS, BUILD_LOCK, ...).
#
# Programs that don't call radio.StartBT lose the Bluetooth controller to
# --gc-sections.
set -e
here=$(cd "$(dirname "$0")/.." && pwd)
blobs=${S31_BLOBS:-$here/ext}
[ -d "$blobs/esp32-wifi-lib" ] || "$here/tools/fetchblobs.sh" "$blobs"
S31_OUT=${S31_OUT:-$here/out}
gen=$S31_OUT/radio
mkdir -p "$gen"

# first PATH...: the first of PATHs that exists (else the first).
first() {
	for p in "$@"; do
		[ -e "$p" ] && { echo "$p"; return; }
	done
	echo "$1"
}

rom=${S31_ROM:-$blobs/esp-hal/esp-rom-sys/ld/esp32s31/rom}
{
	echo "INCLUDE \"$here/target/esp32s31-radio.ld\""
	for f in rom rom.api rom.pp rom.net80211 rom.phy rom.coexist; do
		echo "INCLUDE \"$rom/esp32s31.$f.ld\""
	done
	# The ROM's memcpy and friends, as esp-hal links them: the blobs copy
	# keys into the MAC's key memory with memcpy, which needs whole-word
	# writes; the C library's byte copies left the keys zero.
	sed -n '/^mem[a-z]* *=/p; /^str[a-z]* *=/p' "$rom/additional.ld"
	for s in g_espnow_user_oui g_mt phy_param; do
		echo "PROVIDE($s = radio_zero_data);"
	done
	# The BT blob re-initialises "its" .data/.bss between these (ESP-IDF's
	# linker fragments give it its own region): empty ranges, ours are
	# initialised as any other.
	for s in _bss_start_btdm _bss_end_btdm _data_start_btdm _data_end_btdm _data_start_btdm_rom; do
		echo "PROVIDE($s = radio_zero_data);"
	done
	for d in INIT RESP; do for b in 20_20D 20_20U 20_40D 20_40U 40_40D 40_40U; do
		echo "PROVIDE(est_PHY_${d}_FTM_COMP_${b}_MHZ = radio_zero_data);"
		echo "PROVIDE(est_PHY_${d}_FTM_COMP_${b}_MHZ_DIS = radio_zero_data);"
	done; done
} >"$gen/radio.ld"
libs=
for a in esp32-wifi-lib/esp32s31/libnet80211.a esp32-wifi-lib/esp32s31/libpp.a \
	esp32-wifi-lib/esp32s31/libcore.a esp32-wifi-lib/esp32s31/libmesh.a esp-phy-lib/esp32s31/libphy.a \
	esp-coex-lib/esp32s31/libcoexist.a; do
	libs="$libs\"$blobs/$a\", "
done
# ESP-IDF's WPA supplicant: the driver needs its callbacks even to scan.
wpa=$(first "$blobs/esp-wifi-sys/esp-wifi-sys-esp32s31/libs/libwpa_supplicant.a" \
	"$blobs/wpa_supplicant/esp32s31/libwpa_supplicant.a")
[ -f "$wpa" ] || { echo "radiobuild.sh: no libwpa_supplicant.a in $blobs" >&2; exit 1; }
libs="$libs\"$wpa\", "
# Bluetooth: the controller blobs, plus the baseband library from
# esp-phy-lib.
bt=$(first "$blobs/esp32s31-bt-lib/libble_app.a" "$blobs/esp32s31-bt-lib/esp32s31/libble_app.a")
bt=$(dirname "$bt")
btbb=$(first "$blobs/esp-phy-lib/esp32s31/libbtbb.a" "$bt/libbtbb.a")
if [ "${S31_BT:-1}" != 0 ] && [ -f "$bt/libble_app.a" ]; then
	for a in "$bt/libble_app.a" "$bt/libbredr_app.a" "$bt/libbtdm_common.a" "$btbb"; do
		libs="$libs\"$a\", "
	done
fi
wraps= tags=
for w in $RADIO_WRAP; do wraps="$wraps\"--wrap=$w\", "; done
tl=
[ -n "$RADIO_WRAP" ] && tl='"phywrap"'
# noslog: compiles lneto's logging out (its arguments are made even with
# logging off).
# -DS31_BR_ACL=n -DS31_BR_TXBUF=n: Classic links and send buffers, the
# defaults for radio.StartBT; deprecated: set radio.BTConfig's
# ClassicLinks and ClassicTxBuffers in the program instead.
for f in $S31_CFLAGS; do
	case "$f" in
	-DS31_BR_ACL=*) S31_LDFLAGS="$S31_LDFLAGS -X github.com/wieoapps/tinygo-esp32s31/radio.brACLFlag=${f#-DS31_BR_ACL=}" ;;
	-DS31_BR_TXBUF=*) S31_LDFLAGS="$S31_LDFLAGS -X github.com/wieoapps/tinygo-esp32s31/radio.brTxBufFlag=${f#-DS31_BR_TXBUF=}" ;;
	esac
done
# -DS31_NEW_CFG, -DS31_OLD_CFG: the Wi-Fi init config's layout, with or
# without wifi_task_stack_size. Not needed: radio/wificfg.go finds it in
# the blob's code. They override that (radio.wifiCfgFlag).
case " $S31_CFLAGS " in
*" -DS31_NEW_CFG "*) S31_LDFLAGS="$S31_LDFLAGS -X github.com/wieoapps/tinygo-esp32s31/radio.wifiCfgFlag=new" ;;
*" -DS31_OLD_CFG "*) S31_LDFLAGS="$S31_LDFLAGS -X github.com/wieoapps/tinygo-esp32s31/radio.wifiCfgFlag=old" ;;
esac
export S31_LDFLAGS
[ "${S31_BT:-1}" = 0 ] && S31_TAGS="$S31_TAGS s31nobt"
for t in noslog $S31_TAGS; do tl="${tl:+$tl, }\"$t\""; done
[ -n "$tl" ] && tags="	\"build-tags\": [$tl],"
# No C: the OS adapters are Go (radio/wifitab.go, radio/btosi.go,
# flash/rom.go), and so are the regulatory tables (radio/regulatory.go)
# and the pairing crypto (radio/tinycrypt). Only Espressif's blobs are
# linked.
cat >"$gen/esp32s31-radio.json" <<JSON
{
	"inherits": ["esp32s31"],
	"linkerscript": "$gen/radio.ld",
$tags
	"ldflags": [$libs$wraps"--wrap=malloc", "--wrap=calloc", "--wrap=realloc", "--wrap=free", "--no-warn-mismatch"]
}
JSON
S31_OUT=$S31_OUT TARGET=$gen/esp32s31-radio.json "$here/build.sh" "$1" "$2"
