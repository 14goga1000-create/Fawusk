package strx

import "testing"

func BenchmarkSplitJoin(b *testing.B) {
	parts := make([]string, 64)
	for i := range parts {
		parts[i] = "folder/subfolder/file.txt"
	}
	for i := 0; i < b.N; i++ {
		s := Join(parts, "/")
		_ = Split(s, "/")
	}
}
