package rar

import (
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"io"
	"math"
	"os"
	"time"
)

// RAR 5.x block types.
const (
	r5BlockMain    = 1
	r5BlockFile    = 2
	r5BlockService = 3
	r5BlockEncrypt = 4
	r5BlockEnd     = 5
)

// RAR 5.x general block flags.
const (
	r5BlockExtra    = 0x0001
	r5BlockData     = 0x0002
	r5BlockNotFirst = 0x0008
	r5BlockNotLast  = 0x0010
)

// RAR 5.x main archive header flags.
const (
	r5ArcVolume = 0x0001
	r5ArcVolNum = 0x0002
	r5ArcSolid  = 0x0004
)

// RAR 5.x file header flags.
const (
	r5FileDir         = 0x0001
	r5FileUnixTime    = 0x0002
	r5FileCRC         = 0x0004
	r5FileUnknownSize = 0x0008
)

// RAR 5.x extra record types.
const (
	r5ExtraCrypt    = 1
	r5ExtraHash     = 2
	r5ExtraTime     = 3
	r5ExtraVersion  = 4
	r5ExtraRedirect = 5
	r5ExtraOwner    = 6
)

type extraField struct {
	ftype uint64
	data  []byte
}

type r5header struct {
	htype    uint64
	flags    uint64
	data     []byte
	extras   []extraField
	dataSize int64
}

type archive5 struct {
	multi            bool
	solid            bool
	volNum           int
	password         string
	encryptedHeaders bool
	hdrKey           [32]byte
}

func (a *archive5) useOldNaming() bool { return false }

func (a *archive5) initVolume(v *volReader, volNum int) (int, error) {
	var h *r5header
	for {
		var err error
		h, err = a.readHeader(v)
		if err != nil {
			if err == io.EOF {
				return -1, fmt.Errorf("%w: missing archive header", ErrCorruptHeader)
			}
			return -1, err
		}
		if h.htype == r5BlockEncrypt {
			if a.password == "" {
				return -1, ErrArchiveEncrypted
			}
			if err := a.setupCryptHeader(h.data); err != nil {
				return -1, err
			}
			continue
		}
		break
	}
	v.blockLeft = h.dataSize
	if h.htype != r5BlockMain {
		return -1, fmt.Errorf("%w: missing archive header", ErrCorruptHeader)
	}
	c := &cursor{b: h.data}
	flags, ok := c.vint()
	if !ok {
		return -1, fmt.Errorf("%w: short archive header", ErrCorruptHeader)
	}
	a.multi = flags&r5ArcVolume != 0
	a.solid = flags&r5ArcSolid != 0
	vn := -1
	if flags&r5ArcVolNum != 0 {
		n, ok := c.vint()
		if !ok || n > math.MaxInt32 {
			return -1, fmt.Errorf("%w: bad volume number", ErrCorruptHeader)
		}
		vn = int(n)
	}
	a.volNum = vn
	return vn, nil
}

