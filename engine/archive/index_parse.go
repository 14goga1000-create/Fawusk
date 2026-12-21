package archive

import (
	"encoding/binary"
	"io/fs"
	"time"
)

type indexCursor struct {
	b   []byte
	off int
}

func (c *indexCursor) take(n int) ([]byte, bool) {
	if n < 0 || c.off > len(c.b) || n > len(c.b)-c.off {
		return nil, false
	}
	v := c.b[c.off : c.off+n]
	c.off += n
	return v, true
}

// parseIndex decodes the entry table. The caller has already checked its CRC.
func parseIndex(data []byte, expectedCount uint32, totalData uint64, maxPathLen int) ([]Entry, error) {
	c := &indexCursor{b: data}
	cntb, ok := c.take(4)
	if !ok || binary.LittleEndian.Uint32(cntb) != expectedCount || expectedCount > HardMaxEntries {
		return nil, ErrCorrupt
	}
	if maxPathLen <= 0 || maxPathLen > MaxPathLen {
		maxPathLen = MaxPathLen
	}
	entries := make([]Entry, 0, int(expectedCount))
	var running uint64
	seen := make(map[string]struct{}, int(expectedCount))
	prev := ""
	for i := uint32(0); i < expectedCount; i++ {
		hdr, ok := c.take(3)
		if !ok {
			return nil, ErrCorrupt
		}
		flags := hdr[0]
		if flags&^1 != 0 {
			return nil, ErrCorrupt
		}
		pathLen := int(binary.LittleEndian.Uint16(hdr[1:3]))
		if pathLen == 0 || pathLen > maxPathLen {
			return nil, ErrCorrupt
		}
		pb, ok := c.take(pathLen)
		if !ok {
			return nil, ErrCorrupt
		}
		p := string(pb)
		if err := validatePath(p, maxPathLen); err != nil {
			return nil, err
		}
		if i > 0 && p <= prev {
			return nil, ErrCorrupt
		}
		if _, dup := seen[p]; dup {
			return nil, ErrCorrupt
		}
		seen[p] = struct{}{}
		prev = p
		body, ok := c.take(60)
		if !ok {
			return nil, ErrCorrupt
		}
		e := Entry{Path: p, IsDir: flags == 1}
		e.Size = binary.LittleEndian.Uint64(body[0:8])
		e.DataOffset = binary.LittleEndian.Uint64(body[8:16])
		e.ModTime = time.Unix(0, int64(binary.LittleEndian.Uint64(body[16:24]))).UTC()
		e.Mode = fileModeFromWire(binary.LittleEndian.Uint32(body[24:28]))
		copy(e.SHA256[:], body[28:60])
		if e.IsDir {
			if e.Size != 0 || e.DataOffset != running || e.SHA256 != ([32]byte{}) {
				return nil, ErrCorrupt
			}
		} else {
			if e.DataOffset != running || e.Size > totalData-running {
				return nil, ErrCorrupt
			}
			running += e.Size
		}
		entries = append(entries, e)
	}
	if c.off != len(c.b) || running != totalData {
		return nil, ErrCorrupt
	}
	return entries, nil
}

// ensure fs import is used on all build tags.
var _ fs.FileMode
