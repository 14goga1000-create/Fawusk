package checksum

import (
	"bytes"
	stdmd5 "crypto/md5"
	stdsha256 "crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"hash/crc32"
	"hash/crc64"
	"math/rand"
	"strings"
	"testing"
)

func mustHex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatalf("bad test hex %q: %v", s, err)
	}
	return b
}

func TestSHA256Vectors(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  string
	}{
		{"empty", "", "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"},
		{"abc", "abc", "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"},
		{"two-block", "abcdbcdecdefdefgefghfghighijhijkijkljklmklmnlmnomnopnopq", "248d6a61d20638b8e5c026930c3e6039a33ce45964ff2167f6ecedd419db06c1"},
		{"quick-brown-fox", "The quick brown fox jumps over the lazy dog", "d7a8fbb307d7809469ca9abcb0082e4f8d5651e46d3cdb762d02d0bf37c9e592"},
		{"million-a", strings.Repeat("a", 1000000), "cdc76e5c9914fb9281a1c7e284d73e67f1809a48a497200e046d39ccc7112cd0"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := []byte(tc.input)
			want := mustHex(t, tc.want)
			got := Sum256(in)
			if !bytes.Equal(got[:], want) {
				t.Fatalf("Sum256 = %x, want %x", got, want)
			}
			h := NewSHA256()
			if n, err := h.Write(in); n != len(in) || err != nil {
				t.Fatalf("Write = (%d, %v), want (%d, nil)", n, err, len(in))
			}
			if got := h.Sum(nil); !bytes.Equal(got, want) {
				t.Fatalf("streaming Sum = %x, want %x", got, want)
			}
			if h.Size() != SHA256Size || h.BlockSize() != SHA256BlockSize {
				t.Fatalf("Size/BlockSize = %d/%d", h.Size(), h.BlockSize())
			}
		})
	}
}

func TestSHA256StreamingAndSumSemantics(t *testing.T) {
	h := NewSHA256()
	prefix := []byte("prefix:")
	h.Write([]byte("abc"))
	got := h.Sum(append([]byte(nil), prefix...))
	want := append(append([]byte(nil), prefix...), mustHex(t, "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad")...)
	if !bytes.Equal(got, want) {
		t.Fatalf("Sum(prefix) = %x, want %x", got, want)
	}
	// Sum must not change the state: a second call yields the same digest and
	// writing more data continues from "abc".
	if again := h.Sum(nil); !bytes.Equal(again, mustHex(t, "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad")) {
		t.Fatalf("second Sum = %x", again)
	}
	h.Write([]byte("def"))
	wantABCDEF := Sum256([]byte("abcdef"))
	if got := h.Sum(nil); !bytes.Equal(got, wantABCDEF[:]) {
		t.Fatalf("continued digest = %x, want %x", got, wantABCDEF)
	}
	h.Reset()
	wantEmpty := Sum256(nil)
	if got := h.Sum(nil); !bytes.Equal(got, wantEmpty[:]) {
		t.Fatalf("after Reset Sum = %x, want empty digest", got)
	}
	// A Reset state can absorb new data cleanly.
	h.Write([]byte("abc"))
	wantABC := Sum256([]byte("abc"))
	if got := h.Sum(nil); !bytes.Equal(got, wantABC[:]) {
		t.Fatalf("after Reset+Write Sum = %x", got)
	}
}

func TestMD5Vectors(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  string
	}{
		{"empty", "", "d41d8cd98f00b204e9800998ecf8427e"},
		{"a", "a", "0cc175b9c0f1b6a831c399e269772661"},
		{"abc", "abc", "900150983cd24fb0d6963f7d28e17f72"},
		{"message-digest", "message digest", "f96b697d7cb7938d525a2f31aaf161d0"},
		{"alphabet", "abcdefghijklmnopqrstuvwxyz", "c3fcd3d76192e4007dfb496cca67e13b"},
		{"alnum", "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789", "d174ab98d277d9f5a5611c2c9f419d9f"},
		{"digits", "12345678901234567890123456789012345678901234567890123456789012345678901234567890", "57edf4a22be3c955ac49da2e2107b67a"},
		{"million-a", strings.Repeat("a", 1000000), "7707d6ae4e027c70eea2a935c2296f21"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := []byte(tc.input)
			want := mustHex(t, tc.want)
			got := SumMD5(in)
			if !bytes.Equal(got[:], want) {
				t.Fatalf("SumMD5 = %x, want %x", got, want)
			}
			h := NewMD5()
			if n, err := h.Write(in); n != len(in) || err != nil {
				t.Fatalf("Write = (%d, %v), want (%d, nil)", n, err, len(in))
			}
			if got := h.Sum(nil); !bytes.Equal(got, want) {
				t.Fatalf("streaming Sum = %x, want %x", got, want)
			}
		})
	}
}

