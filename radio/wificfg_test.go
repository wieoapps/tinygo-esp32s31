// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

package radio

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// halfwords splits RISC-V code, given as 32-bit and 16-bit instructions,
// into halfwords.
func halfwords(insns ...uint32) []uint16 {
	var h []uint16
	for _, w := range insns {
		h = append(h, uint16(w))
		if w&3 == 3 {
			h = append(h, uint16(w>>16))
		}
	}
	return h
}

func TestMagicOffset(t *testing.T) {
	lui := uint32(0x1f2f46b7) // lui a3, 0x1f2f4
	for _, c := range []struct {
		name string
		code []uint16
		want uint32
	}{
		// wifi_menuconfig_init of the pinned blobs and of newer ones:
		// lw a4, 0x98(s0) / lw a4, 0x9c(s0), then the magic.
		{"pinned", halfwords(0x1141, 0xc426, 0x00000437, 0x09842703, lui, 0xf4f68693), 0x98},
		{"newer", halfwords(0x1141, 0xc426, 0x09c42703, lui, 0xf4f68693), 0x9c},
		{"no load", halfwords(0x1141, lui), 0},
		{"no magic", halfwords(0x09842703, 0x00000437), 0},
		{"other lui", halfwords(0x09842703, 0x123456b7), 0},
	} {
		if got := magicOffset(c.code); got != c.want {
			t.Errorf("%s: %#x, want %#x", c.name, got, c.want)
		}
	}
}

func TestWifiCfgLayout(t *testing.T) {
	for _, c := range []struct {
		flag  string
		found uint32
		off   uint32
		how   string
	}{
		{"", 0x98, 0x98, "blob"},
		{"", 0x9c, 0x9c, "blob"},
		{"", 0, 0x98, "default"},
		{"", 0x40, 0x98, "default"},
		{"new", 0x98, 0x9c, "build setting"},
		{"old", 0x9c, 0x98, "build setting"},
	} {
		off, how := wifiCfgLayout(c.flag, c.found)
		if off != c.off || how != c.how {
			t.Errorf("%q, %#x: %#x %s, want %#x %s", c.flag, c.found, off, how, c.off, c.how)
		}
	}
}

// TestMagicOffsetInBlobs finds the magic's offset in the fetched Wi-Fi
// blob (S31_BLOBS, default ../ext: 0x98 for the pinned one), and in
// the libnet80211.a files WIFI_LIBS lists ("path=0x9c ...").
func TestMagicOffsetInBlobs(t *testing.T) {
	blobs := os.Getenv("S31_BLOBS")
	if blobs == "" {
		blobs = "../ext"
	}
	libs := map[string]uint32{filepath.Join(blobs, "esp32-wifi-lib/esp32s31/libnet80211.a"): 0x98}
	for _, f := range strings.Fields(os.Getenv("WIFI_LIBS")) {
		p, o, _ := strings.Cut(f, "=")
		want, err := strconv.ParseUint(o, 0, 32)
		if err != nil {
			t.Fatalf("WIFI_LIBS %q: %v", f, err)
		}
		libs[p] = uint32(want)
	}
	for p, want := range libs {
		code, err := arSymbolCode(p, "wifi_menuconfig_init", 128)
		if os.IsNotExist(err) {
			t.Log("no", p)
			continue
		}
		if err != nil {
			t.Fatal(p, err)
		}
		if got := magicOffset(code); got != want {
			t.Errorf("%s: %#x, want %#x", p, got, want)
		} else {
			t.Logf("%s: magic at %#x", p, got)
		}
	}
}

// arSymbolCode returns n bytes of code at sym in a GNU ar archive of
// RISC-V objects, as halfwords.
func arSymbolCode(path, sym string, n int) ([]uint16, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if !bytes.HasPrefix(b, []byte("!<arch>\n")) {
		return nil, os.ErrInvalid
	}
	for off := 8; off+60 <= len(b); {
		size, err := strconv.Atoi(strings.TrimSpace(string(b[off+48 : off+58])))
		if err != nil {
			return nil, err
		}
		body := b[off+60 : off+60+size]
		off += 60 + size + size&1
		if !bytes.HasPrefix(body, []byte("\x7fELF")) {
			continue
		}
		f, err := elf.NewFile(bytes.NewReader(body))
		if err != nil {
			continue
		}
		syms, _ := f.Symbols()
		for _, s := range syms {
			if s.Name != sym || s.Section == elf.SHN_UNDEF || int(s.Section) >= len(f.Sections) {
				continue
			}
			data, err := f.Sections[s.Section].Data()
			if err != nil {
				return nil, err
			}
			data = data[s.Value:]
			if len(data) > n {
				data = data[:n]
			}
			h := make([]uint16, len(data)/2)
			for i := range h {
				h[i] = binary.LittleEndian.Uint16(data[2*i:])
			}
			return h, nil
		}
	}
	return nil, os.ErrNotExist
}
