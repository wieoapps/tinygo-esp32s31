// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

package tinycrypt

// A/B against the C: ESP-IDF's tinycrypt, built on the host with clang
// with abHarness (below), and the Go port run the same operations on the
// same deterministic random stream (inputs, and the RNG the key
// generation and ECDH's random Z draw from): same private keys, public
// keys, shared secrets, validation results, digests and MACs.
//
//	S31_TINYCRYPT=/path/to/tinycrypt AB_N=5000 go test -run AB ./radio/tinycrypt
//
// S31_TINYCRYPT defaults to the copy tools/fetchblobs.sh fetches; the
// test is skipped without it or without clang. AB_N iterations (default
// 2000; each makes four key pairs' worth of ECC on one of the curves).

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
)

func abLines(seed uint64, count int, emit func(string)) {
	st := seed
	rng := detRNG{&st}
	line := func(tag string, v int, b []byte) {
		emit(fmt.Sprintf("%s %d %s", tag, v, hex.EncodeToString(b)))
	}
	b2i := func(ok bool) int {
		if ok {
			return 1
		}
		return 0
	}
	for i := range count {
		c, nb := P256(), 32
		if i&1 != 0 {
			c, nb = P192(), 24
		}
		pa, da := make([]byte, 2*nb), make([]byte, nb)
		pb, db := make([]byte, 2*nb), make([]byte, nb)
		ok := MakeKey(pa, da, c, rng)
		line("mkA", b2i(ok), pa)
		line("dA", b2i(ok), da)
		ok = MakeKey(pb, db, c, rng)
		line("mkB", b2i(ok), pb)
		line("dB", b2i(ok), db)
		line("vB", ValidPublicKey(pb, c), nil)
		s1, s2 := make([]byte, nb), make([]byte, nb)
		ok = SharedSecret(pb, da, s1, c, rng)
		line("ssAB", b2i(ok), s1)
		ok = SharedSecret(pa, db, s2, c, rng)
		line("ssBA", b2i(ok), s2)

		d, q := make([]byte, nb), make([]byte, 2*nb)
		rng.Fill(d)
		if i%16 == 5 {
			for j := range d {
				d[j] = 0xff
			}
		}
		if i%16 == 9 {
			clear(d)
		}
		ok = ComputePublicKey(d, q, c)
		line("cpk", b2i(ok), q)

		rp := make([]byte, 2*nb)
		rng.Fill(rp)
		line("vR", ValidPublicKey(rp, c), nil)
		pa[2*nb-1] ^= 1 << (i % 8)
		line("vT", ValidPublicKey(pa, c), nil)
		clear(s1)
		ok = SharedSecret(rp, d, s1, c, rng)
		line("ssR", b2i(ok), s1)

		ml := int(rng.next() % 300)
		msg := make([]byte, ml)
		rng.Fill(msg)
		dig := sha256Sum(msg)
		line("sha", ml, dig[:])

		kl := 1 + int(rng.next()%150)
		key := make([]byte, kl)
		rng.Fill(key)
		ml = int(rng.next() % 300)
		msg = make([]byte, ml)
		rng.Fill(msg)
		tag, ok := hmacSum(key, msg)
		line("hmac", b2i(ok), tag[:])

		var k16, blk [16]byte
		rng.Fill(k16[:])
		rng.Fill(blk[:])
		var sched AESKey
		sched.SetEncryptKey(&k16)
		sched.Encrypt(&blk, &blk)
		line("aes", 0, blk[:])
		ml = int(rng.next() % 200)
		msg = make([]byte, ml)
		rng.Fill(msg)
		mac := cmacSum(k16[:], msg)
		line("cmac", ml, mac[:])
	}
}

