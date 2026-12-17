#!/bin/sh
# Copyright (c) 2026, Wieo AB
# SPDX-License-Identifier: BSD-3-Clause
#
# Builds a program for the ESP32-S31 with TinyGo 0.45, to an ELF and to a
# flashable image.
#
#   ./build.sh [package] [out-prefix]
#   ./build.sh examples/hello out/hello   # -> out/hello.elf, out/hello.bin
#
# Flash out/hello.bin at 0x2000 (where the S31's ROM looks for the
# 2nd-stage bootloader: the program is loaded in its place), e.g.
#   esptool --chip esp32s31 --port PORT write-flash 0x2000 out/hello.bin
#
# TinyGo has no ESP32-S31 support yet. Rather than patch the installed
# TinyGo, this assembles an overlay TINYGOROOT under $S31_OUT/tinygoroot:
# symlinks to the installed TinyGo, plus the files from target/ and
# overlay/ (runtime, machine, the SVD-generated device/esp/esp32s31.go,
# and a float-aware RISC-V task switch).
#
# Programs that use the radio (Wi-Fi, Bluetooth) are built with
# tools/radiobuild.sh, which calls this script.
#
# Environment:
#   S31_OUT    where the overlay root and outputs go (default: ./out)
#   S31_EXT    where tools/fetchblobs.sh put the sources the device file
#              is generated from (default: ./ext)
#   TINYGO     the tinygo binary (default: tinygo on PATH)
#   TARGET     another target from target/ (esp32s31-xip: code in flash;
#              qemu-hardfloat: tests on QEMU); only the esp32s31 targets
#              get an image
#   S31_STACK  goroutine stack size, e.g. 16KB (the default is 8 KB)
#   S31_EXTRA_TARGETS  a directory whose files are also linked into the
#              overlay's targets/ (used by tools/radiobuild.sh)
#   S31_FLASH_MB  the flash chip's size in MB for the image header
#              (default 16, which works on bigger chips too); set, it
#              also overrides the size package flash reads from the chip
#   S31_LDFLAGS  TinyGo -ldflags, e.g. -X settings
#   S31_EXTRA  more tinygo build flags
#   BUILD_LOCK  a directory used as a lock, so builds sharing a machine
#              run one at a time (off when empty)
#   UNPATCHED_TASK=1  use TinyGo's own RISC-V task switch (to show
#              tests/fpuswitch failing without overlay/src/internal/task)
set -e
here=$(cd "$(dirname "$0")" && pwd)
pkg=${1:-examples/hello}
out=${2:-$here/out/$(basename "$pkg")}
case "$out" in /*) ;; *) out=$(pwd)/$out ;; esac
S31_OUT=${S31_OUT:-$here/out}
TINYGO=${TINYGO:-tinygo}

# The installed TinyGo's own root (not an overlay a caller may have set).
base=$(env -u TINYGOROOT "$TINYGO" env TINYGOROOT)
ver=$("$TINYGO" version | awk '{print $3}')
case "$ver" in
0.45.*) ;;
0.44.* | 0.4[0-3].* | 0.[0-3]*.*)
	echo "build.sh: needs TinyGo 0.45, this is $ver" >&2
	exit 1 ;;
*) echo "build.sh: made for TinyGo 0.45, this is $ver: check overlay/ against it" >&2 ;;
esac

# Homebrew's tinygo is a wrapper script that pins TINYGOROOT to its own
# root: run the real binary behind it, so ours is used.
tgbin=$TINYGO
[ -x "$base/libexec/tinygo" ] && tgbin=$base/libexec/tinygo

ovl=$S31_OUT/tinygoroot
rm -rf "$ovl"
mkdir -p "$ovl"

# link_dir SRC DST: DST gets a symlink to every entry of SRC.
link_dir() {
	mkdir -p "$2"
	for e in "$1"/*; do
		ln -s "$e" "$2/$(basename "$e")"
	done
}

# Top level and targets/: symlinks. src/: real directories with symlinked
# files, because TinyGo's GOROOT merge treats a symlinked directory as a
# file.
for e in "$base"/*; do
	n=$(basename "$e")
	[ "$n" = src ] || [ "$n" = targets ] || ln -s "$e" "$ovl/$n"
done
link_dir "$base/targets" "$ovl/targets"
for f in "$here"/target/* ${S31_EXTRA_TARGETS:+"$S31_EXTRA_TARGETS"/*}; do
	ln -s "$f" "$ovl/targets/$(basename "$f")"
done
(cd "$base/src" && find . -type d) | while read -r d; do
	mkdir -p "$ovl/src/$d"
done
(cd "$base/src" && find . ! -type d) | while read -r f; do
	ln -s "$base/src/$f" "$ovl/src/$f"
done
# The register package is generated, not kept in git (12 MB): made from
# the S31's SVD on first use (tools/gendevice.sh, from the sources
# tools/fetchblobs.sh fetched into S31_EXT).
dev=$here/overlay/src/device/esp/esp32s31.go
if [ ! -s "$dev" ]; then
	ext=${S31_EXT:-$here/ext}
	mkdir -p "$(dirname "$dev")"
	"$here/tools/gendevice.sh" "$ext/tinygo" "$ext/esp-pacs"
fi
# Ours: added, or replacing TinyGo's file of the same name.
(cd "$here/overlay/src" && find . -type f) | while read -r f; do
	case "$f" in ./internal/task/*) [ -n "$UNPATCHED_TASK" ] && continue ;; esac
	ln -sf "$here/overlay/src/$f" "$ovl/src/$f"
done

mkdir -p "$(dirname "$out")"
flashmb=${S31_FLASH_MB:-16}
# Package flash reads the chip's size itself; S31_FLASH_MB overrides it.
[ -n "$S31_FLASH_MB" ] && S31_LDFLAGS="$S31_LDFLAGS -X github.com/wieoapps/tinygo-esp32s31/flash.sizeMB=$S31_FLASH_MB"
build() {
	cd "$here/$pkg"
	TINYGOROOT=$ovl nice -n 19 "$tgbin" build -target="${TARGET:-esp32s31}" -scheduler=tasks \
		-opt=z ${S31_STACK:+-stack-size=$S31_STACK} $S31_EXTRA -ldflags="$S31_LDFLAGS" -o "$out.elf" .
	cd "$here"
	case "${TARGET:-esp32s31}" in esp32s31 | esp32s31-xip | */esp32s31-radio.json) ;; *) return 0 ;; esac
	nice -n 19 go run ./tools/mkimage -flash-mb "$flashmb" "$out.elf" "$out.bin"
}
if [ -n "$BUILD_LOCK" ]; then
	until mkdir "$BUILD_LOCK" 2>/dev/null; do sleep 20; done
	trap 'rmdir "$BUILD_LOCK"' EXIT INT TERM
fi
build
echo "built $out.elf"; [ -f "$out.bin" ] && echo "built $out.bin"; true
