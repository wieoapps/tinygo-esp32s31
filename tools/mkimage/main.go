// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

// Command mkimage turns an ESP32-S31 ELF into the image the chip's mask
// ROM loads (the format esptool's elf2image writes for a bootloader), and
// checks such images.
//
//	mkimage [-flash-mb N] in.elf out.bin
//	                           write the image; the header gives the
//	                           flash size as N MB (default 16)
//	mkimage -check out.bin [in.elf]
//	                           parse an image, verify checksum and hash,
//	                           and (given the ELF) that every segment holds
//	                           exactly the ELF's bytes at the ELF's address
//
// The image goes at flash offset 0x2000, where the S31's ROM looks for the
// 2nd-stage bootloader (esptool targets/esp32s31.py,
// BOOTLOADER_FLASH_OFFSET): our program takes the bootloader's place, as
// TinyGo's own ESP32 targets do. The image holds only RAM segments, which
// the ROM copies into SRAM before jumping to the entry point; code linked
// for flash (esp32s31-xip.ld, esp32s31-radio.ld) goes to a second file,
// out.xip.bin, flashed at its own offset (0x10000 or 0x20000).
//
// Format (ESP-IDF components/bootloader_support/include/esp_app_format.h,
// esptool bin_image.py):
//
//	24-byte header: magic 0xE9, segment count, SPI mode, SPI speed/size,
//	  entry point, WP pin, SPI pin drive[3], chip ID (u16, 0x0020 for the
//	  ESP32-S31), min_chip_rev (u8), min/max_chip_rev_full (u16 each),
//	  reserved[4], hash_appended
//	segments: load address (u32), length (u32), data (length, 4-aligned)
//	padding to 16 bytes minus one, then the XOR checksum (seed 0xEF) of all
//	  segment data
//	SHA-256 of everything before it (hash_appended = 1)
package main

import (
	"bytes"
	"crypto/sha256"
	"debug/elf"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
)

const (
	chipIDS31 = 0x0020 // ESP_CHIP_ID_ESP32S31; esptool IMAGE_CHIP_ID = 32

	spiModeDIO = 2
	// Low nibble: flash clock (0xF = 80 MHz for the S31, from esptool's
	// ESP32-C5 table it inherits; 0x0 is 40); high nibble: size (see
	// flashSizeCode). 80 MHz: the code runs from flash through a small
	// cache, and at 40 MHz its misses made a network stack about 7 times
	// slower under load.
	spiSpeed = 0xF

	// Where the ROM may load our segments: HP SRAM below its own stack.
	sramStart = 0x2F000000
	sramLimit = 0x2F07AFB0
)

// flashMB is the flash size the header gives (-flash-mb).
var flashMB = 16

// flashSizeCode is the header's size nibble for flashMB, as esptool's
// FLASH_SIZES: 0 = 1 MB, 1 = 2 MB, ... 4 = 16 MB, 5 = 32 MB, ... 7 =
// 128 MB.
func flashSizeCode(mb int) (uint8, error) {
	for c := uint8(0); c <= 7; c++ {
		if 1<<c == mb {
			return c, nil
		}
	}
	return 0, fmt.Errorf("flash size %d MB: want 1, 2, 4, ... 128", mb)
}

type segment struct {
	addr uint32
	data []byte
}

func main() {
	var err error
	if len(os.Args) >= 3 && os.Args[1] == "-flash-mb" {
		if _, err := fmt.Sscan(os.Args[2], &flashMB); err != nil {
			fmt.Fprintln(os.Stderr, "mkimage: -flash-mb:", err)
			os.Exit(2)
		}
		os.Args = append(os.Args[:1], os.Args[3:]...)
	}
	switch {
	case len(os.Args) >= 3 && os.Args[1] == "-check":
		elfPath := ""
		if len(os.Args) > 3 {
			elfPath = os.Args[3]
		}
		err = check(os.Args[2], elfPath)
	case len(os.Args) == 3:
		err = build(os.Args[1], os.Args[2])
	default:
		fmt.Fprintln(os.Stderr, "usage: mkimage [-flash-mb N] in.elf out.bin | mkimage -check out.bin [in.elf]")
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "mkimage:", err)
		os.Exit(1)
	}
}