func TestAB(t *testing.T) {
	tc := os.Getenv("S31_TINYCRYPT")
	if tc == "" {
		tc = "../../ext/esp-idf-4dbfeca/components/bt/common/tinycrypt"
	}
	if _, err := os.Stat(filepath.Join(tc, "src/ecc.c")); err != nil {
		t.Skip("no tinycrypt at", tc)
	}
	cc, err := exec.LookPath("clang")
	if err != nil {
		t.Skip("no clang")
	}
	n := 2000
	if s := os.Getenv("AB_N"); s != "" {
		n, _ = strconv.Atoi(s)
	}
	dir := t.TempDir()
	// Stub headers for tinycrypt, as ESP-IDF builds it without an ECC
	// accelerator (software curves), P-192 on.
	for name, s := range map[string]string{
		"sdkconfig.h":          "#pragma once\n",
		"esp_tinycrypt_port.h": "#pragma once\n#include <stdbool.h>\n#include <stdint.h>\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	src := filepath.Join(dir, "abharness.c")
	if err := os.WriteFile(src, []byte(abHarness), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "abharness")
	args := []string{"-O2", "-DuECC_SUPPORTS_secp192r1=1", "-I", dir, "-I", filepath.Join(tc, "include"), "-o", bin, src}
	for _, f := range []string{"ecc.c", "ecc_dh.c", "sha256.c", "hmac.c", "aes_encrypt.c", "cmac_mode.c", "utils.c"} {
		args = append(args, filepath.Join(tc, "src", f))
	}
	if out, err := exec.Command(cc, args...).CombinedOutput(); err != nil {
		t.Fatalf("clang: %v\n%s", err, out)
	}
	const seed = 20261216
	cmd := exec.Command(bin, strconv.Itoa(seed), strconv.Itoa(n))
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	sc := bufio.NewScanner(stdout)
	lines, diffs := 0, 0
	counts := map[string]int{}
	fails := map[string]int{}
	abLines(seed, n, func(g string) {
		if !sc.Scan() {
			t.Fatalf("C ended at line %d", lines)
		}
		c := sc.Text()
		lines++
		tag := g[:indexByte(g, ' ')]
		counts[tag]++
		if v := g[len(tag)+1:]; len(v) > 0 && v[0] == '0' && tag[0] != 'v' && tag != "aes" && tag != "sha" && tag != "cmac" {
			fails[tag]++
		}
		if c != g {
			diffs++
			if diffs <= 10 {
				t.Errorf("line %d:\n  C  %s\n  Go %s", lines, c, g)
			}
		}
	})
	if sc.Scan() {
		t.Errorf("C has more lines than Go")
	}
	cmd.Wait()
	if diffs > 0 {
		t.Fatalf("%d of %d lines differ", diffs, lines)
	}
	t.Logf("%d iterations, %d lines equal; per kind %v; failed (as in C) %v", n, lines, counts, fails)
}

func indexByte(s string, b byte) int {
	for i := range len(s) {
		if s[i] == b {
			return i
		}
	}
	return -1
}

// abHarness is the C side: tinycrypt driven by the same random stream as
// abLines, one line per result.
const abHarness = `/* The C side of abtest_test.go: ESP-IDF's tinycrypt (C), driven by the
 * same deterministic random stream as the Go port, one hex line per
 * result. Built on the host with clang by the test, against the tinycrypt
 * sources it is pointed at (S31_TINYCRYPT).
 *
 *   abharness SEED COUNT
 */
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <tinycrypt/aes.h>
#include <tinycrypt/cmac_mode.h>
#include <tinycrypt/constants.h>
#include <tinycrypt/ecc.h>
#include <tinycrypt/ecc_dh.h>
#include <tinycrypt/hmac.h>
#include <tinycrypt/sha256.h>

static uint64_t state;

static uint64_t next(void) {
	uint64_t z = (state += 0x9e3779b97f4a7c15ULL);
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9ULL;
	z = (z ^ (z >> 27)) * 0x94d049bb133111ebULL;
	return z ^ (z >> 31);
}

static void fill(uint8_t *b, size_t n) {
	for (size_t i = 0; i < n; i++) b[i] = (uint8_t)next();
}

static int rng(uint8_t *dst, unsigned int size) {
	fill(dst, size);
	return 1;
}

static void hexline(const char *tag, int v, const uint8_t *b, size_t n) {
	printf("%s %d ", tag, v);
	for (size_t i = 0; i < n; i++) printf("%02x", b[i]);
	printf("\n");
}

int main(int argc, char **argv) {
	state = strtoull(argv[1], 0, 10);
	int count = atoi(argv[2]);
	uECC_set_rng(rng);
	for (int i = 0; i < count; i++) {
		uECC_Curve c = (i & 1) ? uECC_secp192r1() : uECC_secp256r1();
		int nb = (i & 1) ? 24 : 32;
		uint8_t pa[64], da[32], pb[64], db[32], s1[32], s2[32];
		int r;

		r = uECC_make_key(pa, da, c);
		hexline("mkA", r, pa, 2 * nb);
		hexline("dA", r, da, nb);
		r = uECC_make_key(pb, db, c);
		hexline("mkB", r, pb, 2 * nb);
		hexline("dB", r, db, nb);
		hexline("vB", uECC_valid_public_key(pb, c), 0, 0);
		r = uECC_shared_secret(pb, da, s1, c);
		hexline("ssAB", r, s1, nb);
		r = uECC_shared_secret(pa, db, s2, c);
		hexline("ssBA", r, s2, nb);

		/* A private key from the stream (sometimes out of range). */
		uint8_t d[32], q[64];
		fill(d, nb);
		if (i % 16 == 5) memset(d, 0xff, nb);
		if (i % 16 == 9) memset(d, 0, nb);
		memset(q, 0, sizeof q);
		r = uECC_compute_public_key(d, q, c);
		hexline("cpk", r, q, 2 * nb);

		/* Random bytes as a public key; A's key with y changed. */
		uint8_t rp[64];
		fill(rp, 2 * nb);
		hexline("vR", uECC_valid_public_key(rp, c), 0, 0);
		pa[2 * nb - 1] ^= 1 << (i % 8);
		hexline("vT", uECC_valid_public_key(pa, c), 0, 0);
		/* ECDH with whatever: garbage in, the same garbage out. */
		memset(s1, 0, sizeof s1);
		r = uECC_shared_secret(rp, d, s1, c);
		hexline("ssR", r, s1, nb);

		/* SHA-256 */
		uint8_t msg[400], key[160], dig[32];
		size_t ml = next() % 300;
		fill(msg, ml);
		struct tc_sha256_state_struct sh;
		tc_sha256_init(&sh);
		tc_sha256_update(&sh, msg, ml);
		tc_sha256_final(dig, &sh);
		hexline("sha", (int)ml, dig, 32);

		/* HMAC-SHA-256 */
		size_t kl = 1 + next() % 150;
		fill(key, kl);
		ml = next() % 300;
		fill(msg, ml);
		struct tc_hmac_state_struct hm;
		r = tc_hmac_set_key(&hm, key, kl);
		tc_hmac_init(&hm);
		tc_hmac_update(&hm, msg, ml);
		tc_hmac_final(dig, 32, &hm);
		hexline("hmac", r, dig, 32);

		/* AES-128, AES-CMAC */
		uint8_t k16[16], blk[16], tag[16];
		fill(k16, 16);
		fill(blk, 16);
		struct tc_aes_key_sched_struct sched;
		tc_aes128_set_encrypt_key(&sched, k16);
		tc_aes_encrypt(blk, blk, &sched);
		hexline("aes", 0, blk, 16);
		ml = next() % 200;
		fill(msg, ml);
		struct tc_cmac_struct cm;
		tc_cmac_setup(&cm, k16, &sched);
		tc_cmac_update(&cm, msg, ml);
		tc_cmac_final(tag, &cm);
		hexline("cmac", (int)ml, tag, 16);
	}
	return 0;
}
`