func (a *archive5) readHeader(v *volReader) (*r5header, error) {
	if a.encryptedHeaders {
		if err := a.beginEncryptedHeader(v); err != nil {
			return nil, err
		}
		defer func() { v.hdrDec = nil }()
	}
	var crcBuf [4]byte
	if err := v.hdrFull(crcBuf[:]); err != nil {
		if err == io.EOF {
			return nil, io.EOF
		}
		if err == io.ErrUnexpectedEOF {
			return nil, fmt.Errorf("%w: truncated block header", ErrCorruptHeader)
		}
		return nil, err
	}
	want := binary.LittleEndian.Uint32(crcBuf[:])
	hsh := crc32.NewIEEE()
	var size uint64
	var shift uint
	for i := 0; i < 10; i++ {
		c, err := v.hdrByte()
		if err != nil {
			if err == io.EOF || err == io.ErrUnexpectedEOF {
				return nil, fmt.Errorf("%w: truncated block header", ErrCorruptHeader)
			}
			return nil, err
		}
		hsh.Write([]byte{c})
		if shift >= 63 && c&0x7f > 1 {
			return nil, fmt.Errorf("%w: header size overflow", ErrCorruptHeader)
		}
		size |= uint64(c&0x7f) << shift
		if c&0x80 == 0 {
			break
		}
		shift += 7
		if i == 9 {
			return nil, fmt.Errorf("%w: bad header size", ErrCorruptHeader)
		}
	}
	if size < 2 || size > maxHeaderSize5 {
		return nil, fmt.Errorf("%w: bad header size", ErrCorruptHeader)
	}
	buf := make([]byte, size)
	if err := v.hdrFull(buf); err != nil {
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			return nil, fmt.Errorf("%w: truncated block header", ErrCorruptHeader)
		}
		return nil, err
	}
	hsh.Write(buf)
	if hsh.Sum32() != want {
		return nil, ErrBadHeaderCRC
	}
	cur := &cursor{b: buf}
	htype, ok := cur.vint()
	if !ok {
		return nil, fmt.Errorf("%w: short block header", ErrCorruptHeader)
	}
	flags, ok := cur.vint()
	if !ok {
		return nil, fmt.Errorf("%w: short block header", ErrCorruptHeader)
	}
	var extraSize, dataSize uint64
	if flags&r5BlockExtra != 0 {
		extraSize, ok = cur.vint()
		if !ok {
			return nil, fmt.Errorf("%w: short block header", ErrCorruptHeader)
		}
	}
	if flags&r5BlockData != 0 {
		dataSize, ok = cur.vint()
		if !ok {
			return nil, fmt.Errorf("%w: short block header", ErrCorruptHeader)
		}
	}
	if extraSize > uint64(cur.rem()) || dataSize > math.MaxInt64 {
		return nil, fmt.Errorf("%w: bad block sizes", ErrCorruptHeader)
	}
	bodyLen := cur.rem() - int(extraSize)
	body := cur.rest()[:bodyLen]
	ex := cur.rest()[bodyLen:]
	h := &r5header{htype: htype, flags: flags, data: body, dataSize: int64(dataSize)}
	for len(ex) > 0 {
		rc := &cursor{b: ex}
		recSize, ok := rc.vint()
		if !ok || recSize > uint64(rc.rem()) {
			return nil, fmt.Errorf("%w: bad extra record", ErrCorruptHeader)
		}
		rec := rc.take(int(recSize))
		ex = rc.rest()
		fc := &cursor{b: rec}
		ftype, ok := fc.vint()
		if !ok {
			return nil, fmt.Errorf("%w: bad extra record", ErrCorruptHeader)
		}
		h.extras = append(h.extras, extraField{ftype: ftype, data: fc.rest()})
	}
	return h, nil
}

func (a *archive5) nextBlock(v *volReader) (*blockHeader, error) {
	for {
		if err := v.skipBlock(); err != nil {
			return nil, mapReadErr(err)
		}
		h, err := a.readHeader(v)
		if err != nil {
			if err == io.EOF {
				return nil, fmt.Errorf("%w: unexpected end of archive", ErrCorruptHeader)
			}
			return nil, err
		}
		v.blockLeft = h.dataSize
		switch h.htype {
		case r5BlockFile:
			return a.parseFileHeader(h)
		case r5BlockEnd:
			if err := v.skipBlock(); err != nil {
				return nil, mapReadErr(err)
			}
			c := &cursor{b: h.data}
			flags, ok := c.vint()
			if !ok {
				return nil, fmt.Errorf("%w: short end block", ErrCorruptHeader)
			}
			if flags&0x1 == 0 || !a.multi {
				return nil, io.EOF
			}
			return nil, errNeedNextVol
		default:
			// Service, encryption or unknown blocks: skip the data area.
		}
	}
}

