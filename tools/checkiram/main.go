// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

// Command checkiram checks that the functions which must run from SRAM
// (the runtime's PSRAM bring-up and analog I2C, section .iram.s31) are in
// SRAM and never reach into flash or PSRAM: no call or jump there, and no
// address of anything there (.rodata tables, constants) built with
// lui/auipc. While they run, the MSPI clocks and the PSRAM controller
// change, and code or data from flash through the cache may hang the
// core (esp-hal marks init_psram #[ram] for this).
//
//	go run ./tools/checkiram out/prog.elf [symbol-regexp]
//
// The default regexp is ^runtime\.(psram(HW|Map|Probe|Sync|MPLLOn|MRRead|MRWrite|Kick|CmdSet)|regi2c|io(Read|Write|Modify)$).
// Exit status 1 on a finding. It decodes RV32IMAFC well enough for this:
// jal, c.jal, c.j, and lui/auipc followed by jalr, addi, loads and stores
// on the same register (approximate: a register's value is forgotten only
// when lui/auipc/addi/jal set it again).
package main

import (
	"debug/elf"
	"fmt"
	"os"
	"regexp"
	"sort"
)

const (
	sramLo, sramHi = 0x2F000000, 0x2F080000
	romLo, romHi   = 0x2F800000, 0x2F900000 // mask ROM functions
	extLo, extHi   = 0x40000000, 0x50000000 // flash through the cache (PSRAM, 0x50000000 up, is what they set up)
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: checkiram prog.elf [symbol-regexp]")
		os.Exit(2)
	}
	pat := `^runtime\.(psram(HW|Map|Probe|Sync|MPLLOn|MRRead|MRWrite|Kick|CmdSet)|regi2c|io(Read|Write|Modify)$)`
	if len(os.Args) > 2 {
		pat = os.Args[2]
	}
	re := regexp.MustCompile(pat)
	f, err := elf.Open(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	syms, err := f.Symbols()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	names := map[uint64]string{}
	for _, s := range syms {
		if elf.ST_TYPE(s.Info) == elf.STT_FUNC || elf.ST_TYPE(s.Info) == elf.STT_OBJECT {
			names[s.Value&^1] = s.Name
		}
	}
	sort.Slice(syms, func(i, j int) bool { return syms[i].Value < syms[j].Value })
	bad, n := 0, 0
	for _, s := range syms {
		if elf.ST_TYPE(s.Info) != elf.STT_FUNC || !re.MatchString(s.Name) {
			continue
		}
		n++
		if s.Value < sramLo || s.Value >= sramHi {
			fmt.Printf("%s at %#x: not in SRAM\n", s.Name, s.Value)
			bad++
			continue
		}
		code := read(f, s.Value, s.Size)
		if code == nil {
			fmt.Printf("%s: no code\n", s.Name)
			bad++
			continue
		}
		for _, m := range scan(s.Value, code) {
			fmt.Printf("%s: %s (%s)\n", s.Name, m, names[uint64(target(m))])
			bad++
		}
	}
	fmt.Printf("checkiram: %d functions matching %s, %d findings\n", n, pat, bad)
	if n == 0 || bad != 0 {
		os.Exit(1)
	}
}

type finding struct {
	pc, to uint32
	what   string
}

func (m finding) String() string { return fmt.Sprintf("%#x: %s %#x", m.pc, m.what, m.to) }

func target(m finding) uint32 { return m.to }

func read(f *elf.File, addr, size uint64) []byte {
	for _, p := range f.Progs {
		if p.Type == elf.PT_LOAD && addr >= p.Vaddr && addr+size <= p.Vaddr+p.Filesz {
			b := make([]byte, size)
			if _, err := p.ReadAt(b, int64(addr-p.Vaddr)); err != nil {
				return nil
			}
			return b
		}
	}
	return nil
}

func outside(a uint32) bool {
	return !(a >= sramLo && a < sramHi) && !(a >= romLo && a < romHi)
}

func ext(a uint32) bool { return a >= extLo && a < extHi }

func sext(v uint32, bits uint) int32 { return int32(v<<(32-bits)) >> (32 - bits) }

func scan(base uint64, code []byte) []finding {
	var out []finding
	var reg [32]uint32
	var known [32]bool
	set := func(rd uint32, v uint32) {
		if rd != 0 {
			reg[rd], known[rd] = v, true
		}
	}
	for i := 0; i+2 <= len(code); {
		pc := uint32(base) + uint32(i)
		h := uint32(code[i]) | uint32(code[i+1])<<8
		if h&3 != 3 { // compressed
			i += 2
			op, f3 := h&3, h>>13
			if op == 1 && (f3 == 1 || f3 == 5) { // c.jal, c.j
				imm := (h>>12&1)<<11 | (h>>11&1)<<4 | (h>>9&3)<<8 | (h>>8&1)<<10 |
					(h>>7&1)<<6 | (h>>6&1)<<7 | (h>>3&7)<<1 | (h>>2&1)<<5
				t := pc + uint32(sext(imm, 12))
				if outside(t) {
					out = append(out, finding{pc, t, "c.jal/c.j to"})
				}
				if f3 == 1 {
					known[1] = false
				}
			}
			if op == 1 && f3 == 3 { // c.lui (rd != 0, 2)
				rd := h >> 7 & 31
				if rd != 0 && rd != 2 {
					imm := (h>>12&1)<<17 | (h>>2&31)<<12
					v := uint32(sext(imm, 18))
					set(rd, v)
					if ext(v) {
						out = append(out, finding{pc, v, "c.lui of"})
					}
				}
			}
			continue
		}
		if i+4 > len(code) {
			break
		}
		ins := h | (uint32(code[i+2])|uint32(code[i+3])<<8)<<16
		i += 4
		opc, rd, rs1 := ins&0x7f, ins>>7&31, ins>>15&31
		immI := uint32(sext(ins>>20, 12))
		immS := uint32(sext(ins>>25<<5|ins>>7&31, 12))
		switch opc {
		case 0x37: // lui
			set(rd, ins&0xFFFFF000)
		case 0x17: // auipc
			set(rd, pc+ins&0xFFFFF000)
		case 0x6f: // jal
			imm := (ins>>31&1)<<20 | (ins>>12&0xFF)<<12 | (ins>>20&1)<<11 | (ins>>21&0x3FF)<<1
			t := pc + uint32(sext(imm, 21))
			if outside(t) {
				out = append(out, finding{pc, t, "jal to"})
			}
			known[rd] = false
		case 0x67: // jalr
			if known[rs1] {
				t := reg[rs1] + immI
				if outside(t) {
					out = append(out, finding{pc, t, "jalr to"})
				}
			}
			known[rd] = false
		case 0x13: // addi and other ALU-immediates
			if ins>>12&7 == 0 && known[rs1] {
				v := reg[rs1] + immI
				if ext(v) {
					out = append(out, finding{pc, v, "address of"})
				}
				set(rd, v)
			} else {
				known[rd] = false
			}
		case 0x03, 0x07: // loads
			if known[rs1] && ext(reg[rs1]+immI) {
				out = append(out, finding{pc, reg[rs1] + immI, "load from"})
			}
			known[rd] = false
		case 0x23, 0x27: // stores
			if known[rs1] && ext(reg[rs1]+immS) {
				out = append(out, finding{pc, reg[rs1] + immS, "store to"})
			}
		default:
			if opc != 0x63 { // branches write no register
				known[rd] = false
			}
		}
	}
	return out
}
