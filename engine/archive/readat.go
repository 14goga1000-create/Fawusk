package archive

import (
	"engine/v2/internal/iox"
)

func readAtFull(ra iox.ReaderAt, p []byte, off int64) error {
	n, err := ra.ReadAt(p, off)
	if err != nil {
		return err
	}
	if n != len(p) {
		return iox.ErrUnexpectedEOF
	}
	return nil
}
