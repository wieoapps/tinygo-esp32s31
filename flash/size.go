// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

package flash

// The flash chip's size from what it says of itself (no hardware here,
// so the host tests can check it).

// parseMB is sizeMB in bytes, or 0 if it isn't a size from 1 to 256 MB.
func parseMB(s string) uint32 {
	n := uint32(0)
	if s == "" {
		return 0
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0
		}
		n = n*10 + uint32(s[i]-'0')
	}
	if n == 0 || n > 256 {
		return 0
	}
	return n << 20
}

// sfdpSize is the flash's size from its SFDP header (hdr: the first 8
// bytes, "SFDP" first), its first parameter header (param: the Basic
// Flash Parameter Table's) and the table's second word (density, JESD216:
// bit 31 clear, the size in bits less one; set, log2 of the size in
// bits). 0 if they aren't valid or the size is out of 1 MB to 256 MB.
func sfdpSize(hdr [2]uint32, param [2]uint32, density uint32) uint32 {
	if hdr[0] != 0x50444653 || param[0]&0xFF != 0 || param[1]>>24 != 0xFF || (param[0]>>24)&0xFF < 9 {
		return 0
	}
	var bytes uint64
	if density&(1<<31) == 0 {
		bytes = (uint64(density) + 1) / 8
	} else {
		e := density &^ (1 << 31)
		if e < 23 || e > 31 {
			return 0
		}
		bytes = 1 << (e - 3)
	}
	if bytes < 1<<20 || bytes > 256<<20 || bytes&(bytes-1) != 0 {
		return 0
	}
	return uint32(bytes)
}

// jedecSize is the flash's size from its JEDEC ID (the reply to 0x9F:
// manufacturer, type, capacity, in the low three bytes): the capacity
// byte is log2 of the size for most makers (0x18 16 MB, 0x19 32 MB), with
// 0x20 added for the larger chips of some (0x39 32 MB). 0 if it doesn't
// say.
func jedecSize(id uint32) uint32 {
	mfr, c := id&0xFF, (id>>16)&0xFF
	if mfr == 0 || mfr == 0xFF {
		return 0
	}
	if c >= 0x34 && c <= 0x3C {
		c -= 0x20
	}
	if c < 0x14 || c > 0x1C {
		return 0
	}
	return 1 << c
}
