package zstd

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func benchData(b *testing.B, name string) []byte {
	b.Helper()
	data, err := readTestFileErr("raw_" + name + ".bin")
	if err != nil {
		b.Fatal(err)
	}
	return data
}

func BenchmarkDecodeAllText(b *testing.B) {
	comp := readTestFileB(b, "zstd_text_default.zst")
	b.SetBytes(int64(len(readTestFileB(b, "raw_text.bin"))))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := DecodeAll(comp, nil, DecodeOptions{}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkDecodeAllRepeat(b *testing.B) {
	comp := readTestFileB(b, "zstd_repeat_default.zst")
	b.SetBytes(int64(len(readTestFileB(b, "raw_repeat.bin"))))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := DecodeAll(comp, nil, DecodeOptions{}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkDecodeAllRandom(b *testing.B) {
	comp := readTestFileB(b, "zstd_random_default.zst")
	b.SetBytes(int64(len(readTestFileB(b, "raw_random.bin"))))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := DecodeAll(comp, nil, DecodeOptions{}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkDecodeStreamText(b *testing.B) {
	comp := readTestFileB(b, "zstd_text_stream.zst")
	b.SetBytes(int64(len(readTestFileB(b, "raw_text.bin"))))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dec, err := NewReader(bytes.NewReader(comp), DecodeOptions{})
		if err != nil {
			b.Fatal(err)
		}
		if _, err := io.Copy(io.Discard, dec); err != nil {
			b.Fatal(err)
		}
		dec.Close()
	}
}

func BenchmarkEncodeAllText(b *testing.B) {
	raw := benchData(b, "text")
	for _, lvl := range []EncoderLevel{SpeedFastest, SpeedDefault, SpeedBestCompression} {
		b.Run(lvlName(lvl), func(b *testing.B) {
			enc, _ := NewWriter(io.Discard, EncodeOptions{Level: lvl})
			b.SetBytes(int64(len(raw)))
			b.ReportAllocs()
			b.ResetTimer()
			var out []byte
			for i := 0; i < b.N; i++ {
				out = enc.EncodeAll(raw, out[:0])
			}
			_ = out
		})
	}
}

func BenchmarkEncodeAllRepeat(b *testing.B) {
	raw := benchData(b, "repeat")
	for _, lvl := range []EncoderLevel{SpeedFastest, SpeedDefault, SpeedBestCompression} {
		b.Run(lvlName(lvl), func(b *testing.B) {
			enc, _ := NewWriter(io.Discard, EncodeOptions{Level: lvl})
			b.SetBytes(int64(len(raw)))
			b.ReportAllocs()
			b.ResetTimer()
			var out []byte
			for i := 0; i < b.N; i++ {
				out = enc.EncodeAll(raw, out[:0])
			}
			_ = out
		})
	}
}

func BenchmarkEncodeAllRandom(b *testing.B) {
	raw := benchData(b, "random")
	enc, _ := NewWriter(io.Discard, EncodeOptions{Level: SpeedDefault})
	b.SetBytes(int64(len(raw)))
	b.ReportAllocs()
	b.ResetTimer()
	var out []byte
	for i := 0; i < b.N; i++ {
		out = enc.EncodeAll(raw, out[:0])
	}
	_ = out
}

func BenchmarkEncodeStreamText(b *testing.B) {
	raw := benchData(b, "text")
	b.SetBytes(int64(len(raw)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		enc, _ := NewWriter(io.Discard, EncodeOptions{Level: SpeedDefault})
		enc.Write(raw)
		enc.Close()
	}
}

func lvlName(l EncoderLevel) string {
	switch l {
	case SpeedFastest:
		return "fastest"
	case SpeedBestCompression:
		return "best"
	default:
		return "default"
	}
}

func readTestFileErr(name string) ([]byte, error) {
	return os.ReadFile(filepath.Join("testdata", name))
}

func readTestFileB(b *testing.B, name string) []byte {
	b.Helper()
	data, err := readTestFileErr(name)
	if err != nil {
		b.Fatal(err)
	}
	return data
}
