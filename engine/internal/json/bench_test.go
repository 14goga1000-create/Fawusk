package json

import (
	"strings"
	"testing"
)

var (
	benchValue Value
	benchBytes []byte
	benchStr   string
	benchF64   float64
)

const benchConfig = `{"name":"engine","version":1,"enabled":true,"ratio":0.125,"tags":["json","stdlib-free","parser"],"limits":{"depth":256,"size":67108864},"empty":{},"list":[1,2,3,null,"text"],"nested":{"a":{"b":{"c":[false,true]}}}}`

func makeLargeJSON() []byte {
	var sb strings.Builder
	sb.WriteByte('[')
	for i := 0; i < 1500; i++ {
		if i > 0 {
			sb.WriteByte(',')
		}
		sb.WriteString(`{"id":`)
		sb.WriteString(uint64String(uint64(i)))
		sb.WriteString(`,"name":"item-`)
		sb.WriteString(uint64String(uint64(i)))
		sb.WriteString(`","score":123.456,"active":true,"tags":["a","b","c"],"meta":{"x":null,"y":[1,2,3]}}`)
	}
	sb.WriteByte(']')
	return []byte(sb.String())
}

func BenchmarkParseConfig(b *testing.B) {
	data := []byte(benchConfig)
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v, err := Parse(data)
		if err != nil {
			b.Fatal(err)
		}
		benchValue = v
	}
}

func BenchmarkParseLarge(b *testing.B) {
	data := makeLargeJSON()
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v, err := Parse(data)
		if err != nil {
			b.Fatal(err)
		}
		benchValue = v
	}
}

func BenchmarkEncodeConfig(b *testing.B) {
	v, err := Parse([]byte(benchConfig))
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out, err := Encode(v)
		if err != nil {
			b.Fatal(err)
		}
		benchBytes = out
	}
}

func BenchmarkEncodeLarge(b *testing.B) {
	data := makeLargeJSON()
	v, err := Parse(data)
	if err != nil {
		b.Fatal(err)
	}
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out, err := Encode(v)
		if err != nil {
			b.Fatal(err)
		}
		benchBytes = out
	}
}

func BenchmarkAppendEncodeReuse(b *testing.B) {
	v, err := Parse([]byte(benchConfig))
	if err != nil {
		b.Fatal(err)
	}
	buf := make([]byte, 0, 1024)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out, err := AppendEncode(buf[:0], v)
		if err != nil {
			b.Fatal(err)
		}
		buf = out
	}
	benchBytes = buf
}

func BenchmarkQuoteString(b *testing.B) {
	s := "hello \"world\" \\ line\nbreak\twith\ttabs and Привет € 😀 and some more ascii text"
	b.SetBytes(int64(len(s)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchStr = QuoteString(s)
	}
}

func BenchmarkParseFloatFast(b *testing.B) {
	const s = "12345.6789e-3"
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		f, ok := parseFloat(s)
		if !ok {
			b.Fatal("parse failed")
		}
		benchF64 = f
	}
}

func BenchmarkParseFloat17Digits(b *testing.B) {
	const s = "8.907084209082501e-50"
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		f, ok := parseFloat(s)
		if !ok {
			b.Fatal("parse failed")
		}
		benchF64 = f
	}
}

func BenchmarkFloatFormat(b *testing.B) {
	const f = 12345.678901234567
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s, ok := formatFloat(f)
		if !ok {
			b.Fatal("format failed")
		}
		benchStr = s
	}
}
