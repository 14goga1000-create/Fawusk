package encode

import (
	"math/rand"
	"testing"
)

var (
	benchSinkBytes []byte
	benchSinkStr   string
	benchSinkU64   uint64
	benchSinkInt   int
)

func benchBytes() []byte {
	rng := rand.New(rand.NewSource(1))
	b := make([]byte, 64<<10)
	for i := range b {
		b[i] = byte(rng.Intn(256))
	}
	return b
}

func benchText() string {
	b := benchBytes()
	// Restrict to ASCII letters so Base64/hex decoding benchmarks do real work
	// on valid input.
	out := make([]byte, len(b))
	for i, v := range b {
		out[i] = 'a' + v%26
	}
	return string(out)
}

func BenchmarkBase64Encode(b *testing.B) {
	src := benchBytes()
	b.SetBytes(int64(len(src)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchSinkStr = Base64Encode(src)
	}
}

func BenchmarkBase64URLEncodeRaw(b *testing.B) {
	src := benchBytes()
	b.SetBytes(int64(len(src)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchSinkStr = Base64URLEncodeRaw(src)
	}
}

func BenchmarkBase64Decode(b *testing.B) {
	text := Base64Encode(benchBytes())
	wantLen := len(benchBytes())
	b.SetBytes(int64(wantLen))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out, err := Base64Decode(text)
		if err != nil {
			b.Fatal(err)
		}
		benchSinkBytes = out
	}
}

func BenchmarkBase64DecodeRaw(b *testing.B) {
	text := Base64EncodeRaw(benchBytes())
	wantLen := len(benchBytes())
	b.SetBytes(int64(wantLen))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out, err := Base64DecodeRaw(text)
		if err != nil {
			b.Fatal(err)
		}
		benchSinkBytes = out
	}
}

func BenchmarkHexEncode(b *testing.B) {
	src := benchBytes()
	b.SetBytes(int64(len(src)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchSinkStr = HexEncode(src)
	}
}

func BenchmarkHexDecode(b *testing.B) {
	text := HexEncode(benchBytes())
	wantLen := len(benchBytes())
	b.SetBytes(int64(wantLen))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out, err := HexDecode(text)
		if err != nil {
			b.Fatal(err)
		}
		benchSinkBytes = out
	}
}

func BenchmarkAppendUvarint(b *testing.B) {
	buf := make([]byte, 0, 100)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		buf = buf[:0]
		for v := uint64(i); v < uint64(i)+100; v++ {
			buf = AppendUvarint(buf, v*0x9e3779b97f4a7c15)
		}
		benchSinkBytes = buf
	}
}

func BenchmarkUvarint(b *testing.B) {
	var enc [100 * MaxVarintLen64]byte
	n := 0
	for i := uint64(0); i < 100; i++ {
		n += PutUvarint64(enc[n:], (i+1)*0x9e3779b97f4a7c15)
	}
	data := enc[:n]
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p := data
		var sum uint64
		for len(p) > 0 {
			v, m := Uvarint(p)
			if m <= 0 {
				b.Fatal("bad varint")
			}
			sum += v
			p = p[m:]
		}
		benchSinkU64 = sum
	}
}

func BenchmarkUTF16LEEncode(b *testing.B) {
	text := benchText()
	// Include ASCII and Cyrillic to cover both one-unit and surrogate paths.
	src := text[:len(text)/2] + "Привет, мир! "
	b.SetBytes(int64(len(src)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchSinkBytes = UTF16LEEncode(src)
	}
}

func BenchmarkUTF16LEDecode(b *testing.B) {
	src := UTF16LEEncode("Hello, world! Привет, мир! 😀")
	b.SetBytes(int64(len(src) / 2))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s, err := UTF16LEDecode(src)
		if err != nil {
			b.Fatal(err)
		}
		benchSinkStr = s
	}
}

func BenchmarkValidUTF8(b *testing.B) {
	src := []byte("Hello, world! Привет, мир! 😀")
	b.SetBytes(int64(len(src)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if ValidUTF8(src) {
			benchSinkInt++
		}
	}
}
