package archive

import (
	"engine/v2/archive/internal/compat"
	"engine/v2/internal/bytex"
	"engine/v2/internal/sys"
)

func encodeIndex(entries []Entry) ([]byte, error) {
	if len(entries) > HardMaxEntries {
		return nil, ErrLimit
	}
	var buf bytex.Buffer
	var tmp [44]byte
	compat.PutUint32LE(tmp[0:4], uint32(len(entries)))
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
		compat.PutUint16LE(tmp[0:2], uint16(len(e.Path)))
		buf.Write(tmp[:2])
		buf.WriteString(e.Path)
		compat.PutUint64LE(tmp[0:8], e.Size)
		compat.PutUint64LE(tmp[8:16], e.DataOffset)
		compat.PutUint64LE(tmp[16:24], uint64(e.ModTime.UnixNano()))
		compat.PutUint32LE(tmp[24:28], uint32(e.Mode.Perm()))
		buf.Write(tmp[:28])
		buf.Write(e.SHA256[:])
	}
	return buf.Bytes(), nil
}

func indexCRC(data []byte) uint32 { return compat.CRC32IEEE(data) }

func fileModeFromWire(v uint32) sys.FileMode { return sys.FileMode(v) & sys.ModePerm }
