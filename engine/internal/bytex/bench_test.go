package bytex

import "testing"

func BenchmarkIndex(b *testing.B) {
	data := make([]byte, 1<<20)
	for i := range data {
		data[i] = byte(i % 251)
	}
	needle := []byte{1, 2, 3, 4, 5}
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if Index(data, needle) >= 0 {
			b.Fatal("unexpected")
		}
	}
}