func TestMD5StreamingAndSumSemantics(t *testing.T) {
	h := NewMD5()
	h.Write([]byte("abc"))
	first := h.Sum([]byte{1, 2})
	if !bytes.Equal(first[:2], []byte{1, 2}) || !bytes.Equal(first[2:], mustHex(t, "900150983cd24fb0d6963f7d28e17f72")) {
		t.Fatalf("Sum(prefix) = %x", first)
	}
	h.Write([]byte("def"))
	wantABCDEF := SumMD5([]byte("abcdef"))
	if got := h.Sum(nil); !bytes.Equal(got, wantABCDEF[:]) {
		t.Fatalf("continued digest = %x, want %x", got, wantABCDEF)
	}
	h.Reset()
	wantEmpty := SumMD5(nil)
	if got := h.Sum(nil); !bytes.Equal(got, wantEmpty[:]) {
		t.Fatalf("after Reset Sum = %x, want empty digest", got)
	}
}

func randomBytes(rng *rand.Rand, n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(rng.Intn(256))
	}
	return b
}

// writeChunks feeds data to w in pseudo-random chunk sizes, including chunk
// sizes larger than the internal block.
func writeChunks(rng *rand.Rand, w interface{ Write([]byte) (int, error) }, data []byte) {
	for len(data) > 0 {
		var n int
		switch rng.Intn(4) {
		case 0:
			n = 1
		case 1:
			n = rng.Intn(8) + 1
		case 2:
			n = rng.Intn(130) + 1
		default:
			n = rng.Intn(3000) + 1
		}
		if n > len(data) {
			n = len(data)
		}
		if got, err := w.Write(data[:n]); got != n || err != nil {
			panic("writeChunks: short write")
		}
		data = data[n:]
	}
}

func TestSHA256AndMD5RandomizedAgainstStdlib(t *testing.T) {
	rng := rand.New(rand.NewSource(0x5eed))
	sizes := []int{0, 1, 2, 3, 7, 8, 15, 16, 31, 32, 55, 56, 57, 63, 64, 65, 100, 119, 120, 121, 127, 128, 129, 255, 256, 257, 511, 512, 1000, 4096, 10000}
	for _, size := range sizes {
		data := randomBytes(rng, size)
		wantSHA := stdsha256.Sum256(data)
		sh := NewSHA256()
		writeChunks(rng, sh, data)
		if got := sh.Sum(nil); !bytes.Equal(got, wantSHA[:]) {
			t.Fatalf("SHA256 size %d: streaming = %x, stdlib = %x", size, got, wantSHA)
		}
		if got := Sum256(data); got != wantSHA {
			t.Fatalf("SHA256 size %d: Sum256 = %x, stdlib = %x", size, got, wantSHA)
		}

		wantMD5 := stdmd5.Sum(data)
		mh := NewMD5()
		writeChunks(rng, mh, data)
		if got := mh.Sum(nil); !bytes.Equal(got, wantMD5[:]) {
			t.Fatalf("MD5 size %d: streaming = %x, stdlib = %x", size, got, wantMD5)
		}
		if got := SumMD5(data); got != wantMD5 {
			t.Fatalf("MD5 size %d: SumMD5 = %x, stdlib = %x", size, got, wantMD5)
		}

		// Byte-at-a-time for smaller inputs.
		if size <= 257 {
			sh.Reset()
			mh.Reset()
			for i := range data {
				sh.Write(data[i : i+1])
				mh.Write(data[i : i+1])
			}
			if got := sh.Sum(nil); !bytes.Equal(got, wantSHA[:]) {
				t.Fatalf("SHA256 size %d byte-wise = %x, stdlib = %x", size, got, wantSHA)
			}
			if got := mh.Sum(nil); !bytes.Equal(got, wantMD5[:]) {
				t.Fatalf("MD5 size %d byte-wise = %x, stdlib = %x", size, got, wantMD5)
			}
		}
	}
}

