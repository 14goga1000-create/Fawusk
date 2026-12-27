package archive

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"

	faweng "engine/v2/internal/faweng"
)

func TestOpenRejectsUnsafePath(t *testing.T) {
	path := "../evil"
	var idx bytes.Buffer
	var tmp [8]byte
	binary.LittleEndian.PutUint32(tmp[:4], 1)
	idx.Write(tmp[:4])
	idx.WriteByte(0)
	binary.LittleEndian.PutUint16(tmp[:2], uint16(len(path)))
	idx.Write(tmp[:2])
	idx.WriteString(path)
	var z [60]byte
	binary.LittleEndian.PutUint32(z[24:28], 0o644)
	idx.Write(z[:])
	ib := idx.Bytes()
	h := encodeHeader(64<<10, faweng.LevelFast)
	ft := encodeFooter(footer{indexOffset: HeaderSize, indexLength: uint64(len(ib)), entryCount: 1, indexCRC: indexCRC(ib)})
	raw := append(append(h[:], ib...), ft[:]...)
	if _, err := OpenReaderAt(bytes.NewReader(raw), int64(len(raw))); !errors.Is(err, ErrUnsafePath) {
		t.Fatalf("OpenReaderAt unsafe path error = %v, want ErrUnsafePath", err)
	}
}
