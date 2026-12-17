#!/bin/sh
# Copyright (c) 2026, Wieo AB
# SPDX-License-Identifier: BSD-3-Clause
#
# Fetches what the build needs from other projects, at pinned commits,
# into DIR (default: ./ext; one directory per repository, sparse git
# checkouts):
#
#   - Espressif's ESP32-S31 radio blobs: Wi-Fi, PHY, coexistence and the
#     Bluetooth controller (Apache-2.0, Object form), the generation of
#     ESP-IDF v6.1-255-g4dbfecac7e3 (its submodule commits);
#   - libwpa_supplicant.a, ESP-IDF's WPA supplicant as esp-wifi-sys
#     builds it for that same ESP-IDF (no Espressif blob repo has it);
#   - the mask ROM's symbol scripts (esp-hal's esp-rom-sys);
#   - from ESP-IDF: the Wi-Fi headers and regulatory tables, and
#     tinycrypt, only for the host tests that compare their Go ports
#     (radio/regulatory.go, radio/tinycrypt) with the C;
#   - the S31's SVD (esp-pacs) and TinyGo's gen-device-svd, from which
#     tools/gendevice.sh makes the device/esp package.
#
# Nothing here is run, and nothing is copied into this repository: the
# blobs ship only inside the firmware you build, with their LICENSE and
# NOTICE (see NOTICE).
#
#   tools/fetchblobs.sh [DIR]
set -e
here=$(cd "$(dirname "$0")/.." && pwd)
dir=${1:-$here/ext}
mkdir -p "$dir"

# fetch NAME URL COMMIT PATH...: a sparse checkout of PATHs at COMMIT.
fetch() {
	name=$1 url=$2 commit=$3
	shift 3
	if [ -d "$dir/$name/.git" ] && [ "$(git -C "$dir/$name" rev-parse HEAD)" = "$commit" ]; then
		return
	fi
	echo "fetching $name"
	rm -rf "$dir/$name"
	git init -q "$dir/$name"
	git -C "$dir/$name" remote add origin "$url"
	git -C "$dir/$name" sparse-checkout set --no-cone "$@"
	git -C "$dir/$name" fetch -q --depth 1 --filter=blob:none origin "$commit"
	git -C "$dir/$name" checkout -q FETCH_HEAD
}

# The blobs: the submodule commits of ESP-IDF 4dbfecac7e3.
fetch esp32-wifi-lib https://github.com/espressif/esp32-wifi-lib.git \
	7cd4d7b2b4acc38aead43b029ac9409c3eba9c54 '/esp32s31/' /LICENSE /README.rst
fetch esp-phy-lib https://github.com/espressif/esp-phy-lib.git \
	5695f4f38108658bc4a33e4712c1ebcb34911434 '/esp32s31/' /LICENSE /README.rst
fetch esp-coex-lib https://github.com/espressif/esp-coex-lib.git \
	ddc56fa524a38df3098d2f36475fbe3eefe9b4f4 '/esp32s31/' /LICENSE /README.md
fetch esp32s31-bt-lib https://github.com/espressif/esp32s31-bt-lib.git \
	7f20740dd66ee774ffce5db0b55507892551aa31 '/*.a' /NOTICE /README.md
# Its LICENSE (Apache-2.0) came in a later commit, 453db47b07.
fetch esp32s31-bt-lib-license https://github.com/espressif/esp32s31-bt-lib.git \
	453db47b073a285894afca1e804f3863efa348fc /LICENSE
fetch esp-wifi-sys https://github.com/esp-rs/esp-wifi-sys.git \
	5afc3a38cc1abcd463e3b5140f0ac742de44053f \
	/esp-wifi-sys-esp32s31/libs/libwpa_supplicant.a /LICENSE-APACHE /LICENSE-MIT
# ROM symbol scripts.
fetch esp-hal https://github.com/esp-rs/esp-hal.git \
	ec80be45f2e8273510b4c338e02d4c2c867e57a2 '/esp-rom-sys/ld/esp32s31/' /LICENSE-APACHE /LICENSE-MIT
# ESP-IDF sources, for the host tests that compare the Go ports with them.
fetch esp-idf https://github.com/espressif/esp-idf.git \
	ad20ded62a2d67a26e501fdc1905f43ba7ad6c81 '/components/esp_wifi/include/' \
	'/components/esp_wifi/regulatory/' /LICENSE
fetch esp-idf-4dbfeca https://github.com/espressif/esp-idf.git \
	4dbfecac7e3b196d3f6826b3db2fdd5a23708e0d '/components/bt/common/tinycrypt/' /LICENSE
# The device file's sources.
fetch esp-pacs https://github.com/esp-rs/esp-pacs.git \
	b7cbd086c0c5249a07c50cf20dbf50d88653f0b9 '/esp32s31/svd/' /LICENSE-APACHE /LICENSE-MIT
fetch tinygo https://github.com/tinygo-org/tinygo.git \
	7674ae7b1550bb85c377c5d2981847c495c431e8 '/tools/gen-device-svd/' /go.mod /go.sum /LICENSE
echo "fetched into $dir"
