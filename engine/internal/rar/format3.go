package rar

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"io"
	"strings"
	"time"
	"unicode/utf16"
)

// RAR 1.5-4.x block types.
const (
	r3BlockArc     = 0x73
	r3BlockFile    = 0x74
	r3BlockComment = 0x75
	r3BlockAV      = 0x76
	r3BlockOldSvc  = 0x77
	r3BlockSign    = 0x79
	r3BlockSvc     = 0x7a
	r3BlockEnd     = 0x7b
)

// RAR 1.5-4.x block flags.
const (
	r3FlagData        = 0x8000
	r3FlagSplitBefore = 0x0001
	r3FlagSplitAfter  = 0x0002
	r3FlagEncrypted   = 0x0004
	r3FlagComment     = 0x0008
	r3FlagSolid       = 0x0010
	r3FlagWinMask     = 0x00e0
	r3FlagLarge       = 0x0100
	r3FlagUnicode     = 0x0200
	r3FlagSalt        = 0x0400
	r3FlagVersion     = 0x0800
	r3FlagExtTime     = 0x1000
)

// RAR 1.5-4.x archive header flags.
const (
	r3ArcVolume    = 0x0001
	r3ArcComment   = 0x0002
	r3ArcLock      = 0x0004
	r3ArcSolid     = 0x0008
	r3ArcNewNaming = 0x0010
	r3ArcAuth      = 0x0020
	r3ArcRecovery  = 0x0040
	r3ArcEncrypted = 0x0080
)

// RAR 1.5-4.x end block flags.
const (
	r3EndNotLast = 0x0001
)

type r3header struct {
	htype     byte
	flags     uint16
	crc       uint16
	raw       []byte // header bytes after HEAD_CRC
	data      []byte // body after the optional PACK_SIZE field
	packedLow uint32
	dataSize  int64
	hasData   bool
}

type archive3 struct {
	multi     bool
	solid     bool
	oldNaming bool
	encrypted bool
}

func (a *archive3) useOldNaming() bool { return a.oldNaming }

func (a *archive3) initVolume(v *volReader, volNum int) (int, error) {
	a.encrypted = false
	h, err := a.readHeader(v)
	if err != nil {
		if err == io.EOF {
			return -1, fmt.Errorf("%w: missing archive header", ErrCorruptHeader)
		}
		return -1, err
	}
	if h.htype != r3BlockArc {
		return -1, fmt.Errorf("%w: missing archive header", ErrCorruptHeader)
	}
	a.encrypted = h.flags&r3ArcEncrypted != 0
	a.multi = h.flags&r3ArcVolume != 0
	a.solid = h.flags&r3ArcSolid != 0
	a.oldNaming = h.flags&r3ArcNewNaming == 0
	if a.encrypted {
		return -1, ErrArchiveEncrypted
	}
	if err := h.checkCRC(); err != nil {
		return -1, err
	}
	v.blockLeft = h.dataSize
	return -1, nil
}

func (a *archive3) readHeader(v *volReader) (*r3header, error) {
	var base [7]byte
	if err := v.hdrFull(base[:]); err != nil {
		if err == io.EOF {
			return nil, io.EOF
		}
		if err == io.ErrUnexpectedEOF {
			return nil, fmt.Errorf("%w: truncated block header", ErrCorruptHeader)
		}
		return nil, err
	}
	h := &r3header{}
	h.crc = binary.LittleEndian.Uint16(base[0:2])
	h.htype = base[2]
	h.flags = binary.LittleEndian.Uint16(base[3:5])
	size := int(binary.LittleEndian.Uint16(base[5:7]))
	readSize := size
	if h.htype == r3BlockArc && h.flags&r3ArcComment != 0 {
		// Only the fixed part belongs to the archive header; the comment data
		// follows in its own block header.
		readSize = 13
	}
	if readSize < 7 {
		return nil, fmt.Errorf("%w: bad block header size", ErrCorruptHeader)
	}
	body := make([]byte, readSize-7)
	if len(body) > 0 {
		if err := v.hdrFull(body); err != nil {
			if err == io.EOF || err == io.ErrUnexpectedEOF {
				return nil, fmt.Errorf("%w: truncated block header", ErrCorruptHeader)
			}
			return nil, err
		}
	}
	h.hasData = h.flags&r3FlagData != 0
	rest := body
	if h.hasData {
		if len(rest) < 4 {
			return nil, fmt.Errorf("%w: short block header", ErrCorruptHeader)
		}
		h.packedLow = binary.LittleEndian.Uint32(rest[:4])
		h.dataSize = int64(h.packedLow)
		rest = rest[4:]
	}
	h.data = rest
	h.raw = make([]byte, 5+len(body))
	copy(h.raw, base[2:7])
	copy(h.raw[5:], body)
	return h, nil
}

