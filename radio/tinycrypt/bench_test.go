// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

package tinycrypt

// Benchmarks on the host (go test -bench .), and the same operations in
// ESP-IDF's C tinycrypt built with clang -O2 (TestCBench, with CBENCH=1).
// Indicative only: the host's Go compiler and CPU are not TinyGo on the
// S31 (cryptobench measures there).

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func benchCurve(b *testing.B, c *Curve, what string) {
	nb := c.Bytes()
	rng := newRNG(3)
	pubA, privA := make([]byte, 2*nb), make([]byte, nb)
	pubB, privB := make([]byte, 2*nb), make([]byte, nb)
	MakeKey(pubA, privA, c, rng)
	MakeKey(pubB, privB, c, rng)
	secret := make([]byte, nb)
	b.ResetTimer()
	for range b.N {
		switch what {
		case "keygen":
			MakeKey(pubA, privA, c, rng)
		case "ecdh":
			SharedSecret(pubB, privA, secret, c, rng)
		case "validate":
			ValidPublicKey(pubB, c)
		}
	}
}

func BenchmarkP192Keygen(b *testing.B)   { benchCurve(b, P192(), "keygen") }
func BenchmarkP192ECDH(b *testing.B)     { benchCurve(b, P192(), "ecdh") }
func BenchmarkP192Validate(b *testing.B) { benchCurve(b, P192(), "validate") }
func BenchmarkP256Keygen(b *testing.B)   { benchCurve(b, P256(), "keygen") }
func BenchmarkP256ECDH(b *testing.B)     { benchCurve(b, P256(), "ecdh") }
func BenchmarkP256Validate(b *testing.B) { benchCurve(b, P256(), "validate") }

var benchMsg = make([]byte, 16*1024)

func benchSHA(b *testing.B, n int) {
	b.SetBytes(int64(n))
	for range b.N {
		sha256Sum(benchMsg[:n])
	}
}

func BenchmarkSHA256_64(b *testing.B)  { benchSHA(b, 64) }
func BenchmarkSHA256_1K(b *testing.B)  { benchSHA(b, 1024) }
func BenchmarkSHA256_16K(b *testing.B) { benchSHA(b, 16*1024) }

func benchHMAC(b *testing.B, n int) {
	key := make([]byte, 32)
	b.SetBytes(int64(n))
	for range b.N {
		hmacSum(key, benchMsg[:n])
	}
}

func BenchmarkHMAC_64(b *testing.B) { benchHMAC(b, 64) }
func BenchmarkHMAC_1K(b *testing.B) { benchHMAC(b, 1024) }

func BenchmarkAESBlock(b *testing.B) {
	var s AESKey
	var k, blk [16]byte
	s.SetEncryptKey(&k)
	for range b.N {
		s.Encrypt(&blk, &blk)
	}
}

func benchCMAC(b *testing.B, n int) {
	key := make([]byte, 16)
	b.SetBytes(int64(n))
	for range b.N {
		cmacSum(key, benchMsg[:n])
	}
}

func BenchmarkCMAC_64(b *testing.B) { benchCMAC(b, 64) }
func BenchmarkCMAC_1K(b *testing.B) { benchCMAC(b, 1024) }

