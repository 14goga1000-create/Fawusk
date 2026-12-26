package checksum

import "testing"

func sha256BenchData(n int) []byte {
	data := make([]byte, n)
	for i := range data {
		data[i] = byte(i*31 + 7)
	}
	return data
}

func BenchmarkSHA256_1MiB(b *testing.B) {
	data := sha256BenchData(1 << 20)
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sinkDigest = Sum256(data)
	}
}

func BenchmarkSHA256Streaming1MiB(b *testing.B) {
	data := sha256BenchData(1 << 20)
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		h := NewSHA256()
		for p := data; len(p) > 0; {
			k := 4096
			if k > len(p) {
				k = len(p)
			}
			h.Write(p[:k])
			p = p[k:]
		}
		sinkBytes = h.Sum(nil)
	}
}

func BenchmarkSHA256Scalar64KiB(b *testing.B) {
	data := sha256BenchData(64 << 10)
	var h [8]uint32
	h[0] = 0x6a09e667
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sha256BlocksGo(&h, data)
	}
	sink32 = h[0]
}

func BenchmarkSHA256Scalar1MiB(b *testing.B) {
	data := sha256BenchData(1 << 20)
	var h [8]uint32
	h[0] = 0x6a09e667
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sha256BlocksGo(&h, data)
	}
	sink32 = h[0]
}

func BenchmarkSHA256SHANI64KiB(b *testing.B) {
	if !sha256HasSHANI {
		b.Skip("SHA-NI not available")
	}
	data := sha256BenchData(64 << 10)
	var h [8]uint32
	h[0] = 0x6a09e667
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sha256BlocksSHANI(&h, data)
	}
	sink32 = h[0]
}