func TestCRC32KnownVectors(t *testing.T) {
	if got := CRC32IEEE([]byte("123456789")); got != 0xcbf43926 {
		t.Fatalf("CRC32IEEE(123456789) = %#08x, want 0xcbf43926", got)
	}
	if got := CRC32C([]byte("123456789")); got != 0xe3069283 {
		t.Fatalf("CRC32C(123456789) = %#08x, want 0xe3069283", got)
	}
	if got := CRC32IEEE([]byte("The quick brown fox jumps over the lazy dog")); got != 0x414fa339 {
		t.Fatalf("CRC32IEEE(fox) = %#08x, want 0x414fa339", got)
	}
	if got := CRC32IEEE(nil); got != 0 {
		t.Fatalf("CRC32IEEE(nil) = %#08x, want 0", got)
	}
	if got := CRC32C(nil); got != 0 {
		t.Fatalf("CRC32C(nil) = %#08x, want 0", got)
	}
}

func TestCRC32RandomizedAndStreaming(t *testing.T) {
	rng := rand.New(rand.NewSource(0xc3c3))
	castagnoliTable := crc32.MakeTable(crc32.Castagnoli)
	sizes := []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 15, 16, 17, 31, 32, 33, 63, 64, 65, 100, 255, 256, 1000, 4099}
	for _, size := range sizes {
		data := randomBytes(rng, size)
		wantIEEE := crc32.ChecksumIEEE(data)
		wantC := crc32.Checksum(data, castagnoliTable)
		if got := CRC32IEEE(data); got != wantIEEE {
			t.Fatalf("CRC32IEEE size %d = %#08x, want %#08x", size, got, wantIEEE)
		}
		if got := CRC32C(data); got != wantC {
			t.Fatalf("CRC32C size %d = %#08x, want %#08x", size, got, wantC)
		}
		// Incremental update helper.
		split := rng.Intn(size + 1)
		if got := CRC32IEEEUpdate(CRC32IEEE(data[:split]), data[split:]); got != wantIEEE {
			t.Fatalf("CRC32IEEEUpdate size %d = %#08x, want %#08x", size, got, wantIEEE)
		}
		if got := CRC32CUpdate(CRC32C(data[:split]), data[split:]); got != wantC {
			t.Fatalf("CRC32CUpdate size %d = %#08x, want %#08x", size, got, wantC)
		}

		// Streaming with random chunk sizes, plus Sum not mutating state.
		for _, cfg := range []struct {
			name string
			want uint32
			mk   func() *CRC32Hash
		}{
			{"ieee", wantIEEE, NewCRC32IEEE},
			{"castagnoli", wantC, NewCRC32C},
		} {
			h := cfg.mk()
			writeChunks(rng, h, data)
			if got := h.Sum32(); got != cfg.want {
				t.Fatalf("%s streaming size %d = %#08x, want %#08x", cfg.name, size, got, cfg.want)
			}
			var be [4]byte
			binary.BigEndian.PutUint32(be[:], cfg.want)
			if got := h.Sum([]byte("x")); !bytes.Equal(got, append([]byte("x"), be[:]...)) {
				t.Fatalf("%s Sum = %x, want %x", cfg.name, got, append([]byte("x"), be[:]...))
			}
			if got := h.Sum32(); got != cfg.want {
				t.Fatalf("%s Sum32 changed state: %#08x vs %#08x", cfg.name, got, cfg.want)
			}
			h.Reset()
			if got := h.Sum32(); got != 0 {
				t.Fatalf("%s after Reset = %#08x, want 0", cfg.name, got)
			}
		}
	}
}

