package zip

import (
	"bytes"
	"io"
	"testing"
)

func FuzzZipOpenBounded(f *testing.F) {
	f.Add([]byte("PK\x03\x04"))
	f.Add([]byte("PK\x05\x06"))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 256<<10 {
			t.Skip()
		}
		opts := Options{MaxEntries: 64, MaxTotalSize: 1 << 20, MaxEntrySize: 1 << 20, MaxNameLen: 4096, MaxCompressionRatio: 1000}
		r, err := NewReaderOptions(bytes.NewReader(data), int64(len(data)), opts)
		if err != nil {
			return
		}
		for i, file := range r.Files {
			if i >= 64 || file.UncompressedSize > 1<<20 {
				continue
			}
			rc, err := file.OpenPassword("pw")
			if err != nil {
				continue
			}
			_, _ = io.Copy(io.Discard, io.LimitReader(rc, 1<<20))
			_ = rc.Close()
		}
	})
}
