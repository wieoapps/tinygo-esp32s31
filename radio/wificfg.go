// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

package radio

// The Wi-Fi blob's layout of wifi_init_config_t, found in its own code.
// The blobs of ESP-IDF v6.1-255-g4dbfecac7e3 (tools/fetchblobs.sh) have
// the magic at 0x98; newer ones added wifi_task_stack_size there and
// moved the magic to 0x9c. Both structs are 160 bytes. With the wrong
// layout the blob prints "invalid magic number" and Wi-Fi doesn't start.
//
// wifi_menuconfig_init, which esp_wifi_init_internal calls, checks the
// magic first thing: it loads the word (lw rd, OFFSET(rs)) and compares
// it with WIFI_INIT_CONFIG_MAGIC, built with lui rd, 0x1f2f4 and an
// addi. magicOffset finds that load's offset in its code. This file has
// no hardware in it, so the host tests can check it on the blobs.

const (
	wifiInitConfigMagic = 0x1F2F3F4F
	magicOffsetPinned   = 0x98 // no wifi_task_stack_size
	magicOffsetStack    = 0x9c // wifi_task_stack_size at 0x98

	// The lui's immediate: the magic's upper 20 bits, plus one because
	// the addi after it adds a negative 0x3f4f-0x4000.
	magicHi = wifiInitConfigMagic>>12 + 1
)

// magicOffset returns the offset of the load whose value is compared
// with the init config's magic in code (RISC-V, with compressed
// instructions: halfwords), or 0 if it isn't there.
func magicOffset(code []uint16) uint32 {
	lw := int32(-1)
	for i := 0; i+1 < len(code); {
		if code[i]&3 != 3 { // compressed: 2 bytes
			i++
			continue
		}
		w := uint32(code[i]) | uint32(code[i+1])<<16
		i += 2
		switch {
		case w&0x707F == 0x2003: // lw
			lw = int32(w) >> 20
		case w&0x7F == 0x37 && w>>12 == magicHi: // lui of the magic
			if lw > 0 {
				return uint32(lw)
			}
			return 0
		}
	}
	return 0
}

// wifiCfgLayout picks the magic's offset: the build setting cfgFlag
// ("new" or "old", from S31_CFLAGS=-DS31_NEW_CFG or -DS31_OLD_CFG),
// else the one found in the blob's code (found), else the pinned
// blobs'. It says which.
func wifiCfgLayout(cfgFlag string, found uint32) (off uint32, how string) {
	switch cfgFlag {
	case "new":
		return magicOffsetStack, "build setting"
	case "old":
		return magicOffsetPinned, "build setting"
	}
	if found == magicOffsetPinned || found == magicOffsetStack {
		return found, "blob"
	}
	return magicOffsetPinned, "default"
}
