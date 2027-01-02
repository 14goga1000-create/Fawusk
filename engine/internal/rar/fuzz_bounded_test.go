package rar

import (
	"bytes"
	"io"
	"testing"
)

func FuzzRarOpenBounded(f *testing.F) {
	f.Add([]byte("Rar!\x1a\x07\x00"))
	f.Add([]byte("Rar!\x1a\x07\x01\x00"))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 128<<10 {
			t.Skip()
		}
		rc, err := NewReader(bytes.NewReader(data), Options{MaxDictionarySize: 1 << 20, BufferSize: 4096, Password: "pw"})
		if err != nil {
			return
		}
		for i := 0; i < 32; i++ {
			if _, err := rc.Next(); err != nil {
				break
			}
			_, _ = io.Copy(io.Discard, io.LimitReader(rc, 1<<20))
		}
	})
}