func (h *r3header) checkCRC() error {
	var data []byte
	switch h.htype {
	case r3BlockComment:
		if len(h.data) < 6 {
			return fmt.Errorf("%w: short comment block", ErrCorruptHeader)
		}
		prefix := len(h.raw) - len(h.data)
		data = make([]byte, 0, prefix+6)
		data = append(data, h.raw[:prefix]...)
		data = append(data, h.data[:6]...)
	case r3BlockOldSvc:
		if len(h.data) >= 2 && binary.LittleEndian.Uint16(h.data[:2]) == 0x0101 {
			return nil
		}
		data = h.raw
	case r3BlockAV, r3BlockSign:
		return nil
	default:
		data = h.raw
	}
	if uint16(crc32.ChecksumIEEE(data)) != h.crc {
		return ErrBadHeaderCRC
	}
	return nil
}

func (a *archive3) nextBlock(v *volReader) (*blockHeader, error) {
	for {
		if err := v.skipBlock(); err != nil {
			err = mapReadErr(err)
			return nil, err
		}
		h, err := a.readHeader(v)
		if err != nil {
			if err == io.EOF {
				return nil, errVolEOF
			}
			return nil, err
		}
		v.blockLeft = h.dataSize
		switch h.htype {
		case r3BlockFile, r3BlockSvc:
			b, err := a.parseFileHeader(h)
			if err != nil {
				return nil, err
			}
			v.blockLeft = b.packedSize
			if h.htype == r3BlockSvc {
				continue
			}
			return b, nil
		case r3BlockEnd:
			if err := h.checkCRC(); err != nil {
				return nil, err
			}
			if err := v.skipBlock(); err != nil {
				return nil, mapReadErr(err)
			}
			if h.flags&r3EndNotLast == 0 || !a.multi {
				return nil, io.EOF
			}
			return nil, errNeedNextVol
		default:
			if err := h.checkCRC(); err != nil {
				return nil, err
			}
		}
	}
}

func (a *archive3) parseFileHeader(h *r3header) (*blockHeader, error) {
	b := &blockHeader{}
	b.first = h.flags&r3FlagSplitBefore == 0
	b.last = h.flags&r3FlagSplitAfter == 0
	b.solid = h.flags&r3FlagSolid != 0
	b.arcSolid = a.solid
	b.encrypted = h.flags&r3FlagEncrypted != 0
	b.hostOS = hostUnknown
	b.isDir = h.flags&r3FlagWinMask == r3FlagWinMask
	if !b.isDir {
		b.winSize = 0x10000 << ((h.flags & r3FlagWinMask) >> 5)
	}
	b.packedSize = int64(h.packedLow)
	c := &cursor{b: h.data}
	unp, ok := c.u32()
	if !ok {
		return nil, fmt.Errorf("%w: short file header", ErrCorruptHeader)
	}
	host, ok := c.u8()
	if !ok {
		return nil, fmt.Errorf("%w: short file header", ErrCorruptHeader)
	}
	if host < 6 {
		b.hostOS = host + 1
	}
	crc, ok := c.u32()
	if !ok {
		return nil, fmt.Errorf("%w: short file header", ErrCorruptHeader)
	}
	b.hasCRC = true
	b.crc = crc
	dosTime, ok := c.u32()
	if !ok {
		return nil, fmt.Errorf("%w: short file header", ErrCorruptHeader)
	}
	b.modTime = parseDosTime(dosTime)
	unpVer, ok := c.u8()
	if !ok {
		return nil, fmt.Errorf("%w: short file header", ErrCorruptHeader)
	}
	methodByte, ok := c.u8()
	if !ok {
		return nil, fmt.Errorf("%w: short file header", ErrCorruptHeader)
	}
	nameSize, ok := c.u16()
	if !ok {
		return nil, fmt.Errorf("%w: short file header", ErrCorruptHeader)
	}
	attr, ok := c.u32()
	if !ok {
		return nil, fmt.Errorf("%w: short file header", ErrCorruptHeader)
	}
	b.attr = attr
	b.unpackedSize = int64(unp)
	if h.flags&r3FlagLarge != 0 {
		hiPack, ok := c.u32()
		if !ok {
			return nil, fmt.Errorf("%w: short file header", ErrCorruptHeader)
		}
		hiUnp, ok := c.u32()
		if !ok {
			return nil, fmt.Errorf("%w: short file header", ErrCorruptHeader)
		}
		b.packedSize = int64(h.packedLow) | int64(hiPack)<<32
		b.unpackedSize = int64(unp) | int64(hiUnp)<<32
		if b.unpackedSize == -1 {
			b.unknownSize = true
		}
	} else if int32(unp) == -1 {
		b.unknownSize = true
	}
	if b.unknownSize {
		b.unpackedSize = -1
	}
	if int(nameSize) > c.rem() {
		return nil, fmt.Errorf("%w: file name too long", ErrCorruptHeader)
	}
	nameRaw := c.take(int(nameSize))
	if h.flags&r3FlagUnicode != 0 {
		b.name = decodeR3Name(nameRaw)
	} else {
		b.name = string(nameRaw)
	}
	b.name = strings.ReplaceAll(b.name, "\\", "/")
	if h.flags&r3FlagVersion != 0 {
		if i := strings.LastIndexByte(b.name, ';'); i > 0 {
			b.name = b.name[:i]
		}
	}
	if h.flags&r3FlagSalt != 0 {
		if c.rem() < 8 {
			return nil, fmt.Errorf("%w: short salt", ErrCorruptHeader)
		}
		c.take(8)
	}
	if h.flags&r3FlagExtTime != 0 {
		parseR3ExtTimes(b, c)
	}
	if err := h.checkCRC(); err != nil {
		return nil, err
	}
	method := int(methodByte) - 0x30
	if method < 0 {
		method = 6
	}
	b.method = uint8(method)
	if !b.first {
		return b, nil
	}
	if method != 0 {
		switch unpVer {
		case 15:
			b.decVer = dec15
		case 20, 26:
			b.decVer = dec20
		case 29:
			b.decVer = dec29
		default:
			b.decVer = decUnknown
		}
	}
	b.linkType, b.unixMode = deriveUnixAttrs(b.hostOS, b.attr, b.linkType, b.isDir)
	return b, nil
}