func TestCRC64KnownVectors(t *testing.T) {
	// ECMA-182 polynomial with the all-ones init/final inversion used by Go's
	// hash/crc64 (the CRC-64/XZ check value).
	if got := CRC64ECMA([]byte("123456789")); got != 0x995dc9bbdf1939fa {
		t.Fatalf("CRC64ECMA(123456789) = %#016x, want 0x995dc9bbdf1939fa", got)
	}
	if got := CRC64ECMA(nil); got != 0 {
		t.Fatalf("CRC64ECMA(nil) = %#016x, want 0", got)
	}
}

func TestCRC64RandomizedAndStreaming(t *testing.T) {
	rng := rand.New(rand.NewSource(0xc64))
	ecma := crc64.MakeTable(crc64.ECMA)
	sizes := []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 15, 16, 17, 31, 32, 33, 63, 64, 65, 100, 255, 256, 1000, 4099}
	for _, size := range sizes {
		data := randomBytes(rng, size)
		want := crc64.Checksum(data, ecma)
		if got := CRC64ECMA(data); got != want {
			t.Fatalf("CRC64ECMA size %d = %#016x, want %#016x", size, got, want)
		}
		split := rng.Intn(size + 1)
		if got := CRC64ECMAUpdate(CRC64ECMA(data[:split]), data[split:]); got != want {
			t.Fatalf("CRC64ECMAUpdate size %d = %#016x, want %#016x", size, got, want)
		}
		h := NewCRC64ECMA()
		writeChunks(rng, h, data)
		if got := h.Sum64(); got != want {
			t.Fatalf("streaming CRC64 size %d = %#016x, want %#016x", size, got, want)
		}
		var be [8]byte
		binary.BigEndian.PutUint64(be[:], want)
		if got := h.Sum([]byte("x")); !bytes.Equal(got, append([]byte("x"), be[:]...)) {
			t.Fatalf("CRC64 Sum = %x, want big-endian %x", got, be)
		}
		if got := h.Sum64(); got != want {
			t.Fatalf("CRC64 Sum64 changed state: %#016x vs %#016x", got, want)
		}
		h.Reset()
		if got := h.Sum64(); got != 0 {
			t.Fatalf("CRC64 after Reset = %#016x, want 0", got)
		}
	}
}

// fillXXHTestBuffer reproduces xxHash's sanity-check buffer so the official
// XXH64 test vectors from cli/xsum_sanity_check.c can be applied verbatim.
func fillXXHTestBuffer(buf []byte) {
	const (
		prime32 = uint64(2654435761)
		prime64 = uint64(11400714785074694797)
	)
	byteGen := prime32
	for i := range buf {
		buf[i] = byte(byteGen >> 56)
		byteGen *= prime64
	}
}

func TestXXH64KnownVectors(t *testing.T) {
	stringCases := []struct {
		in   string
		seed uint64
		want uint64
	}{
		{"", 0, 0xef46db3751d8e999},
		{"a", 0, 0xd24ec4f1a98c6e5b},
		{"abc", 0, 0x44bc2cf5ad770999},
		{"Nobody inspects the spammish repetition", 0, 0xfbcea83c8a378bf1},
	}
	for _, tc := range stringCases {
		if got := XXH64([]byte(tc.in), tc.seed); got != tc.want {
			t.Errorf("XXH64(%q, %d) = %#016x, want %#016x", tc.in, tc.seed, got, tc.want)
		}
	}

	// Official xxHash sanity vectors (len, seed, expected).
	const prime32 = uint64(2654435761)
	vectors := []struct {
		length int
		seed   uint64
		want   uint64
	}{
		{0, 0, 0xEF46DB3751D8E999},
		{0, prime32, 0xAC75FDA2929B17EF},
		{1, 0, 0xE934A84ADB052768},
		{1, prime32, 0x5014607643A9B4C3},
		{4, 0, 0x9136A0DCA57457EE},
		{14, 0, 0x8282DCC4994E35C8},
		{14, prime32, 0xC3BD6BF63DEB6DF0},
		{222, 0, 0xB641AE8CB691C174},
		{222, prime32, 0x20CB8AB7AE10C14A},
	}
	full := make([]byte, 2367)
	fillXXHTestBuffer(full)
	for _, v := range vectors {
		data := full[:v.length]
		if got := XXH64(data, v.seed); got != v.want {
			t.Errorf("XXH64 sanity len=%d seed=%d = %#016x, want %#016x", v.length, v.seed, got, v.want)
			continue
		}
		// Streaming in one call.
		h := NewXXH64(v.seed)
		if n, err := h.Write(data); n != len(data) || err != nil {
			t.Fatalf("Write = (%d, %v)", n, err)
		}
		if got := h.Sum64(); got != v.want {
			t.Errorf("XXH64 streaming len=%d seed=%d = %#016x, want %#016x", v.length, v.seed, got, v.want)
		}
		// Streaming byte by byte, Sum must not mutate state.
		h.Reset()
		for i := range data {
			h.Write(data[i : i+1])
		}
		if got := h.Sum64(); got != v.want {
			t.Errorf("XXH64 byte-wise len=%d seed=%d = %#016x, want %#016x", v.length, v.seed, got, v.want)
		}
		if got := h.Sum64(); got != v.want {
			t.Errorf("XXH64 second Sum64 len=%d seed=%d = %#016x, want %#016x", v.length, v.seed, got, v.want)
		}
		var be [8]byte
		binary.BigEndian.PutUint64(be[:], v.want)
		if got := h.Sum([]byte("x")); !bytes.Equal(got, append([]byte("x"), be[:]...)) {
			t.Errorf("XXH64 Sum = %x, want %x", got, be)
		}
		// Reset restores the seed, not zero.
		h.Reset()
		if got := h.Sum64(); got != XXH64(nil, v.seed) {
			t.Errorf("XXH64 after Reset = %#016x, want %#016x", got, XXH64(nil, v.seed))
		}
	}
}

