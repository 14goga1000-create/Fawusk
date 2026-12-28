package archive

import (
	"engine/v2/internal/iox"
	"io"
)

func readAtFull(ra iox.ReaderAt, p []byte, off int64) error {
	n, err := ra.ReadAt(p, off)
	if n == len(p) && (err == nil || err == io.EOF) {
		return nil
	}
	if err != nil {
		return err
	}
	if n != len(p) {
		return iox.ErrUnexpectedEOF
	}
	return nil
}