// cBench times the C, as the benchmarks above do the Go.
const cBench = `#include <stdint.h>
#include <stdio.h>
#include <string.h>
#include <time.h>
#include <tinycrypt/aes.h>
#include <tinycrypt/cmac_mode.h>
#include <tinycrypt/ecc.h>
#include <tinycrypt/ecc_dh.h>
#include <tinycrypt/hmac.h>
#include <tinycrypt/sha256.h>

static uint64_t st = 3;
static int rng(uint8_t *d, unsigned n) {
	for (unsigned i = 0; i < n; i++) {
		uint64_t z = (st += 0x9e3779b97f4a7c15ULL);
		z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9ULL;
		z = (z ^ (z >> 27)) * 0x94d049bb133111ebULL;
		d[i] = (uint8_t)(z ^ (z >> 31));
	}
	return 1;
}
static double now(void) {
	struct timespec t;
	clock_gettime(CLOCK_MONOTONIC, &t);
	return t.tv_sec * 1e9 + t.tv_nsec;
}
static uint8_t msg[16384];
#define BENCH(name, body) do { \
	long bn_ = 1; double bt_; \
	for (;;) { double t0_ = now(); for (long bi_ = 0; bi_ < bn_; bi_++) { body; } bt_ = now() - t0_; \
		if (bt_ > 5e8) break; bn_ *= 2; } \
	printf("%s %.1f\n", name, bt_ / bn_); } while (0)

static void curve(const char *p, uECC_Curve c, int nb) {
	uint8_t pa[64], da[32], pb[64], db[32], s[32];
	char name[64];
	uECC_make_key(pa, da, c);
	uECC_make_key(pb, db, c);
	snprintf(name, sizeof name, "%sKeygen", p); BENCH(name, uECC_make_key(pa, da, c));
	snprintf(name, sizeof name, "%sECDH", p); BENCH(name, uECC_shared_secret(pb, da, s, c));
	snprintf(name, sizeof name, "%sValidate", p); BENCH(name, uECC_valid_public_key(pb, c));
}

int main(void) {
	uECC_set_rng(rng);
	curve("P192", uECC_secp192r1(), 24);
	curve("P256", uECC_secp256r1(), 32);
	uint8_t d[32], key[32] = {0}, k16[16] = {0}, blk[16] = {0}, tag[16];
	struct tc_sha256_state_struct sh;
	struct tc_hmac_state_struct hm;
	struct tc_aes_key_sched_struct sc;
	struct tc_cmac_struct cm;
	int sizes[3] = {64, 1024, 16384};
	const char *sn[3] = {"SHA256_64", "SHA256_1K", "SHA256_16K"};
	for (int i = 0; i < 3; i++) BENCH(sn[i], tc_sha256_init(&sh); tc_sha256_update(&sh, msg, sizes[i]); tc_sha256_final(d, &sh));
	const char *hn[2] = {"HMAC_64", "HMAC_1K"};
	for (int i = 0; i < 2; i++) BENCH(hn[i], tc_hmac_set_key(&hm, key, 32); tc_hmac_init(&hm); tc_hmac_update(&hm, msg, sizes[i]); tc_hmac_final(d, 32, &hm));
	tc_aes128_set_encrypt_key(&sc, k16);
	BENCH("AESBlock", tc_aes_encrypt(blk, blk, &sc));
	const char *cn[2] = {"CMAC_64", "CMAC_1K"};
	for (int i = 0; i < 2; i++) BENCH(cn[i], tc_cmac_setup(&cm, k16, &sc); tc_cmac_update(&cm, msg, sizes[i]); tc_cmac_final(tag, &cm));
	return 0;
}
`

func TestCBench(t *testing.T) {
	if os.Getenv("CBENCH") == "" {
		t.Skip("CBENCH=1 to time the C")
	}
	tc := os.Getenv("S31_TINYCRYPT")
	if tc == "" {
		tc = "../../ext/esp-idf-4dbfeca/components/bt/common/tinycrypt"
	}
	dir := t.TempDir()
	for name, s := range map[string]string{
		"sdkconfig.h":          "#pragma once\n",
		"esp_tinycrypt_port.h": "#pragma once\n#include <stdbool.h>\n#include <stdint.h>\n",
		"cbench.c":             cBench,
	} {
		os.WriteFile(filepath.Join(dir, name), []byte(s), 0o644)
	}
	bin := filepath.Join(dir, "cbench")
	args := []string{"-O2", "-DuECC_SUPPORTS_secp192r1=1", "-I", dir, "-I", filepath.Join(tc, "include"), "-o", bin, filepath.Join(dir, "cbench.c")}
	for _, f := range []string{"ecc.c", "ecc_dh.c", "sha256.c", "hmac.c", "aes_encrypt.c", "cmac_mode.c", "utils.c"} {
		args = append(args, filepath.Join(tc, "src", f))
	}
	if out, err := exec.Command("clang", args...).CombinedOutput(); err != nil {
		t.Fatalf("clang: %v\n%s", err, out)
	}
	out, err := exec.Command(bin).Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		t.Logf("C %s ns/op", l)
	}
}
