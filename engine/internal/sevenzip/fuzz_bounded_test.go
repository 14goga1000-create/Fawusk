package sevenzip

import (
	"bytes"
	"io"
	"testing"
)

func FuzzSevenZipOpenBounded(f *testing.F) {
	f.Add([]byte("7z\xbc\xaf\x27\x1c\x00\x04"))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 128<<10 {
			t.Skip()
		}
		r, err := NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return
		}
		for i, file := range r.File {
			if i >= 32 || file.size > 1<<20 || file.folder < 0 || file.folder >= len(r.streams.folders) {
				continue
			}
			if r.streams.folders[file.folder].unpackSize > 4<<20 {
				continue
			}
			rc, err := file.Open()
			if err != nil {
				continue
			}
			_, _ = io.Copy(io.Discard, io.LimitReader(rc, 1<<20))
			_ = rc.Close()
		}
	})
}
