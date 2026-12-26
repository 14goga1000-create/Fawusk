package deflate

import (
	"bytes"
	stdf "compress/flate"
	"fmt"
	"io"
	"math/rand"
	"strings"
	"testing"
)

// benchPayload is a ~1 MiB pseudo-realistic text payload used by benchmarks
// and compression ratio checks.
var benchPayload = func() []byte {
	base := "DEFLATE combines LZ77 back-references with Huffman coding. " +
		"The quick brown fox jumps over the lazy dog; zlib adds Adler-32, gzip adds CRC32 and ISIZE. " +
		"Pack my box with five dozen liquor jugs. 0123456789 !@#$%^&*()\n"
	rng := rand.New(rand.NewSource(424242))
	var b bytes.Buffer
	for b.Len() < 1000*1024 {
		// Mostly repetitive prose with occasional unique identifiers/numbers so
		// the payload is text-like rather than trivially uniform.
		b.WriteString(base)
		fmt.Fprintf(&b, "record=%d id=%08x score=%d\n", b.Len(), rng.Uint32(), rng.Intn(100000))
		if b.Len()%4096 < 60 {
			b.WriteByte('\n')
		}
	}
	return b.Bytes()
}()

var benchSink []byte

func benchCompressStd(data []byte, level int) []byte {
	var buf bytes.Buffer
	w, err := stdf.NewWriter(&buf, level)
	if err != nil {
		panic(err)
	}
	if _, err := w.Write(data); err != nil {
		panic(err)
	}
	if err := w.Close(); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

func BenchmarkDecodeStdlibFlate6(b *testing.B) {
	comp := benchCompressStd(benchPayload, 6)
	b.SetBytes(int64(len(benchPayload)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		got, err := DecodeAll(comp, nil)
		if err != nil {
			b.Fatal(err)
		}
		if len(got) != len(benchPayload) {
			b.Fatal("decoded length mismatch")
		}
		benchSink = got
	}
}

func BenchmarkDecodeStdlibFlate9(b *testing.B) {
	comp := benchCompressStd(benchPayload, 9)
	b.SetBytes(int64(len(benchPayload)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		got, err := DecodeAll(comp, nil)
		if err != nil {
			b.Fatal(err)
		}
		if len(got) != len(benchPayload) {
			b.Fatal("decoded length mismatch")
		}
		benchSink = got
	}
}

func BenchmarkDecodeOurDefault(b *testing.B) {
	comp, err := EncodeAll(benchPayload, nil, Default)
	if err != nil {
		b.Fatal(err)
	}
	b.SetBytes(int64(len(benchPayload)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		got, err := DecodeAll(comp, nil)
		if err != nil {
			b.Fatal(err)
		}
		if len(got) != len(benchPayload) {
			b.Fatal("decoded length mismatch")
		}
		benchSink = got
	}
}

func BenchmarkDecodeStreaming(b *testing.B) {
	comp, err := EncodeAll(benchPayload, nil, Default)
	if err != nil {
		b.Fatal(err)
	}
	b.SetBytes(int64(len(benchPayload)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rc, err := NewReader(bytes.NewReader(comp))
		if err != nil {
			b.Fatal(err)
		}
		got, err := drainReader(rc)
		if err != nil {
			b.Fatal(err)
		}
		if len(got) != len(benchPayload) {
			b.Fatal("decoded length mismatch")
		}
		benchSink = got
	}
}

func drainReader(r interface{ Read([]byte) (int, error) }) ([]byte, error) {
	out := make([]byte, 0, len(benchPayload))
	buf := make([]byte, 32*1024)
	for {
		n, err := r.Read(buf)
		out = append(out, buf[:n]...)
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return out, err
		}
	}
}

func benchmarkEncode(b *testing.B, level Level) {
	b.SetBytes(int64(len(benchPayload)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out, err := EncodeAll(benchPayload, nil, level)
		if err != nil {
			b.Fatal(err)
		}
		benchSink = out
	}
}

func BenchmarkEncodeFastest(b *testing.B) { benchmarkEncode(b, Fastest) }
func BenchmarkEncodeDefault(b *testing.B) { benchmarkEncode(b, Default) }
func BenchmarkEncodeBest(b *testing.B)    { benchmarkEncode(b, Best) }

func BenchmarkDecodeStdlibFlate6Streaming(b *testing.B) {
	comp := benchCompressStd(benchPayload, 6)
	b.SetBytes(int64(len(benchPayload)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r := stdf.NewReader(bytes.NewReader(comp))
		got, err := drainReader(r)
		if err != nil {
			b.Fatal(err)
		}
		benchSink = got
	}
}

// TestCompressionRatios logs sizes and ratios on representative inputs and
// checks loose sanity bounds.
func TestCompressionRatios(t *testing.T) {
	text := benchPayload
	rng := rand.New(rand.NewSource(5))
	random := make([]byte, 256*1024)
	rng.Read(random)
	zeros := make([]byte, 256*1024)
	structured := bytes.Repeat([]byte(strings.Repeat("abc", 30)+"XYZ!"), 4000)

	inputs := []struct {
		name string
		data []byte
	}{
		{"text-1MiB", text},
		{"random-256KiB", random},
		{"zeros-256KiB", zeros},
		{"structured", structured},
	}

	for _, in := range inputs {
		std6 := benchCompressStd(in.data, 6)
		t.Logf("%s (%d bytes): stdlib -6 = %d bytes (%.2f%% ratio, %.3fx)", in.name, len(in.data), len(std6),
			float64(len(std6))*100/float64(len(in.data)), float64(len(in.data))/float64(len(std6)))
		for _, level := range []Level{NoCompression, Fastest, Default, Best} {
			out, err := EncodeAll(in.data, nil, level)
			if err != nil {
				t.Fatalf("%s level %d: %v", in.name, level, err)
			}
			// Cross-check decodability for every fixture.
			checkBytes(t, in.name+" level "+itoa(int(level)), stdDecodeFlate(t, out), in.data)
			ratio := float64(len(out)) * 100 / float64(len(in.data))
			t.Logf("  level %d: %d bytes (%.2f%%, %.3fx)", level, len(out), ratio, float64(len(in.data))/float64(len(out)))
		}
	}

	// Sanity bounds: compressible inputs must actually shrink, stored level
	// must not, and incompressible input must not expand meaningfully.
	out, err := EncodeAll(text, nil, Default)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) >= len(text)/2 {
		t.Fatalf("text Default expanded or compressed poorly: %d -> %d", len(text), len(out))
	}
	out, err = EncodeAll(zeros, nil, Best)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) >= len(zeros)/100 {
		t.Fatalf("zeros Best compressed poorly: %d -> %d", len(zeros), len(out))
	}
	out, err = EncodeAll(random, nil, Default)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) > len(random)+100 {
		t.Fatalf("random Default expanded too much: %d -> %d", len(random), len(out))
	}
	out, err = EncodeAll(text, nil, NoCompression)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) <= len(text) {
		t.Fatalf("NoCompression output smaller than input: %d -> %d", len(text), len(out))
	}
}
