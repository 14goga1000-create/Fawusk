package faw5

import (
	"io"
	"os"
	"path/filepath"
	"testing"
)

func benchArchive(b *testing.B) (string, int64) {
	dir := b.TempDir()
	root := filepath.Join(dir, "root")
	if err := os.MkdirAll(root, 0o755); err != nil {
		b.Fatal(err)
	}
	data := make([]byte, 4<<20)
	x := uint32(1)
	for i := range data {
		x = x*1664525 + 1013904223
		data[i] = byte(x >> 24)
	}
	if err := os.WriteFile(filepath.Join(root, "data.bin"), data, 0o644); err != nil {
		b.Fatal(err)
	}
	arch := filepath.Join(dir, "a.faw5")
	f, err := os.Create(arch)
	if err != nil {
		b.Fatal(err)
	}
	if _, err := Pack(f, []string{root}, Options{Codec: CodecStore}); err != nil {
		b.Fatal(err)
	}
	if err := f.Close(); err != nil {
		b.Fatal(err)
	}
	return arch, int64(len(data))
}

func BenchmarkFaw5StreamRead(b *testing.B) {
	arch, size := benchArchive(b)
	b.SetBytes(size)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		a, err := Open(arch, OpenOptions{})
		if err != nil {
			b.Fatal(err)
		}
		rc, err := a.Open("root/data.bin")
		if err != nil {
			b.Fatal(err)
		}
		if _, err := io.Copy(io.Discard, rc); err != nil {
			b.Fatal(err)
		}
		rc.Close()
		a.Close()
	}
}

func BenchmarkFaw5PackRecovery(b *testing.B) {
	benchFaw5Pack(b, 5)
}

func BenchmarkFaw5PackNoRecovery(b *testing.B) {
	benchFaw5Pack(b, 0)
}

func benchFaw5Pack(b *testing.B, recovery int) {
	dir := b.TempDir()
	root := filepath.Join(dir, "root")
	if err := os.MkdirAll(root, 0o755); err != nil {
		b.Fatal(err)
	}
	data := make([]byte, 4<<20)
	x := uint32(1)
	for i := range data {
		x = x*1664525 + 1013904223
		data[i] = byte(x >> 24)
	}
	if err := os.WriteFile(filepath.Join(root, "data.bin"), data, 0o644); err != nil {
		b.Fatal(err)
	}
	opts := Options{Codec: CodecStore, RecoveryPercent: recovery}
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := Pack(io.Discard, []string{root}, opts); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkFaw5PackManyFiles(b *testing.B) {
	dir := b.TempDir()
	root := filepath.Join(dir, "root")
	if err := os.MkdirAll(root, 0o755); err != nil {
		b.Fatal(err)
	}
	data := make([]byte, 4096)
	x := uint32(1)
	for i := range data {
		x = x*1664525 + 1013904223
		data[i] = byte(x >> 24)
	}
	for i := 0; i < 200; i++ {
		name := filepath.Join(root, "f"+string(rune('a'+i%26))+string(rune('a'+i/26))+".bin")
		if err := os.WriteFile(name, data, 0o644); err != nil {
			b.Fatal(err)
		}
	}
	opts := Options{Codec: CodecStore}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := Pack(io.Discard, []string{root}, opts); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkFaw5Verify(b *testing.B) {
	arch, _ := benchArchive(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		a, err := Open(arch, OpenOptions{})
		if err != nil {
			b.Fatal(err)
		}
		if err := a.Verify(); err != nil {
			b.Fatal(err)
		}
		a.Close()
	}
}

func BenchmarkPBKDF2(b *testing.B) {
	salt := []byte("0123456789abcdef")
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = pbkdf2SHA256([]byte("correct horse battery staple"), salt, 10000, 32)
	}
}

func BenchmarkFaw5OpenPreview(b *testing.B) {
	arch, _ := benchArchive(b)
	buf := make([]byte, 64<<10)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		a, err := Open(arch, OpenOptions{})
		if err != nil {
			b.Fatal(err)
		}
		rc, err := a.Open("root/data.bin")
		if err != nil {
			b.Fatal(err)
		}
		if _, err := io.ReadFull(rc, buf); err != nil {
			b.Fatal(err)
		}
		rc.Close()
		a.Close()
	}
}
