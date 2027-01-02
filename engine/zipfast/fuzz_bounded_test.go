package zipfast

import (
	"bytes"
	"io"
	"testing"
)

func FuzzZipfastOpenBounded(f *testing.F) {
	f.Add([]byte("PK\x03\x04"))
	f.Add([]byte("PK\x05\x06"))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 256<<10 {
			t.Skip()
		}
		r, err := OpenReaderAtPassword(bytes.NewReader(data), int64(len(data)), "pw")
		if err != nil {
			return
		}
		defer r.Close()
		for i, e := range r.Entries() {
			if i >= 64 || e.IsDir || e.Size > 1<<20 {
				continue
			}
			rc, err := r.OpenPassword(e.Name, "pw")
			if err != nil {
				continue
			}
			_, _ = io.Copy(io.Discard, io.LimitReader(rc, 1<<20))
			_ = rc.Close()
		}
	})
}