func (a *archive5) parseFileHeader(h *r5header) (*blockHeader, error) {
	b := &blockHeader{}
	b.first = h.flags&r5BlockNotFirst == 0
	b.last = h.flags&r5BlockNotLast == 0
	b.packedSize = h.dataSize
	b.arcSolid = a.solid
	b.hostOS = hostUnknown
	c := &cursor{b: h.data}
	fflags, ok := c.vint()
	if !ok {
		return nil, fmt.Errorf("%w: short file header", ErrCorruptHeader)
	}
	b.isDir = fflags&r5FileDir != 0
	b.unknownSize = fflags&r5FileUnknownSize != 0
	unp, ok := c.vint()
	if !ok {
		return nil, fmt.Errorf("%w: short file header", ErrCorruptHeader)
	}
	if unp > math.MaxInt64 {
		b.unpackedSize = -1
		b.unknownSize = true
	} else {
		b.unpackedSize = int64(unp)
	}
	attr, ok := c.vint()
	if !ok {
		return nil, fmt.Errorf("%w: short file header", ErrCorruptHeader)
	}
	b.attr = uint32(attr)
	if fflags&r5FileUnixTime != 0 {
		mt, ok := c.u32()
		if !ok {
			return nil, fmt.Errorf("%w: short file header", ErrCorruptHeader)
		}
		b.modTime = time.Unix(int64(mt), 0)
	}
	if fflags&r5FileCRC != 0 {
		crc, ok := c.u32()
		if !ok {
			return nil, fmt.Errorf("%w: short file header", ErrCorruptHeader)
		}
		b.hasCRC = true
		b.crc = crc
	}
	comp, ok := c.vint()
	if !ok {
		return nil, fmt.Errorf("%w: short file header", ErrCorruptHeader)
	}
	b.solid = comp&0x40 != 0
	method := (comp & 0x380) >> 7
	b.method = uint8(method)
	if method != 0 {
		dictBits := (comp & 0x7C00) >> 10
		win := int64(0x20000) << dictBits
		alg := comp & 0x3f
		switch alg {
		case 0:
			b.decVer = dec50
		case 1:
			if comp&0x100000 != 0 {
				b.decVer = dec50
			} else {
				b.decVer = dec70
			}
			win += win / 32 * int64((comp&0xF8000)>>15)
		default:
			b.decVer = decUnknown
		}
		b.winSize = win
	}
	host, ok := c.vint()
	if !ok {
		return nil, fmt.Errorf("%w: short file header", ErrCorruptHeader)
	}
	switch host {
	case 0:
		b.hostOS = hostWindows
	case 1:
		b.hostOS = hostUnix
	}
	nlen, ok := c.vint()
	if !ok || nlen > uint64(c.rem()) || nlen > maxPathLen {
		return nil, fmt.Errorf("%w: bad file name", ErrCorruptHeader)
	}
	b.name = string(c.take(int(nlen)))
	for _, e := range h.extras {
		switch e.ftype {
		case r5ExtraCrypt:
			b.encrypted = true
			if err := parseR5Crypt(b, e.data); err != nil {
				b.errs = append(b.errs, err)
			}
		case r5ExtraHash:
			// BLAKE2sp file hash. CRC32 is used for verification when present;
			// the hash-only case is accepted without verification.
		case r5ExtraTime:
			if err := parseR5Time(b, &cursor{b: e.data}); err != nil {
				return nil, err
			}
		case r5ExtraVersion:
			vc := &cursor{b: e.data}
			_, _ = vc.vint()
			_, _ = vc.vint()
		case r5ExtraRedirect:
			if err := parseR5Redirect(b, &cursor{b: e.data}); err != nil {
				return nil, err
			}
		case r5ExtraOwner:
			// Ownership data is not exposed by the API.
		}
	}
	b.linkType, b.unixMode = deriveUnixAttrs(b.hostOS, b.attr, b.linkType, b.isDir)
	return b, nil
}

func parseR5Crypt(b *blockHeader, data []byte) error {
	c := &cursor{b: data}
	ver, ok := c.vint()
	if !ok {
		return fmt.Errorf("%w: short encryption record", ErrCorruptEncryptData)
	}
	if ver != 0 {
		return fmt.Errorf("%w: unknown encryption version", ErrCorruptEncryptData)
	}
	flags, ok := c.vint()
	if !ok {
		return fmt.Errorf("%w: short encryption record", ErrCorruptEncryptData)
	}
	if c.rem() < 33 {
		return fmt.Errorf("%w: short encryption record", ErrCorruptEncryptData)
	}
	kdfByte, _ := c.u8()
	salt := c.take(16)
	iv := c.take(16)
	var chk []byte
	if flags&0x1 != 0 {
		if c.rem() < 12 {
			return fmt.Errorf("%w: short encryption record", ErrCorruptEncryptData)
		}
		chk = c.take(12)
	}
	if b != nil {
		b.hasCrypt = true
		b.cryptFlags = byte(flags)
		b.kdfCount = kdfByte
		copy(b.salt[:], salt)
		copy(b.iv[:], iv)
		if flags&0x1 != 0 {
			b.hasCheck = true
			copy(b.check[:], chk)
		}
	}
	return nil
}

