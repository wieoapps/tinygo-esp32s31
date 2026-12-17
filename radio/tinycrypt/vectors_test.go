// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

package tinycrypt

// Official test vectors: NIST CAVP (testdata/, see testdata/README),
// FIPS-197, RFC 4231 and RFC 4493.

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"os"
	"strconv"
	"strings"
	"testing"
)

// rspRecord is one record of a CAVP .rsp file: its fields, and the
// [section] it is in.
type rspRecord struct {
	section string
	f       map[string]string
}

func (r rspRecord) hex(t *testing.T, k string) []byte {
	t.Helper()
	s, ok := r.f[k]
	if !ok {
		t.Fatalf("no %s in %v", k, r.f)
	}
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatalf("%s: %v", k, err)
	}
	return b
}

func (r rspRecord) int(t *testing.T, k string) int {
	t.Helper()
	n, err := strconv.Atoi(r.f[k])
	if err != nil {
		t.Fatalf("%s: %v", k, err)
	}
	return n
}

func readRsp(t *testing.T, name string) []rspRecord {
	t.Helper()
	f, err := os.Open("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var recs []rspRecord
	var cur map[string]string
	section := ""
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	flush := func() {
		if cur != nil {
			recs = append(recs, rspRecord{section, cur})
			cur = nil
		}
	}
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		switch {
		case l == "":
			flush()
		case strings.HasPrefix(l, "#"):
		case strings.HasPrefix(l, "["):
			flush()
			section = strings.Trim(l, "[] ")
		default:
			k, v, ok := strings.Cut(l, "=")
			if !ok {
				continue
			}
			if cur == nil {
				cur = map[string]string{}
			}
			cur[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	flush()
	if len(recs) == 0 {
		t.Fatalf("%s: no records", name)
	}
	return recs
}

func unhex(s string) []byte {
	b, err := hex.DecodeString(strings.ReplaceAll(s, " ", ""))
	if err != nil {
		panic(err)
	}
	return b
}

func sha256Sum(msg []byte) [32]byte {
	var s SHA256
	var d [32]byte
	s.Init()
	s.Update(msg)
	s.Final(&d)
	return d
}

func TestSHA256CAVP(t *testing.T) {
	n := 0
	for _, file := range []string{"SHA256ShortMsg.rsp", "SHA256LongMsg.rsp"} {
		for _, r := range readRsp(t, file) {
			if _, ok := r.f["Len"]; !ok {
				continue
			}
			msg := r.hex(t, "Msg")[:r.int(t, "Len")/8]
			want := r.hex(t, "MD")
			if d := sha256Sum(msg); !bytes.Equal(d[:], want) {
				t.Errorf("%s Len=%d: got %x, want %x", file, len(msg)*8, d, want)
			}
			// The same message in uneven pieces.
			var s SHA256
			var d [32]byte
			s.Init()
			for m, step := msg, 1; len(m) > 0; step = step*3 + 1 {
				k := min(step, len(m))
				s.Update(m[:k])
				m = m[k:]
			}
			s.Final(&d)
			if !bytes.Equal(d[:], want) {
				t.Errorf("%s Len=%d in pieces: got %x", file, len(msg)*8, d)
			}
			n++
		}
	}
	t.Logf("%d messages", n)
}

// The CAVP Monte Carlo test (SHAVS 6.4).
func TestSHA256Monte(t *testing.T) {
	recs := readRsp(t, "SHA256Monte.rsp")
	seed := recs[0].hex(t, "Seed")
	n := 0
	for _, r := range recs[1:] {
		want := r.hex(t, "MD")
		md := [3][]byte{seed, seed, seed}
		for i := 3; i < 1003; i++ {
			msg := append(append(append([]byte{}, md[0]...), md[1]...), md[2]...)
			d := sha256Sum(msg)
			md[0], md[1], md[2] = md[1], md[2], d[:]
		}
		if !bytes.Equal(md[2], want) {
			t.Fatalf("COUNT=%s: got %x, want %x", r.f["COUNT"], md[2], want)
		}
		seed = md[2]
		n++
	}
	t.Logf("%d checkpoints", n)
}

func hmacSum(key, msg []byte) ([32]byte, bool) {
	var h HMAC
	var tag [32]byte
	if !h.SetKey(key) {
		return tag, false
	}
	h.Init()
	h.Update(msg)
	h.Final(&tag)
	return tag, true
}

func TestHMACRFC4231(t *testing.T) {
	aa := bytes.Repeat([]byte{0xaa}, 131)
	cases := []struct {
		key, data []byte
		mac       string
	}{
		{bytes.Repeat([]byte{0x0b}, 20), []byte("Hi There"), "b0344c61d8db38535ca8afceaf0bf12b881dc200c9833da726e9376c2e32cff7"},
		{[]byte("Jefe"), []byte("what do ya want for nothing?"), "5bdcc146bf60754e6a042426089575c75a003f089d2739839dec58b964ec3843"},
		{bytes.Repeat([]byte{0xaa}, 20), bytes.Repeat([]byte{0xdd}, 50), "773ea91e36800e46854db8ebd09181a72959098b3ef8c122d9635514ced565fe"},
		{unhex("0102030405060708090a0b0c0d0e0f10111213141516171819"), bytes.Repeat([]byte{0xcd}, 50), "82558a389a443c0ea4cc819899f2083a85f0faa3e578f8077a2e3ff46729665b"},
		{bytes.Repeat([]byte{0x0c}, 20), []byte("Test With Truncation"), "a3b6167473100ee06e0c796c2955552b"},
		{aa, []byte("Test Using Larger Than Block-Size Key - Hash Key First"), "60e431591ee0b67f0d8a26aacbf5b77f8e0bc6213728c5140546040f0ee37f54"},
		{aa, []byte("This is a test using a larger than block-size key and a larger than block-size data. The key needs to be hashed before being used by the HMAC algorithm."), "9b09ffa71b942fcb27635fbcd5b0e944bfdc63644f0713938a7f51535c3a35e2"},
	}
	for i, c := range cases {
		tag, ok := hmacSum(c.key, c.data)
		want := unhex(c.mac)
		if !ok || !bytes.Equal(tag[:len(want)], want) {
			t.Errorf("test case %d: got %x, want %x", i+1, tag, want)
		}
	}
	if _, ok := hmacSum(nil, []byte("x")); ok {
		t.Error("an empty key was accepted (tinycrypt refuses it)")
	}
}

func TestHMACCAVP(t *testing.T) {
	n := 0
	for _, r := range readRsp(t, "HMAC-SHA256.rsp") {
		key, msg, want := r.hex(t, "Key"), r.hex(t, "Msg"), r.hex(t, "Mac")
		if len(key) != r.int(t, "Klen") || len(want) != r.int(t, "Tlen") {
			t.Fatalf("Count=%s: lengths don't match", r.f["Count"])
		}
		tag, ok := hmacSum(key, msg)
		if !ok || !bytes.Equal(tag[:len(want)], want) {
			t.Errorf("Count=%s Klen=%d: got %x, want %x", r.f["Count"], len(key), tag[:len(want)], want)
		}
		n++
	}
	t.Logf("%d MACs", n)
}

func aesEncrypt(key, pt []byte) [16]byte {
	var s AESKey
	var out [16]byte
	s.SetEncryptKey((*[16]byte)(key))
	s.Encrypt(&out, (*[16]byte)(pt))
	return out
}

func TestAESFIPS197(t *testing.T) {
	// Appendix B and appendix C.1.
	for _, c := range []struct{ key, pt, ct string }{
		{"2b7e151628aed2a6abf7158809cf4f3c", "3243f6a8885a308d313198a2e0370734", "3925841d02dc09fbdc118597196a0b32"},
		{"000102030405060708090a0b0c0d0e0f", "00112233445566778899aabbccddeeff", "69c4e0d86a7b0430d8cdb78070b4c55a"},
	} {
		if got := aesEncrypt(unhex(c.key), unhex(c.pt)); !bytes.Equal(got[:], unhex(c.ct)) {
			t.Errorf("key %s: got %x, want %s", c.key, got, c.ct)
		}
	}
	// In place.
	var s AESKey
	b := [16]byte(unhex("00112233445566778899aabbccddeeff"))
	s.SetEncryptKey((*[16]byte)(unhex("000102030405060708090a0b0c0d0e0f")))
	s.Encrypt(&b, &b)
	if !bytes.Equal(b[:], unhex("69c4e0d86a7b0430d8cdb78070b4c55a")) {
		t.Errorf("in place: %x", b)
	}
}

func TestAESCAVP(t *testing.T) {
	n := 0
	for _, file := range []string{"ECBGFSbox128.rsp", "ECBKeySbox128.rsp", "ECBVarKey128.rsp", "ECBVarTxt128.rsp"} {
		for _, r := range readRsp(t, file) {
			if r.section != "ENCRYPT" {
				continue
			}
			got := aesEncrypt(r.hex(t, "KEY"), r.hex(t, "PLAINTEXT"))
			if want := r.hex(t, "CIPHERTEXT"); !bytes.Equal(got[:], want) {
				t.Errorf("%s COUNT=%s: got %x, want %x", file, r.f["COUNT"], got, want)
			}
			n++
		}
	}
	t.Logf("%d blocks", n)
}

func cmacSum(key, msg []byte) [16]byte {
	var s CMAC
	var tag [16]byte
	s.Setup((*[16]byte)(key))
	s.Update(msg)
	s.Final(&tag)
	return tag
}

func TestCMACRFC4493(t *testing.T) {
	key := unhex("2b7e151628aed2a6abf7158809cf4f3c")
	var s CMAC
	s.Setup((*[16]byte)(key))
	if !bytes.Equal(s.k1[:], unhex("fbeed618357133667c85e08f7236a8de")) || !bytes.Equal(s.k2[:], unhex("f7ddac306ae266ccf90bc11ee46d513b")) {
		t.Errorf("subkeys: K1 %x K2 %x", s.k1, s.k2)
	}
	m := unhex("6bc1bee22e409f96e93d7e117393172aae2d8a571e03ac9c9eb76fac45af8e5130c81c46a35ce411e5fbc1191a0a52eff69f2445df4f9b17ad2b417be66c3710")
	for _, c := range []struct {
		n   int
		mac string
	}{
		{0, "bb1d6929e95937287fa37d129b756746"},
		{16, "070a16b46b4d4144f79bdd9dd04a287c"},
		{40, "dfa66747de9ae63030ca32611497c827"},
		{64, "51f0bebf7e3b9d92fc49741779363cfe"},
	} {
		if got := cmacSum(key, m[:c.n]); !bytes.Equal(got[:], unhex(c.mac)) {
			t.Errorf("len %d: got %x, want %s", c.n, got, c.mac)
		}
		// In two pieces, where the second doesn't end on the first
		// block's boundary (see CMAC.Update: tinycrypt's quirk).
		if c.n < 32 {
			continue
		}
		var s CMAC
		var tag [16]byte
		s.Setup((*[16]byte)(key))
		s.Update(m[:3])
		s.Update(m[3:c.n])
		s.Final(&tag)
		if !bytes.Equal(tag[:], unhex(c.mac)) {
			t.Errorf("len %d in pieces: got %x", c.n, tag)
		}
	}
}

func TestCMACCAVP(t *testing.T) {
	n := 0
	for _, r := range readRsp(t, "CMACGenAES128.rsp") {
		msg := r.hex(t, "Msg")[:r.int(t, "Mlen")]
		want := r.hex(t, "Mac")
		got := cmacSum(r.hex(t, "Key"), msg)
		if !bytes.Equal(got[:len(want)], want) {
			t.Errorf("Count=%s Mlen=%d: got %x, want %x", r.f["Count"], len(msg), got[:len(want)], want)
		}
		n++
	}
	t.Logf("%d MACs", n)
}

// detRNG is a deterministic RNG for the tests (splitmix64), the same
// stream as the C harness's (abHarness).
type detRNG struct{ s *uint64 }

func (r detRNG) next() uint64 {
	*r.s += 0x9e3779b97f4a7c15
	z := *r.s
	z = (z ^ z>>30) * 0xbf58476d1ce4e5b9
	z = (z ^ z>>27) * 0x94d049bb133111eb
	return z ^ z>>31
}

func (r detRNG) Fill(b []byte) bool {
	for i := range b {
		b[i] = byte(r.next())
	}
	return true
}

func newRNG(seed uint64) detRNG { return detRNG{&seed} }

func curveOf(t *testing.T, section string) *Curve {
	switch section {
	case "P-192":
		return P192()
	case "P-256":
		return P256()
	}
	t.Fatalf("curve %q", section)
	return nil
}

// fixed is v left-padded to n bytes; false if it doesn't fit.
func fixed(v []byte, n int) ([]byte, bool) {
	for len(v) > n && v[0] == 0 {
		v = v[1:]
	}
	if len(v) > n {
		return nil, false
	}
	return append(make([]byte, n-len(v)), v...), true
}

func unhexOdd(t *testing.T, r rspRecord, k string) []byte {
	s := r.f[k]
	if len(s)%2 == 1 {
		s = "0" + s
	}
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// NIST CAVS 14.1 ECC CDH primitive (SP 800-56A 5.7.1.2): d*G = Q (the
// public key) and the shared x, with tinycrypt's checks on the way, as
// btosi.go uses them.
func TestECDHCAVS(t *testing.T) {
	rng := newRNG(1)
	n := 0
	for _, r := range readRsp(t, "KAS_ECC_CDH_PrimitiveTest.txt") {
		c := curveOf(t, r.section)
		nb := c.Bytes()
		d, _ := fixed(r.hex(t, "dIUT"), nb)
		qx, _ := fixed(r.hex(t, "QCAVSx"), nb)
		qy, _ := fixed(r.hex(t, "QCAVSy"), nb)
		ix, _ := fixed(r.hex(t, "QIUTx"), nb)
		iy, _ := fixed(r.hex(t, "QIUTy"), nb)
		z, _ := fixed(r.hex(t, "ZIUT"), nb)
		pub := make([]byte, 2*nb)
		if !ComputePublicKey(d, pub, c) || !bytes.Equal(pub, append(ix, iy...)) {
			t.Errorf("%s COUNT=%s: public key %x, want %x%x", r.section, r.f["COUNT"], pub, ix, iy)
		}
		peer := append(qx, qy...)
		if v := ValidPublicKey(peer, c); v != 0 {
			t.Errorf("%s COUNT=%s: peer key rejected (%d)", r.section, r.f["COUNT"], v)
		}
		secret := make([]byte, nb)
		if !SharedSecret(peer, d, secret, c, rng) || !bytes.Equal(secret, z) {
			t.Errorf("%s COUNT=%s: Z %x, want %x", r.section, r.f["COUNT"], secret, z)
		}
		// The IUT's own public key must validate too.
		if v := ValidPublicKey(pub, c); v != 0 {
			t.Errorf("%s COUNT=%s: own key rejected (%d)", r.section, r.f["COUNT"], v)
		}
		n++
	}
	t.Logf("%d vectors (P-192 and P-256)", n)
}

// NIST CAVS 11.0 PKV (FIPS 186-3 public key validation).
func TestPublicKeyValidationCAVS(t *testing.T) {
	n := 0
	for _, r := range readRsp(t, "PKV.rsp") {
		c := curveOf(t, r.section)
		nb := c.Bytes()
		wantOK := strings.HasPrefix(r.f["Result"], "P")
		x, okx := fixed(unhexOdd(t, r, "Qx"), nb)
		y, oky := fixed(unhexOdd(t, r, "Qy"), nb)
		gotOK := false
		v := 99
		if okx && oky {
			// A coordinate that fits in the field's bytes: tinycrypt
			// decides (one that doesn't can't even be sent).
			v = ValidPublicKey(append(x, y...), c)
			gotOK = v == 0
		}
		if gotOK != wantOK {
			t.Errorf("%s Qx=%s: got %d, want %s", r.section, r.f["Qx"], v, r.f["Result"])
		}
		n++
	}
	t.Logf("%d keys", n)
}

func TestValidPublicKeyEdges(t *testing.T) {
	for _, c := range []*Curve{P192(), P256()} {
		nb := c.Bytes()
		g := make([]byte, 2*nb)
		nativeToBytes(g, nb, c.g[:])
		nativeToBytes(g[nb:], nb, c.g[c.numWords:])
		if v := ValidPublicKey(g, c); v != -4 {
			t.Errorf("%d: the generator gave %d, want -4", nb, v)
		}
		if v := ValidPublicKey(make([]byte, 2*nb), c); v != -1 {
			t.Errorf("%d: zero gave %d, want -1", nb, v)
		}
		p := make([]byte, 2*nb)
		nativeToBytes(p, nb, c.p[:])
		copy(p[nb:], g[nb:])
		if v := ValidPublicKey(p, c); v != -2 {
			t.Errorf("%d: x = p gave %d, want -2", nb, v)
		}
		g[2*nb-1] ^= 1
		if v := ValidPublicKey(g, c); v != -3 {
			t.Errorf("%d: G with y+-1 gave %d, want -3", nb, v)
		}
	}
}

// Two key pairs from MakeKey agree on their shared secret.
func TestMakeKeyAgreement(t *testing.T) {
	rng := newRNG(7)
	for _, c := range []*Curve{P192(), P256()} {
		nb := c.Bytes()
		for range 50 {
			pa, da := make([]byte, 2*nb), make([]byte, nb)
			pb, db := make([]byte, 2*nb), make([]byte, nb)
			if !MakeKey(pa, da, c, rng) || !MakeKey(pb, db, c, rng) {
				t.Fatal("MakeKey failed")
			}
			if ValidPublicKey(pa, c) != 0 || ValidPublicKey(pb, c) != 0 {
				t.Fatal("a made key isn't valid")
			}
			sa, sb := make([]byte, nb), make([]byte, nb)
			if !SharedSecret(pb, da, sa, c, rng) || !SharedSecret(pa, db, sb, c, rng) || !bytes.Equal(sa, sb) {
				t.Fatalf("%d: secrets differ: %x %x", nb, sa, sb)
			}
			chk := make([]byte, 2*nb)
			if !ComputePublicKey(da, chk, c) || !bytes.Equal(chk, pa) {
				t.Fatalf("%d: ComputePublicKey disagrees with MakeKey", nb)
			}
		}
	}
}