// loadSegments returns the ELF's loadable sections with contents, sorted by
// address, as esptool and TinyGo do (sections, not program headers).
func loadSegments(path string) ([]segment, uint32, error) {
	f, err := elf.Open(path)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()
	if f.Machine != elf.EM_RISCV || f.Class == elf.ELFCLASS64 { // debug/elf knows only the two classes
		return nil, 0, fmt.Errorf("%s: not a 32-bit RISC-V ELF", path)
	}
	var segs []segment
	for _, s := range f.Sections {
		if s.Type != elf.SHT_PROGBITS || s.Flags&elf.SHF_ALLOC == 0 || s.Size == 0 {
			continue
		}
		data, err := s.Data()
		if err != nil {
			return nil, 0, err
		}
		for len(data)%4 != 0 {
			data = append(data, 0)
		}
		segs = append(segs, segment{uint32(s.Addr), data})
	}
	sort.SliceStable(segs, func(i, j int) bool { return segs[i].addr < segs[j].addr })
	return segs, uint32(f.Entry), nil
}

// Code run from flash is linked from a 64 KB boundary at 0x4000_0000 plus
// its flash offset (0x10000 in esp32s31-xip.ld, 0x20000 in the radio
// script, whose RAM image is larger), mapped there by the startup code.
// The ROM loads only RAM segments, so these go to a file of their own,
// flashed at that offset.
var (
	xipBase  uint32 = 0x40010000
	xipFlash uint32 = 0x10000
)

// splitXIP takes the segments for flash (at xipBase and up) out of segs.
func splitXIP(segs []segment) (ram, xip []segment) {
	for _, s := range segs {
		if s.addr >= 0x40000000 && s.addr < 0x44000000 {
			xip = append(xip, s)
		} else {
			ram = append(ram, s)
		}
	}
	return
}

// writeXIP writes the flash segments as one raw file from xipBase, for
// flash offset xipFlash.
func writeXIP(xip []segment, path string) error {
	var end uint32
	for _, s := range xip {
		if s.addr < xipBase {
			return fmt.Errorf("flash segment at 0x%08x is below 0x%08x", s.addr, xipBase)
		}
		end = max(end, s.addr+uint32(len(s.data)))
	}
	b := make([]byte, end-xipBase)
	for i := range b {
		b[i] = 0xFF // as erased flash
	}
	for _, s := range xip {
		copy(b[s.addr-xipBase:], s.data)
	}
	return os.WriteFile(path, b, 0o644)
}

func build(in, out string) error {
	all, entry, err := loadSegments(in)
	if err != nil {
		return err
	}
	segs, xip := splitXIP(all)
	if len(xip) > 0 {
		lo := xip[0].addr
		for _, s := range xip {
			lo = min(lo, s.addr)
		}
		xipBase = lo &^ 0xFFFF
		xipFlash = xipBase - 0x40000000
		path := strings.TrimSuffix(out, ".bin") + ".xip.bin"
		if err := writeXIP(xip, path); err != nil {
			return err
		}
		fmt.Printf("  %d flash segments -> %s (flash at 0x%x)\n", len(xip), path, xipFlash)
	}
	if len(segs) == 0 || len(segs) > 16 {
		return fmt.Errorf("%d segments (want 1-16)", len(segs))
	}
	for _, s := range segs {
		if s.addr < sramStart || s.addr+uint32(len(s.data)) > sramLimit {
			return fmt.Errorf("segment at 0x%08x (+0x%x) is outside SRAM 0x%08x-0x%08x: stage 1 loads RAM segments only",
				s.addr, len(s.data), sramStart, sramLimit)
		}
	}
	if entry < sramStart || entry >= sramLimit {
		return fmt.Errorf("entry 0x%08x not in SRAM", entry)
	}

	sizeCode, err := flashSizeCode(flashMB)
	if err != nil {
		return err
	}
	var b bytes.Buffer
	hdr := header{
		Magic:          0xE9,
		SegmentCount:   uint8(len(segs)),
		SPIMode:        spiModeDIO,
		SPISpeedSize:   sizeCode<<4 | spiSpeed,
		Entry:          entry,
		WPPin:          0xEE, // not set via efuse
		ChipID:         chipIDS31,
		MinChipRevFull: 0,
		MaxChipRevFull: 0xFFFF, // esptool's default: no upper limit
		HashAppended:   1,
	}
	binary.Write(&b, binary.LittleEndian, hdr)
	sum := byte(0xEF)
	for _, s := range segs {
		binary.Write(&b, binary.LittleEndian, [2]uint32{s.addr, uint32(len(s.data))})
		b.Write(s.data)
		for _, c := range s.data {
			sum ^= c
		}
	}
	b.Write(make([]byte, 15-b.Len()%16))
	b.WriteByte(sum)
	h := sha256.Sum256(b.Bytes())
	b.Write(h[:])
	if err := os.WriteFile(out, b.Bytes(), 0o644); err != nil {
		return err
	}
	return check(out, in)
}

