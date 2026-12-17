// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

package flash

import "testing"

func TestSFDPSize(t *testing.T) {
	hdr := [2]uint32{0x50444653, 0xFF010106}
	param := [2]uint32{0x10010600, 0xFF000030} // BFPT v1.6, 16 words at 0x30
	for _, c := range []struct {
		density uint32
		want    uint32
	}{
		{0x07FFFFFF, 16 << 20},      // 128 Mbit, as bits less one (GD25Q128)
		{0x0FFFFFFF, 32 << 20},      // 256 Mbit (GD25Q256)
		{0x80000000 | 28, 32 << 20}, // 2^28 bits, the form for 4 Gbit and up
		{0x0001FFFF, 0},             // 16 KB: too small
		{0x80000000 | 40, 0},        // too big
		{0x0BFFFFFF, 0},             // not a power of two
	} {
		if got := sfdpSize(hdr, param, c.density); got != c.want {
			t.Errorf("density %#x: %d, want %d", c.density, got, c.want)
		}
	}
	if got := sfdpSize([2]uint32{0xFFFFFFFF, 0xFFFFFFFF}, param, 0x0FFFFFFF); got != 0 {
		t.Errorf("no SFDP signature: %d, want 0", got)
	}
	if got := sfdpSize(hdr, [2]uint32{0x09010684, 0xFF000030}, 0x0FFFFFFF); got != 0 {
		t.Errorf("not the BFPT: %d, want 0", got)
	}
}

func TestJEDECSize(t *testing.T) {
	for _, c := range []struct {
		id   uint32
		want uint32
	}{
		{0x1840C8, 16 << 20}, // GigaDevice GD25Q128
		{0x1940C8, 32 << 20}, // GigaDevice GD25Q256
		{0x1940EF, 32 << 20}, // Winbond W25Q256
		{0x3925C2, 32 << 20}, // Macronix MX25U25645G
		{0xFFFFFF, 0},
		{0, 0},
		{0x0B40C8, 0}, // 2 KB: not a size code
	} {
		if got := jedecSize(c.id); got != c.want {
			t.Errorf("ID %#06x: %d, want %d", c.id, got, c.want)
		}
	}
}

func TestParseMB(t *testing.T) {
	for s, want := range map[string]uint32{"": 0, "16": 16 << 20, "32": 32 << 20, "0": 0, "x": 0, "512": 0} {
		if got := parseMB(s); got != want {
			t.Errorf("%q: %d, want %d", s, got, want)
		}
	}
}
