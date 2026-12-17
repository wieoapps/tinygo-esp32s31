// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

// Command elfinfo prints what the ESP32-S31 port needs to know about a
// RISC-V ELF file or a static library (GNU ar) of them, without a RISC-V
// capable binutils on the machine:
//
//	elfinfo sections x.elf          section addresses, sizes, flags, entry
//	elfinfo flags lib.a|x.o|x.elf   e_flags (float ABI, RVC) and arch attribute
//	elfinfo undefined lib.a...      symbols the objects need and none defines
//	elfinfo defined lib.a...        symbols the objects define (global)
//
// Undefined is computed over all the files given together: a symbol one
// library defines and another needs is not listed.
package main

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
)

type object struct {
	name string
	f    *elf.File
	raw  []byte // the file, for what debug/elf doesn't expose (e_flags)
}

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "usage: elfinfo sections|flags|undefined|defined file...")
		os.Exit(2)
	}
	var objs []object
	for _, path := range os.Args[2:] {
		o, err := open(path)
		if err != nil {
			fmt.Fprintln(os.Stderr, path+":", err)
			os.Exit(1)
		}
		objs = append(objs, o...)
	}
	switch os.Args[1] {
	case "sections":
		for _, o := range objs {
			sections(o)
		}
	case "flags":
		flags(objs)
	case "undefined":
		syms(objs, true)
	case "defined":
		syms(objs, false)
	default:
		fmt.Fprintln(os.Stderr, "unknown command", os.Args[1])
		os.Exit(2)
	}
}

// open reads an ELF file, or every ELF member of a GNU/SysV ar archive.
func open(path string) ([]object, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if !bytes.HasPrefix(data, []byte("!<arch>\n")) {
		f, err := elf.NewFile(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		return []object{{path, f, data}}, nil
	}
	var out []object
	var names []byte // the "//" long name table
	p := 8
	for p+60 <= len(data) {
		hdr := data[p : p+60]
		name := strings.TrimRight(string(hdr[0:16]), " ")
		size, err := strconv.Atoi(strings.TrimSpace(string(hdr[48:58])))
		if err != nil {
			return nil, fmt.Errorf("bad member size at %d", p)
		}
		body := data[p+60 : p+60+size]
		p += 60 + size
		if p%2 == 1 {
			p++
		}
		switch {
		case name == "/" || name == "/SYM64/":
			continue // symbol index
		case name == "//":
			names = body
			continue
		case strings.HasPrefix(name, "/"):
			off, _ := strconv.Atoi(name[1:])
			if off < len(names) {
				end := bytes.IndexByte(names[off:], '\n')
				if end < 0 {
					end = len(names) - off
				}
				name = strings.TrimSuffix(string(names[off:off+end]), "/")
			}
		default:
			name = strings.TrimSuffix(name, "/")
		}
		f, err := elf.NewFile(bytes.NewReader(body))
		if err != nil {
			continue // not an object
		}
		out = append(out, object{path + "(" + name + ")", f, body})
	}
	return out, nil
}

func sections(o object) {
	fmt.Printf("%s: entry 0x%08x machine %v class %v\n", o.name, o.f.Entry, o.f.Machine, o.f.Class)
	fmt.Printf("  %-28s %-10s %-10s %-8s %s\n", "section", "addr", "size", "type", "flags")
	for _, s := range o.f.Sections {
		if s.Flags&elf.SHF_ALLOC == 0 {
			continue
		}
		fmt.Printf("  %-28s 0x%08x 0x%08x %-8s %s\n", s.Name, s.Addr, s.Size,
			strings.TrimPrefix(s.Type.String(), "SHT_"), flagString(s.Flags))
	}
	for _, p := range o.f.Progs {
		if p.Type != elf.PT_LOAD {
			continue
		}
		fmt.Printf("  LOAD vaddr 0x%08x paddr 0x%08x filesz 0x%x memsz 0x%x %v\n",
			p.Vaddr, p.Paddr, p.Filesz, p.Memsz, p.Flags)
	}
}

func flagString(f elf.SectionFlag) string {
	s := ""
	if f&elf.SHF_ALLOC != 0 {
		s += "A"
	}
	if f&elf.SHF_WRITE != 0 {
		s += "W"
	}
	if f&elf.SHF_EXECINSTR != 0 {
		s += "X"
	}
	return s
}

// flags summarises the RISC-V e_flags and arch attributes over all objects.
func flags(objs []object) {
	count := map[string]int{}
	for _, o := range objs {
		count[describe(o)]++
	}
	keys := make([]string, 0, len(count))
	for k := range count {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Printf("%5d  %s\n", count[k], k)
	}
}

func describe(o object) string {
	f := o.f
	// debug/elf doesn't expose e_flags: it is at 0x24 in a 32-bit header.
	var fl uint32
	if f.Class != elf.ELFCLASS64 && len(o.raw) >= 0x28 {
		fl = binary.LittleEndian.Uint32(o.raw[0x24:])
	}
	abi := map[uint32]string{0: "soft-float", 2: "single-float(ilp32f)", 4: "double-float", 6: "quad"}[fl&6]
	rvc := ""
	if fl&1 != 0 {
		rvc = " RVC"
	}
	if fl&8 != 0 {
		rvc += " RVE"
	}
	arch := ""
	if s := f.Section(".riscv.attributes"); s != nil {
		if b, err := s.Data(); err == nil {
			arch = archAttr(b)
		}
	}
	return fmt.Sprintf("e_flags=0x%x %s%s arch=%s", fl, abi, rvc, arch)
}

// archAttr pulls the Tag_RISCV_arch (5) string out of .riscv.attributes.
func archAttr(b []byte) string {
	i := bytes.Index(b, []byte("riscv\x00"))
	if i < 0 {
		return "?"
	}
	b = b[i+6:]
	if len(b) < 5 {
		return "?"
	}
	b = b[5:] // Tag_File (1) + size (4)
	for len(b) > 0 {
		tag, n := uleb(b)
		b = b[n:]
		if tag%2 == 1 || tag == 5 {
			end := bytes.IndexByte(b, 0)
			if end < 0 {
				return "?"
			}
			if tag == 5 {
				return string(b[:end])
			}
			b = b[end+1:]
		} else {
			_, n := uleb(b)
			b = b[n:]
		}
	}
	return "?"
}

func uleb(b []byte) (uint64, int) {
	var v uint64
	for i, c := range b {
		v |= uint64(c&0x7f) << (7 * i)
		if c&0x80 == 0 {
			return v, i + 1
		}
	}
	return v, len(b)
}

func syms(objs []object, undefined bool) {
	def := map[string]bool{}
	need := map[string]bool{}
	for _, o := range objs {
		ss, err := o.f.Symbols()
		if err != nil {
			continue
		}
		for _, s := range ss {
			bind := elf.ST_BIND(s.Info)
			if s.Section == elf.SHN_UNDEF {
				if s.Name != "" {
					need[s.Name] = true
				}
				continue
			}
			if bind == elf.STB_GLOBAL || bind == elf.STB_WEAK {
				def[s.Name] = true
			}
		}
	}
	var out []string
	if undefined {
		for n := range need {
			if !def[n] {
				out = append(out, n)
			}
		}
	} else {
		for n := range def {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	for _, n := range out {
		fmt.Println(n)
	}
}