type header struct {
	Magic          uint8
	SegmentCount   uint8
	SPIMode        uint8
	SPISpeedSize   uint8
	Entry          uint32
	WPPin          uint8
	SPIPinDrv      [3]uint8
	ChipID         uint16
	MinChipRev     uint8
	MinChipRevFull uint16
	MaxChipRevFull uint16
	Reserved       [4]uint8
	HashAppended   uint8
}

func check(path, elfPath string) error {
	img, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var hdr header
	if binary.Size(hdr) != 24 {
		return errors.New("internal: header is not 24 bytes")
	}
	if len(img) < 24 {
		return errors.New("image too short")
	}
	binary.Read(bytes.NewReader(img[:24]), binary.LittleEndian, &hdr)
	fmt.Printf("%s: %d bytes\n", path, len(img))
	fmt.Printf("  magic 0x%02x segments %d spi_mode %d speed/size 0x%02x (%d MB flash) entry 0x%08x\n",
		hdr.Magic, hdr.SegmentCount, hdr.SPIMode, hdr.SPISpeedSize, 1<<(hdr.SPISpeedSize>>4), hdr.Entry)
	fmt.Printf("  wp_pin 0x%02x chip_id 0x%04x min_rev_full %d max_rev_full %d hash_appended %d\n",
		hdr.WPPin, hdr.ChipID, hdr.MinChipRevFull, hdr.MaxChipRevFull, hdr.HashAppended)
	if hdr.Magic != 0xE9 {
		return errors.New("bad magic")
	}
	if hdr.ChipID != chipIDS31 {
		return fmt.Errorf("chip ID 0x%04x, want 0x%04x (ESP32-S31)", hdr.ChipID, chipIDS31)
	}
	p := 24
	sum := byte(0xEF)
	var segs []segment
	for i := 0; i < int(hdr.SegmentCount); i++ {
		if p+8 > len(img) {
			return fmt.Errorf("segment %d header past the end", i)
		}
		addr := binary.LittleEndian.Uint32(img[p:])
		n := int(binary.LittleEndian.Uint32(img[p+4:]))
		p += 8
		if p+n > len(img) || n%4 != 0 {
			return fmt.Errorf("segment %d: bad length %d", i, n)
		}
		data := img[p : p+n]
		p += n
		for _, c := range data {
			sum ^= c
		}
		where := "SRAM"
		if addr < sramStart || addr+uint32(n) > sramLimit {
			where = "OUTSIDE loadable SRAM"
		}
		fmt.Printf("  segment %d: 0x%08x-0x%08x (%6d bytes) %s\n", i, addr, addr+uint32(n), n, where)
		segs = append(segs, segment{addr, data})
	}
	p += 15 - p%16
	if p >= len(img) {
		return errors.New("no checksum")
	}
	if img[p] != sum {
		return fmt.Errorf("checksum 0x%02x, computed 0x%02x", img[p], sum)
	}
	p++
	fmt.Printf("  checksum 0x%02x ok\n", sum)
	if hdr.HashAppended == 1 {
		if p+32 > len(img) {
			return errors.New("hash missing")
		}
		h := sha256.Sum256(img[:p])
		if !bytes.Equal(h[:], img[p:p+32]) {
			return errors.New("SHA-256 mismatch")
		}
		p += 32
		fmt.Printf("  sha256 ok\n")
	}
	if p != len(img) {
		return fmt.Errorf("%d bytes after the image", len(img)-p)
	}
	if elfPath == "" {
		return nil
	}
	want, entry, err := loadSegments(elfPath)
	if err != nil {
		return err
	}
	want, _ = splitXIP(want) // the image holds the RAM ones only
	if entry != hdr.Entry {
		return fmt.Errorf("entry 0x%08x, ELF says 0x%08x", hdr.Entry, entry)
	}
	if len(want) != len(segs) {
		return fmt.Errorf("%d segments, ELF has %d", len(segs), len(want))
	}
	for i := range want {
		if want[i].addr != segs[i].addr || !bytes.Equal(want[i].data, segs[i].data) {
			return fmt.Errorf("segment %d differs from the ELF", i)
		}
	}
	fmt.Printf("  matches %s (entry and all segments)\n", elfPath)
	return nil
}