func parseR5Time(b *blockHeader, c *cursor) error {
	flags, ok := c.vint()
	if !ok {
		return fmt.Errorf("%w: short time record", ErrCorruptHeader)
	}
	isUnix := flags&0x1 != 0
	readTime := func() (uint64, bool) {
		if isUnix {
			v, ok := c.u32()
			return uint64(v), ok
		}
		if c.rem() < 8 {
			return 0, false
		}
		lo, _ := c.u32()
		hi, _ := c.u32()
		return uint64(lo) | uint64(hi)<<32, true
	}
	var mt uint64
	haveM := false
	if flags&0x2 != 0 {
		mt, ok = readTime()
		if !ok {
			return fmt.Errorf("%w: short time record", ErrCorruptHeader)
		}
		haveM = true
	}
	if flags&0x4 != 0 {
		if _, ok := readTime(); !ok {
			return fmt.Errorf("%w: short time record", ErrCorruptHeader)
		}
	}
	if flags&0x8 != 0 {
		if _, ok := readTime(); !ok {
			return fmt.Errorf("%w: short time record", ErrCorruptHeader)
		}
	}
	if haveM {
		if isUnix {
			b.modTime = time.Unix(int64(mt), 0)
		} else {
			b.modTime = filetimeToTime(mt)
		}
	}
	if flags&0x10 != 0 {
		if flags&0x2 != 0 {
			ns, ok := c.u32()
			if !ok {
				return fmt.Errorf("%w: short time record", ErrCorruptHeader)
			}
			ns &= 0x3fffffff
			if ns < 1e9 && haveM {
				if isUnix {
					b.modTime = time.Unix(int64(mt), int64(ns))
				} else {
					b.modTime = b.modTime.Add(time.Duration(ns))
				}
			}
		}
		if flags&0x4 != 0 {
			if _, ok := c.u32(); !ok {
				return fmt.Errorf("%w: short time record", ErrCorruptHeader)
			}
		}
		if flags&0x8 != 0 {
			if _, ok := c.u32(); !ok {
				return fmt.Errorf("%w: short time record", ErrCorruptHeader)
			}
		}
	}
	return nil
}

func filetimeToTime(ft uint64) time.Time {
	sec := int64(ft/10000000) - 11644473600
	nsec := int64(ft%10000000) * 100
	return time.Unix(sec, nsec)
}

func parseR5Redirect(b *blockHeader, c *cursor) error {
	ltype, ok := c.vint()
	if !ok {
		return fmt.Errorf("%w: short redirect record", ErrCorruptHeader)
	}
	if _, ok := c.vint(); !ok {
		return fmt.Errorf("%w: short redirect record", ErrCorruptHeader)
	}
	nlen, ok := c.vint()
	if !ok || nlen > uint64(c.rem()) || nlen > maxPathLen {
		return fmt.Errorf("%w: bad redirect record", ErrCorruptHeader)
	}
	b.linkTarget = string(c.take(int(nlen)))
	switch ltype {
	case 0:
	case 1, 2:
		b.linkType = LinkSymlink
	case 3:
		b.linkType = LinkJunction
	case 4:
		b.linkType = LinkHardlink
	default:
		b.linkType = LinkOther
	}
	return nil
}

const (
	hostUnknown byte = 0
	hostMSDOS   byte = 1
	hostOS2     byte = 2
	hostWindows byte = 3
	hostUnix    byte = 4
	hostMacOS   byte = 5
	hostBeOS    byte = 6
)

// deriveUnixAttrs derives link type and Unix permission/type bits from a
// Unix-mode attribute field. Non-Unix hosts report a zero mode.
func deriveUnixAttrs(hostOS byte, attr uint32, link LinkType, isDir bool) (LinkType, os.FileMode) {
	if hostOS != hostUnix {
		return link, 0
	}
	ftype := attr & 0xF000
	switch ftype {
	case 0xA000:
		link = LinkSymlink
	case 0x1000, 0x2000, 0x6000, 0xC000:
		if link == LinkNone {
			link = LinkOther
		}
	}
	mode := os.FileMode(attr & 0777)
	if isDir {
		mode |= os.ModeDir
	}
	if attr&0x800 != 0 {
		mode |= os.ModeSetuid
	}
	if attr&0x400 != 0 {
		mode |= os.ModeSetgid
	}
	if attr&0x200 != 0 {
		mode |= os.ModeSticky
	}
	switch ftype {
	case 0xA000:
		mode |= os.ModeSymlink
	case 0x1000:
		mode |= os.ModeNamedPipe
	case 0x2000:
		mode |= os.ModeDevice | os.ModeCharDevice
	case 0x6000:
		mode |= os.ModeDevice
	case 0xC000:
		mode |= os.ModeSocket
	}
	return link, mode
}
