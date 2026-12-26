package strconvx

import "testing"

func BenchmarkParseUint16(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_, err := ParseUint("deadbeef", 16, 32)
		if err != nil {
			b.Fatal(err)
		}
	}
}