func TestXXH64RandomChunksAndSeeds(t *testing.T) {
	rng := rand.New(rand.NewSource(0x64))
	seeds := []uint64{0, 1, 2654435761, 0xffffffffffffffff, 0x0123456789abcdef}
	sizes := []int{0, 1, 2, 3, 4, 5, 7, 8, 9, 15, 16, 17, 23, 24, 25, 31, 32, 33, 39, 40, 47, 48, 63, 64, 65, 95, 96, 97, 127, 128, 129, 255, 256, 257, 1000, 4097}
	for _, seed := range seeds {
		for _, size := range sizes {
			data := randomBytes(rng, size)
			want := XXH64(data, seed)
			h := NewXXH64(seed)
			writeChunks(rng, h, data)
			if got := h.Sum64(); got != want {
				t.Fatalf("XXH64 seed=%#x size=%d: streaming = %#016x, one-shot = %#016x", seed, size, got, want)
			}
		}
	}
}

var (
	sinkBytes    []byte
	sinkDigest   [32]byte
	sinkDigest16 [16]byte
	sink32       uint32
	sink64       uint64
)

func benchInput() []byte {
	data := make([]byte, 64<<10)
	for i := range data {
		data[i] = byte(i*31 + 7)
	}
	return data
}

func BenchmarkSHA256(b *testing.B) {
	data := benchInput()
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sinkDigest = Sum256(data)
	}
}

func BenchmarkSHA256Streaming1K(b *testing.B) {
	data := benchInput()
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		h := NewSHA256()
		for p := data; len(p) > 0; {
			n := 1024
			if n > len(p) {
				n = len(p)
			}
			h.Write(p[:n])
			p = p[n:]
		}
		sinkBytes = h.Sum(nil)
	}
}

func BenchmarkMD5(b *testing.B) {
	data := benchInput()
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sinkDigest16 = SumMD5(data)
	}
}

func BenchmarkCRC32IEEE(b *testing.B) {
	data := benchInput()
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sink32 = CRC32IEEE(data)
	}
}

func BenchmarkCRC32C(b *testing.B) {
	data := benchInput()
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sink32 = CRC32C(data)
	}
}

func BenchmarkCRC64ECMA(b *testing.B) {
	data := benchInput()
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sink64 = CRC64ECMA(data)
	}
}

func BenchmarkXXH64(b *testing.B) {
	data := benchInput()
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sink64 = XXH64(data, 0)
	}
}

func BenchmarkXXH64Streaming(b *testing.B) {
	data := benchInput()
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		h := NewXXH64(0)
		h.Write(data)
		sinkBytes = h.Sum(nil)
	}
}
