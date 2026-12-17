// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

// Command svdfix makes Espressif's ESP32-S31 SVD digestible for TinyGo's
// gen-device-svd, which the base SVD (from esp-pacs) isn't as it is:
//
// The SVD describes some register arrays as several <dim> blocks with the
// same name ("FUNC%s_IN_SEL_CFG" at 0x2f4 for 8 registers, again at 0x31c
// for 31, ...) and no <dimIndex>, so every block counts from 0 and the
// generated names collide. svdfix gives each such block a <dimIndex>
// derived from its address: index = (offset - first offset) / increment,
// which for the GPIO matrix is the signal number. Where that doesn't give
// distinct indexes, the blocks are numbered one after the other.
//
// The SVD also has a few plain registers that share a name with a sibling
// (a typo: AXI_DMA has OUT_CONF0_CH0 where channel 1's OUT_CONF0_CH1
// belongs). If the name ends in a channel number and the same name with
// the next free number is unused, that's taken; else the later one gets
// "_AT<offset>" appended. Each rename is reported.
//
// esp-pacs fixes the same with svdtools YAML patches (for Rust); this keeps
// the dependency to Go.
//
//	svdfix in.svd out.svd
package main

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

type node struct {
	name     string
	attrs    []xml.Attr
	children []*node
	text     string // for leaf elements
}

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: svdfix in.svd out.svd")
		os.Exit(2)
	}
	in, err := os.ReadFile(os.Args[1])
	if err != nil {
		fail(err)
	}
	root, err := parse(in)
	if err != nil {
		fail(err)
	}
	n := fix(root)
	var b bytes.Buffer
	b.WriteString("<?xml version=\"1.0\" encoding=\"utf-8\"?>\n")
	write(&b, root, 0)
	if err := os.WriteFile(os.Args[2], b.Bytes(), 0o644); err != nil {
		fail(err)
	}
	fmt.Fprintf(os.Stderr, "svdfix: %d register/cluster blocks fixed\n", n)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "svdfix:", err)
	os.Exit(1)
}

func parse(data []byte) (*node, error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	var stack []*node
	var root *node
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			n := &node{name: t.Name.Local}
			for _, a := range t.Attr {
				if a.Name.Space == "" {
					n.attrs = append(n.attrs, a)
				}
			}
			if len(stack) > 0 {
				p := stack[len(stack)-1]
				p.children = append(p.children, n)
			} else {
				root = n
			}
			stack = append(stack, n)
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		case xml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].text += string(t)
			}
		}
	}
	return root, nil
}

func (n *node) child(name string) *node {
	for _, c := range n.children {
		if c.name == name {
			return c
		}
	}
	return nil
}

func (n *node) value(name string) string {
	if c := n.child(name); c != nil {
		return strings.TrimSpace(c.text)
	}
	return ""
}

func num(s string) (uint64, bool) {
	v, err := strconv.ParseUint(strings.ToLower(s), 0, 64)
	return v, err == nil
}

// fix walks the tree; in every element whose children include register or
// cluster blocks, it groups the dim blocks by name.
func fix(n *node) int {
	count := 0
	groups := map[string][]*node{}
	var order []string
	for _, c := range n.children {
		if (c.name == "register" || c.name == "cluster") && c.child("dim") != nil &&
			c.child("dimIndex") == nil && strings.Contains(c.value("name"), "%s") {
			key := c.name + "/" + c.value("name")
			if _, ok := groups[key]; !ok {
				order = append(order, key)
			}
			groups[key] = append(groups[key], c)
		}
	}
	for _, key := range order {
		blocks := groups[key]
		if len(blocks) < 2 {
			continue
		}
		count += index(blocks)
	}
	count += dedupe(n)
	count += shift(n)
	for _, c := range n.children {
		count += fix(c)
	}
	return count
}

// shift gives a dim block without dimIndex a start index past 0 when
// counting from 0 would collide with a sibling's name (AHB_DMA has
// OUT_CONF0_CH0 at 0x180 and OUT_CONF0_CH%s, 4 of them, at 0x280: those
// are channels 1-4).
func shift(n *node) int {
	names := map[string]bool{}
	for _, c := range n.children {
		if (c.name == "register" || c.name == "cluster") && !strings.Contains(c.value("name"), "%s") {
			names[c.value("name")] = true
		}
	}
	count := 0
	for _, c := range n.children {
		if (c.name != "register" && c.name != "cluster") || c.child("dimIndex") != nil {
			continue
		}
		name := c.value("name")
		dim, ok := num(c.value("dim"))
		if !strings.Contains(name, "%s") || !ok {
			continue
		}
		collides := func(start uint64) bool {
			for i := start; i < start+dim; i++ {
				if names[strings.ReplaceAll(name, "%s", strconv.FormatUint(i, 10))] {
					return true
				}
			}
			return false
		}
		start := uint64(0)
		for collides(start) && start < 64 {
			start++
		}
		if start == 0 || start == 64 {
			continue
		}
		fmt.Fprintf(os.Stderr, "svdfix: %s at %s numbered from %d\n", name, c.value("addressOffset"), start)
		insertDimIndex(c, start, dim)
		count++
	}
	return count
}

