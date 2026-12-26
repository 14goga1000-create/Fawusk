package pattern

import (
	"bytes"
	"testing"
)

func patternBenchText() []byte {
	line := []byte("alpha beta gamma 12345 document report summary error123warning notice\n")
	return bytes.Repeat(line, 1024)
}

func BenchmarkMatchLiteral64KiB(b *testing.B) {
	re, err := Compile(`error[0-9]+warning`)
	if err != nil {
		b.Fatal(err)
	}
	data := patternBenchText()
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if !re.Match(data) {
			b.Fatal("no match")
		}
	}
}

func BenchmarkMatchClass64KiB(b *testing.B) {
	re, err := Compile(`(?i)summary[[:space:]]+[a-z]+`)
	if err != nil {
		b.Fatal(err)
	}
	data := patternBenchText()
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = re.Match(data)
	}
}

func BenchmarkCompile(b *testing.B) {
	for i := 0; i < b.N; i++ {
		if _, err := Compile(`(?i)error[0-9]+warning|alpha.*gamma`); err != nil {
			b.Fatal(err)
		}
	}
}