func parseR3ExtTimes(b *blockHeader, c *cursor) {
	flags, ok := c.u16()
	if !ok {
		return
	}
	for i := 0; i < 3; i++ {
		n := (flags >> uint((3-i)*4)) & 0xf
		if n&8 == 0 {
			continue
		}
		var t *time.Time
		if i == 0 {
			t = &b.modTime
		} else {
			v, ok := c.u32()
			if !ok {
				return
			}
			tt := parseDosTime(v)
			t = &tt
		}
		if n&4 != 0 {
			*t = t.Add(time.Second)
		}
		n &= 3
		if n == 0 {
			continue
		}
		if c.rem() < int(n) {
			return
		}
		var d time.Duration
		for j := 3 - int(n); j < int(n); j++ {
			v, _ := c.u8()
			d |= time.Duration(v) << uint(j*8)
		}
		*t = t.Add(d * 100)
	}
}

func parseDosTime(t uint32) time.Time {
	sec := int(t&0x1f) * 2
	min := int((t >> 5) & 0x3f)
	hour := int((t >> 11) & 0x1f)
	day := int((t >> 16) & 0x1f)
	month := int((t >> 21) & 0x0f)
	year := int((t>>25)&0x7f) + 1980
	return time.Date(year, time.Month(month), day, hour, min, sec, 0, time.Local)
}

// decodeR3Name decodes the RAR3 Unicode filename encoding. The name consists
// of a plain ASCII/ANSI part, a NUL separator and an encoded section that
// mixes literal bytes, high-byte characters, UTF-16 units and bulk-encoded
// runs.
func decodeR3Name(buf []byte) string {
	before, after, ok := bytes.Cut(buf, []byte{0})
	if !ok {
		return string(buf)
	}
	name := before
	enc := after
	if len(enc) < 2 {
		return ""
	}
	highByte := uint16(enc[0]) << 8
	flags := enc[1]
	enc = enc[2:]
	flagBits := 8
	wchars := make([]uint16, 0, len(name))
	for len(wchars) < len(name) && len(enc) > 0 {
		if flagBits == 0 {
			flags = enc[0]
			enc = enc[1:]
			flagBits = 8
			if len(enc) == 0 {
				break
			}
		}
		switch flags >> 6 {
		case 0:
			wchars = append(wchars, uint16(enc[0]))
			enc = enc[1:]
		case 1:
			wchars = append(wchars, uint16(enc[0])|highByte)
			enc = enc[1:]
		case 2:
			if len(enc) < 2 {
				flagBits = 0
				break
			}
			wchars = append(wchars, uint16(enc[0])|uint16(enc[1])<<8)
			enc = enc[2:]
		case 3:
			n := enc[0]
			enc = enc[1:]
			rest := name[len(wchars):]
			if l := int(n&0x7f) + 2; l < len(rest) {
				rest = rest[:l]
			}
			if n&0x80 != 0 {
				if len(enc) < 1 {
					return string(utf16.Decode(wchars))
				}
				ec := enc[0]
				enc = enc[1:]
				for _, ch := range rest {
					wchars = append(wchars, uint16(ch+ec)|highByte)
				}
			} else {
				for _, ch := range rest {
					wchars = append(wchars, uint16(ch))
				}
			}
		}
		flags <<= 2
		flagBits -= 2
	}
	return string(utf16.Decode(wchars))
}