func insertDimIndex(c *node, start, dim uint64) {
	idx := &node{name: "dimIndex", text: fmt.Sprintf("%d-%d", start, start+dim-1)}
	var kids []*node
	for _, k := range c.children {
		kids = append(kids, k)
		if k.name == "dimIncrement" {
			kids = append(kids, idx)
		}
	}
	c.children = kids
}

// dedupe renames registers/clusters whose name a sibling already has.
func dedupe(n *node) int {
	names := map[string]bool{}
	for _, c := range n.children {
		if c.name == "register" || c.name == "cluster" {
			names[c.value("name")] = true
		}
	}
	seen := map[string]bool{}
	count := 0
	for _, c := range n.children {
		if c.name != "register" && c.name != "cluster" {
			continue
		}
		name := c.value("name")
		if strings.Contains(name, "%s") {
			continue // arrays: see index and shift
		}
		if !seen[name] {
			seen[name] = true
			continue
		}
		renamed := ""
		// A trailing number: try the following ones.
		i := len(name)
		for i > 0 && name[i-1] >= '0' && name[i-1] <= '9' {
			i--
		}
		if i < len(name) {
			v, _ := strconv.Atoi(name[i:])
			for k := v + 1; k < v+16; k++ {
				cand := name[:i] + strconv.Itoa(k)
				if !names[cand] {
					renamed = cand
					break
				}
			}
		}
		if renamed == "" {
			renamed = name + "_AT" + strings.TrimPrefix(strings.ToUpper(c.value("addressOffset")), "0X")
		}
		fmt.Fprintf(os.Stderr, "svdfix: duplicate %s at %s renamed %s\n", name, c.value("addressOffset"), renamed)
		c.child("name").text = renamed
		names[renamed] = true
		seen[renamed] = true
		count++
	}
	return count
}

func index(blocks []*node) int {
	type blk struct {
		n          *node
		off, incr  uint64
		dim, start uint64
	}
	var bs []blk
	minOff := ^uint64(0)
	for _, b := range blocks {
		off, ok1 := num(b.value("addressOffset"))
		incr, ok2 := num(b.value("dimIncrement"))
		dim, ok3 := num(b.value("dim"))
		if !ok1 || !ok2 || !ok3 || incr == 0 {
			return 0
		}
		bs = append(bs, blk{n: b, off: off, incr: incr, dim: dim})
		minOff = min(minOff, off)
	}
	// Address-derived indexes, if they are whole and don't overlap.
	ok := true
	used := map[uint64]bool{}
	for i := range bs {
		d := bs[i].off - minOff
		if d%bs[i].incr != 0 {
			ok = false
			break
		}
		bs[i].start = d / bs[i].incr
		for j := uint64(0); j < bs[i].dim; j++ {
			if used[bs[i].start+j] {
				ok = false
			}
			used[bs[i].start+j] = true
		}
	}
	if !ok {
		next := uint64(0)
		for i := range bs {
			bs[i].start = next
			next += bs[i].dim
		}
	}
	for _, b := range bs {
		insertDimIndex(b.n, b.start, b.dim)
	}
	return len(bs)
}

func write(b *bytes.Buffer, n *node, depth int) {
	ind := strings.Repeat("  ", depth)
	b.WriteString(ind + "<" + n.name)
	for _, a := range n.attrs {
		b.WriteString(" " + a.Name.Local + "=\"")
		xml.EscapeText(b, []byte(a.Value))
		b.WriteString("\"")
	}
	if len(n.children) == 0 {
		b.WriteString(">")
		xml.EscapeText(b, []byte(n.text))
		b.WriteString("</" + n.name + ">\n")
		return
	}
	b.WriteString(">\n")
	for _, c := range n.children {
		write(b, c, depth+1)
	}
	b.WriteString(ind + "</" + n.name + ">\n")
}
