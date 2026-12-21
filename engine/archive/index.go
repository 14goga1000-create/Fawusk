package archive

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"io/fs"
)

func encodeIndex(entries []Entry) ([]byte, error) {
	if len(entries) > HardMaxEntries {
		return nil, ErrLimit
	}
	var buf bytes.Buffer
	var tmp [44]byte
	binary.LittleEndian.PutUint32(tmp[0:4], uint32(len(entries)))
	buf.Write(tmp[:4])
	for i := range entries {
		e := &entries[i]
		if err := ValidatePath(e.Path); err != nil {
			return nil, err
		}
		if len(e.Path) > 0xffff {
			return nil, ErrUnsafePath
		}
		flags := byte(0)
		if e.IsDir {
			flags = 1
		}
		buf.WriteByte(flags)
		binary.LittleEndian.PutUint16(tmp[0:2], uint16(len(e.Path)))
		buf.Write(tmp[:2])
		buf.WriteString(e.Path)
		binary.LittleEndian.PutUint64(tmp[0:8], e.Size)
		binary.LittleEndian.PutUint64(tmp[8:16], e.DataOffset)
		binary.LittleEndian.PutUint64(tmp[16:24], uint64(e.ModTime.UnixNano()))
		binary.LittleEndian.PutUint32(tmp[24:28], uint32(e.Mode.Perm()))
		buf.Write(tmp[:28])
		buf.Write(e.SHA256[:])
	}
	return buf.Bytes(), nil
}

func indexCRC(data []byte) uint32 { return crc32.ChecksumIEEE(data) }

func fileModeFromWire(v uint32) fs.FileMode { return fs.FileMode(v) & fs.ModePerm }
