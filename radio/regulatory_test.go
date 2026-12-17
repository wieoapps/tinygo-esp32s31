// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

package radio

// The Go regulatory tables against ESP-IDF's C, compiled on the host with
// clang: every country's row and every type's rules, byte for byte (the
// blob reads them as the C structs).
//
//	S31_IDF=/path/to/esp-idf go test -run Regulatory ./radio
//
// S31_IDF defaults to ../ext/esp-idf (tools/fetchblobs.sh); without it
// (or without clang) the comparison is skipped and only the layout checks
// run.

import (
	"bytes"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"unsafe"
)

func TestRegulatoryLayout(t *testing.T) {
	if s := unsafe.Sizeof(regDomain{}); s != 3 {
		t.Errorf("wifi_regdomain_t: %d bytes, C has 3", s)
	}
	if s := unsafe.Sizeof(regulatory{}); s != 10 {
		t.Errorf("wifi_regulatory_t: %d bytes, C has 10", s)
	}
	if o := unsafe.Offsetof(regulatory{}.rules); o != 2 {
		t.Errorf("reg_rules at %d, C has 2", o)
	}
	if last := regdomainTable[len(regdomainTable)-1]; last.cn != [2]byte{'#', '#'} || last.typ != regMAX {
		t.Errorf("no sentinel at the end: %v", last)
	}
	for i, d := range regdomainTable[:len(regdomainTable)-1] {
		if int(d.typ) >= len(regulatoryData) {
			t.Errorf("row %d (%s): type %d out of range", i, d.cn[:], d.typ)
		}
	}
}

func asBytes[T any](v *T) []byte {
	return unsafe.Slice((*byte)(unsafe.Pointer(v)), unsafe.Sizeof(*v))
}

// Stub headers for the C: ESP-IDF's types header without the rest of
// ESP-IDF (the S31 has no 5 GHz, so no CONFIG_SOC_WIFI_SUPPORT_5G).
var regStubs = map[string]string{
	"sdkconfig.h":      "#pragma once\n#define CONFIG_IDF_TARGET_ESP32S31 1\n#define CONFIG_SOC_WIFI_HE_SUPPORT 1\n",
	"esp_wifi.h":       "#pragma once\n#include \"esp_wifi_types_generic.h\"\n",
	"esp_event_base.h": "#pragma once\ntypedef const char *esp_event_base_t;\n#define ESP_EVENT_DECLARE_BASE(id) extern esp_event_base_t const id\n",
}

// regDump includes the C file itself, so sizeof gives its tables' real
// lengths.
const regDump = `#include <stdio.h>
#include "esp_wifi_regulatory.c"
static void dump(const char *name, const void *p, size_t n) {
	const unsigned char *b = p;
	printf("%s %zu ", name, n);
	for (size_t i = 0; i < n; i++) printf("%02x", b[i]);
	printf("\n");
}
int main(void) {
	dump("regdomain_table", regdomain_table, sizeof(regdomain_table));
	dump("regulatory_data", regulatory_data, sizeof(regulatory_data));
	return 0;
}
`

func TestRegulatoryAgainstC(t *testing.T) {
	idf := os.Getenv("S31_IDF")
	if idf == "" {
		idf = "../ext/esp-idf"
	}
	csrc := filepath.Join(idf, "components/esp_wifi/regulatory/esp_wifi_regulatory.c")
	inc := filepath.Join(idf, "components/esp_wifi/include")
	if _, err := os.Stat(csrc); err != nil {
		t.Skip("no ESP-IDF at", idf)
	}
	cc, err := exec.LookPath("clang")
	if err != nil {
		t.Skip("no clang")
	}
	dir := t.TempDir()
	for name, s := range regStubs {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	main := filepath.Join(dir, "main.c")
	if err := os.WriteFile(main, []byte(regDump), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "regdump")
	out, err := exec.Command(cc, "-O1", "-I", dir, "-I", filepath.Dir(csrc), "-I", inc, "-o", bin, main).CombinedOutput()
	if err != nil {
		t.Fatalf("clang: %v\n%s", err, out)
	}
	out, err = exec.Command(bin).Output()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][]byte{}
	for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		f := strings.Fields(l)
		b, err := hex.DecodeString(f[2])
		if err != nil {
			t.Fatal(err)
		}
		got[f[0]] = b
	}
	// The tables' lengths: the C sentinel is the last row of ours, and
	// one more row of C would be past its array.
	compare := func(name string, goBytes []byte, rowSize int) {
		c := got[name]
		if len(c) != len(goBytes) {
			t.Errorf("%s: C %d bytes, Go %d", name, len(c), len(goBytes))
			return
		}
		if bytes.Equal(c, goBytes) {
			t.Logf("%s: %d bytes (%d rows) equal", name, len(c), len(c)/rowSize)
			return
		}
		for i := 0; i < len(c); i += rowSize {
			if !bytes.Equal(c[i:i+rowSize], goBytes[i:i+rowSize]) {
				t.Errorf("%s row %d: C % x, Go % x", name, i/rowSize, c[i:i+rowSize], goBytes[i:i+rowSize])
			}
		}
	}
	compare("regdomain_table", asBytes(&regdomainTable), 3)
	compare("regulatory_data", asBytes(&regulatoryData), 10)
	// Every country resolved through both: the rules the blob would use.
	for _, d := range regdomainTable[:len(regdomainTable)-1] {
		r := regulatoryData[d.typ]
		if r.n < 1 || r.n > 2 {
			t.Errorf("%s: %d rules", d.cn[:], r.n)
		}
	}
	// The types enum ends at MAX = the number of types.
	if regMAX != len(regulatoryData) {
		t.Errorf("regMAX %d, %d types", regMAX, len(regulatoryData))
	}
}
