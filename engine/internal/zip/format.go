package zip

import (
	"engine/v2/internal/errfmt"
	"errors"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"engine/v2/internal/encode"
)

// On-disk format constants (PKWARE APPNOTE).
const (
	sigLocalHeader    = 0x04034b50
	sigCentralHeader  = 0x02014b50
	sigDataDescriptor = 0x08074b50
	sigEOCD           = 0x06054b50
	sigZip64EOCD      = 0x06064b50
	sigZip64Locator   = 0x07064b50

	localHeaderLen   = 30
	centralHeaderLen = 46
	eocdLen          = 22
	zip64LocatorLen  = 20
	zip64EOCDLen     = 56 // fixed part: signature + size + 44 bytes of fields
	zip64MinRecord   = 44 // sizeOfZip64EOCDRecord without signature and size fields
	maxCommentLen    = 0xffff

	flagsEncrypted        = 1 << 0
	flagsDataDescriptor   = 1 << 3
	flagsStrongEncryption = 1 << 6
	flagsUTF8             = 1 << 11
	flagsCentralEncrypted = 1 << 13
	methodAES             = 99

	zip64ExtraID = 0x0001
)

// dirEnd holds the resolved end-of-central-directory information.
type dirEnd struct {
	totalEntries    uint64
	entriesThisDisk uint64
	cdSize          uint64
	cdOffset        uint64
	comment         string
	baseOffset      int64 // bytes prepended before the archive's own offsets
	cdEndPos        int64 // disk offset where the central directory ends
	diskNbr         uint32
	dirDiskNbr      uint32
}

// zip64End holds the Zip64 end of central directory record fields.
type zip64End struct {
	diskNbr         uint32
	dirDiskNbr      uint32
	entriesThisDisk uint64
	totalEntries    uint64
	cdSize          uint64
	cdOffset        uint64
}

// wrapFormat wraps err with ErrFormat. EOF becomes io.ErrUnexpectedEOF so
// callers can test for truncated input.
func wrapFormat(err error) error {
	if err == nil {
		return ErrFormat
	}
	if errors.Is(err, ErrFormat) {
		return err
	}
	if err == io.EOF {
		err = io.ErrUnexpectedEOF
	}
	return errfmt.Errorf("%w: %w", ErrFormat, err)
}

// readAtFull fills p from r at off, converting a short read into
// io.ErrUnexpectedEOF.
func readAtFull(r io.ReaderAt, p []byte, off int64) error {
	if off < 0 {
		return io.ErrUnexpectedEOF
	}
	n, err := r.ReadAt(p, off)
	if n == len(p) {
		return nil
	}
	if err == nil || err == io.EOF {
		return io.ErrUnexpectedEOF
	}
	return err
}

// dosTimeToTime converts MS-DOS date and time fields to a UTC time. A zero
// or out-of-range date yields the zero time.
func dosTimeToTime(date, tm uint16) time.Time {
	if date == 0 {
		return time.Time{}
	}
	year := int(date>>9) + 1980
	month := int((date >> 5) & 0x0f)
	day := int(date & 0x1f)
	hour := int(tm >> 11)
	minute := int((tm >> 5) & 0x3f)
	second := int(tm&0x1f) * 2
	if month < 1 || month > 12 || day < 1 || day > 31 || hour > 23 || minute > 59 || second > 58 {
		return time.Time{}
	}
	t := time.Date(year, time.Month(month), day, hour, minute, second, 0, time.UTC)
	if t.Year() != year || int(t.Month()) != month || t.Day() != day {
		return time.Time{}
	}
	return t
}

// timeToDosTime converts t's calendar fields to MS-DOS date and time fields.
// The zero time maps to zero fields; years outside 1980..2107 are clamped.
func timeToDosTime(t time.Time) (date, tm uint16) {
	if t.IsZero() {
		return 0, 0
	}
	year := t.Year()
	if year < 1980 {
		year = 1980
	} else if year > 2107 {
		year = 2107
	}
	month := int(t.Month())
	if month < 1 {
		month = 1
	} else if month > 12 {
		month = 12
	}
	day := t.Day()
	if day < 1 {
		day = 1
	} else if day > 31 {
		day = 31
	}
	hour := t.Hour()
	if hour < 0 {
		hour = 0
	} else if hour > 23 {
		hour = 23
	}
	minute := t.Minute()
	if minute < 0 {
		minute = 0
	} else if minute > 59 {
		minute = 59
	}
	second := t.Second()
	if second < 0 {
		second = 0
	} else if second > 59 {
		second = 59
	}
	date = uint16(day | month<<5 | (year-1980)<<9)
	tm = uint16(second/2 | minute<<5 | hour<<11)
	return date, tm
}

// cp437High maps bytes 0x80..0xFF of code page 437 to Unicode code points.
var cp437High = [128]rune{
	0x00c7, 0x00fc, 0x00e9, 0x00e2, 0x00e4, 0x00e0, 0x00e5, 0x00e7,
	0x00ea, 0x00eb, 0x00e8, 0x00ef, 0x00ee, 0x00ec, 0x00c4, 0x00c5,
	0x00c9, 0x00e6, 0x00c6, 0x00f4, 0x00f6, 0x00f2, 0x00fb, 0x00f9,
	0x00ff, 0x00d6, 0x00dc, 0x00a2, 0x00a3, 0x00a5, 0x20a7, 0x0192,
	0x00e1, 0x00ed, 0x00f3, 0x00fa, 0x00f1, 0x00d1, 0x00aa, 0x00ba,
	0x00bf, 0x2310, 0x00ac, 0x00bd, 0x00bc, 0x00a1, 0x00ab, 0x00bb,
	0x2591, 0x2592, 0x2593, 0x2502, 0x2524, 0x2561, 0x2562, 0x2556,
	0x2555, 0x2563, 0x2551, 0x2557, 0x255d, 0x255c, 0x255b, 0x2510,
	0x2514, 0x2534, 0x252c, 0x251c, 0x2500, 0x253c, 0x255e, 0x255f,
	0x255a, 0x2554, 0x2569, 0x2566, 0x2560, 0x2550, 0x256c, 0x2567,
	0x2568, 0x2564, 0x2565, 0x2559, 0x2558, 0x2552, 0x2553, 0x256b,
	0x256a, 0x2518, 0x250c, 0x2588, 0x2584, 0x258c, 0x2590, 0x2580,
	0x03b1, 0x00df, 0x0393, 0x03c0, 0x03a3, 0x03c3, 0x00b5, 0x03c4,
	0x03a6, 0x0398, 0x03a9, 0x03b4, 0x221e, 0x03c6, 0x03b5, 0x2229,
	0x2261, 0x00b1, 0x2265, 0x2264, 0x2320, 0x2321, 0x00f7, 0x2248,
	0x00b0, 0x2219, 0x00b7, 0x221a, 0x207f, 0x00b2, 0x25a0, 0x00a0,
}

// decodeName converts a raw entry name to a string. Names flagged as UTF-8
// (general purpose flag bit 11) are used as-is; other names that are valid
// UTF-8 are also used as-is (many tools write UTF-8 without setting the flag);
// remaining names are decoded from CP437.
func decodeName(raw []byte, flags uint16) string {
	if flags&flagsUTF8 != 0 || utf8.Valid(raw) {
		return string(raw)
	}
	var b strings.Builder
	b.Grow(len(raw) + len(raw)/2)
	for _, c := range raw {
		if c < 0x80 {
			b.WriteByte(c)
		} else {
			b.WriteRune(cp437High[c-0x80])
		}
	}
	return b.String()
}

// findEOCD locates the end of central directory record in the archive tail.
// It returns the disk offset of the record. A candidate whose comment ends
// exactly at the end of the file is preferred over one that leaves trailing
// bytes; among candidates with no exact match the last plausible one wins.
func findEOCD(r io.ReaderAt, size int64) (int64, *dirEnd, error) {
	if size < eocdLen {
		return 0, nil, errfmt.Errorf("%w: file too small", ErrFormat)
	}
	tailLen := int64(eocdLen + maxCommentLen)
	if tailLen > size {
		tailLen = size
	}
	tail := make([]byte, tailLen)
	tailStart := size - tailLen
	if err := readAtFull(r, tail, tailStart); err != nil {
		return 0, nil, wrapFormat(err)
	}
	exact := -1
	fallback := -1
	for i := len(tail) - eocdLen; i >= 0; i-- {
		if tail[i] != 'P' || tail[i+1] != 'K' || tail[i+2] != 0x05 || tail[i+3] != 0x06 {
			continue
		}
		pos := uint64(tailStart) + uint64(i)
		if !plausibleEOCD(tail, i, pos) {
			continue
		}
		commentLen := int(encode.Uint16LE(tail[i+20:]))
		if commentLen == len(tail)-(i+eocdLen) {
			exact = i
			break
		}
		if fallback < 0 {
			fallback = i
		}
	}
	best := exact
	if best < 0 {
		best = fallback
	}
	if best < 0 {
		return 0, nil, errfmt.Errorf("%w: end of central directory not found", ErrFormat)
	}
	pos := tailStart + int64(best)
	b := tail[best:]
	d := &dirEnd{
		diskNbr:         uint32(encode.Uint16LE(b[4:])),
		dirDiskNbr:      uint32(encode.Uint16LE(b[6:])),
		entriesThisDisk: uint64(encode.Uint16LE(b[8:])),
		totalEntries:    uint64(encode.Uint16LE(b[10:])),
		cdSize:          uint64(encode.Uint32LE(b[12:])),
		cdOffset:        uint64(encode.Uint32LE(b[16:])),
		cdEndPos:        pos,
	}
	commentLen := int(encode.Uint16LE(b[20:]))
	if int64(commentLen) > size-(pos+eocdLen) {
		return 0, nil, errfmt.Errorf("%w: truncated archive comment", ErrFormat)
	}
	d.comment = string(b[eocdLen : eocdLen+commentLen])
	return pos, d, nil
}

// plausibleEOCD performs cheap structural checks on an EOCD candidate at
// offset i in the tail buffer. pos is the candidate's disk offset.
func plausibleEOCD(b []byte, i int, pos uint64) bool {
	remaining := len(b) - (i + eocdLen)
	if remaining < 0 {
		return false
	}
	if int(encode.Uint16LE(b[i+20:])) > remaining {
		return false
	}
	cdSize := uint64(encode.Uint32LE(b[i+12:]))
	cdOffset := uint64(encode.Uint32LE(b[i+16:]))
	if cdSize != 0xffffffff && cdOffset != 0xffffffff {
		if cdOffset > pos || cdSize > pos-cdOffset {
			return false
		}
	}
	return true
}

// readDirectoryEnd finds and decodes the end of central directory record,
// resolving Zip64 records if present, and computes the base offset for
// archives with prepended data.
func readDirectoryEnd(r io.ReaderAt, size int64) (*dirEnd, error) {
	pos, de, err := findEOCD(r, size)
	if err != nil {
		return nil, err
	}
	needZip64 := de.totalEntries == 0xffff || de.entriesThisDisk == 0xffff ||
		de.cdSize == 0xffffffff || de.cdOffset == 0xffffffff
	if needZip64 {
		locPos := pos - zip64LocatorLen
		if locPos >= 0 {
			ok, recPos, rec, err := readZip64End(r, locPos)
			if err != nil {
				return nil, err
			}
			if ok {
				de.totalEntries = rec.totalEntries
				de.entriesThisDisk = rec.entriesThisDisk
				de.cdSize = rec.cdSize
				de.cdOffset = rec.cdOffset
				de.diskNbr = rec.diskNbr
				de.dirDiskNbr = rec.dirDiskNbr
				de.cdEndPos = recPos
			} else if de.cdSize == 0xffffffff || de.cdOffset == 0xffffffff {
				return nil, errfmt.Errorf("%w: zip64 end of central directory locator missing", ErrFormat)
			}
		} else if de.cdSize == 0xffffffff || de.cdOffset == 0xffffffff {
			return nil, errfmt.Errorf("%w: zip64 end of central directory locator missing", ErrFormat)
		}
	}
	if de.diskNbr != 0 || de.dirDiskNbr != 0 || de.entriesThisDisk != de.totalEntries {
		return nil, errfmt.Errorf("%w: disk %d, central directory disk %d, entries on this disk %d of %d",
			ErrMultiDisk, de.diskNbr, de.dirDiskNbr, de.entriesThisDisk, de.totalEntries)
	}
	z := uint64(de.cdEndPos)
	if de.cdSize > z || de.cdOffset > z-de.cdSize {
		return nil, errfmt.Errorf("%w: central directory does not fit before its end record", ErrFormat)
	}
	de.baseOffset = int64(z - de.cdSize - de.cdOffset)
	return de, nil
}

// readZip64End inspects the 20 bytes before the classic EOCD for a Zip64
// locator. When a locator signature is present, it locates the Zip64 EOCD
// record ending at locPos and parses it. ok is false when no locator exists.
func readZip64End(r io.ReaderAt, locPos int64) (ok bool, recPos int64, rec zip64End, err error) {
	var loc [zip64LocatorLen]byte
	if err := readAtFull(r, loc[:], locPos); err != nil {
		return false, 0, rec, wrapFormat(err)
	}
	if encode.Uint32LE(loc[0:]) != sigZip64Locator {
		return false, 0, rec, nil
	}
	diskWithEOCD := encode.Uint32LE(loc[4:])
	totalDisks := encode.Uint32LE(loc[16:])
	if diskWithEOCD != 0 || totalDisks != 1 {
		return false, 0, rec, errfmt.Errorf("%w: zip64 locator refers to disk %d of %d",
			ErrMultiDisk, diskWithEOCD, totalDisks)
	}
	// The Zip64 EOCD record precedes the locator. The common case is the
	// fixed 56-byte record immediately before the locator.
	if locPos >= zip64EOCDLen {
		var fixed [zip64EOCDLen]byte
		if err := readAtFull(r, fixed[:], locPos-zip64EOCDLen); err != nil {
			return false, 0, rec, wrapFormat(err)
		}
		if fixed[0] == 'P' && fixed[1] == 'K' && fixed[2] == 0x06 && fixed[3] == 0x06 &&
			encode.Uint64LE(fixed[4:]) == zip64MinRecord {
			return true, locPos - zip64EOCDLen, parseZip64Record(fixed[:]), nil
		}
	}
	// The record may carry a variable-size extensible data sector, so scan a
	// bounded window backwards for a record whose declared size ends exactly
	// at the locator.
	const window = 1 << 16
	winStart := locPos - window
	if winStart < 0 {
		winStart = 0
	}
	buf := make([]byte, locPos-winStart)
	if err := readAtFull(r, buf, winStart); err != nil {
		return false, 0, rec, wrapFormat(err)
	}
	for i := len(buf) - zip64EOCDLen; i >= 0; i-- {
		if buf[i] != 'P' || buf[i+1] != 'K' || buf[i+2] != 0x06 || buf[i+3] != 0x06 {
			continue
		}
		recSize := encode.Uint64LE(buf[i+4:])
		if recSize < zip64MinRecord {
			continue
		}
		if recSize > uint64(len(buf)-i) {
			continue
		}
		if int(12+recSize) != len(buf)-i {
			continue
		}
		return true, winStart + int64(i), parseZip64Record(buf[i:]), nil
	}
	return false, 0, rec, errfmt.Errorf("%w: zip64 end of central directory record not found", ErrFormat)
}

// parseZip64Record decodes the fixed fields of a Zip64 EOCD record whose
// slice starts at the record signature and holds at least 56 bytes.
func parseZip64Record(b []byte) zip64End {
	return zip64End{
		diskNbr:         encode.Uint32LE(b[16:]),
		dirDiskNbr:      encode.Uint32LE(b[20:]),
		entriesThisDisk: encode.Uint64LE(b[24:]),
		totalEntries:    encode.Uint64LE(b[32:]),
		cdSize:          encode.Uint64LE(b[40:]),
		cdOffset:        encode.Uint64LE(b[48:]),
	}
}

// bufReader is a small buffered sequential reader over a bounded region of an
// io.ReaderAt, used to parse the central directory without loading it whole.
type bufReader struct {
	r   io.ReaderAt
	off int64 // disk offset of the next byte to be consumed
	end int64 // disk offset one past the region
	buf []byte
	pos int
	n   int
}

func newBufReader(r io.ReaderAt, start, length int64) *bufReader {
	bufLen := int64(32 << 10)
	if length < bufLen {
		bufLen = length
	}
	if bufLen < 1 {
		bufLen = 1
	}
	return &bufReader{
		r:   r,
		off: start,
		end: start + length,
		buf: make([]byte, bufLen),
	}
}

func (b *bufReader) remaining() int64 { return b.end - b.off }

func (b *bufReader) refill() error {
	if b.off >= b.end {
		return io.ErrUnexpectedEOF
	}
	want := b.end - b.off
	if want > int64(len(b.buf)) {
		want = int64(len(b.buf))
	}
	n, err := b.r.ReadAt(b.buf[:want], b.off)
	if n < int(want) {
		if err == nil || err == io.EOF {
			return io.ErrUnexpectedEOF
		}
		return err
	}
	b.pos = 0
	b.n = n
	return nil
}

func (b *bufReader) readFull(p []byte) error {
	for len(p) > 0 {
		if b.pos >= b.n {
			if err := b.refill(); err != nil {
				return err
			}
		}
		avail := b.n - b.pos
		m := len(p)
		if m > avail {
			m = avail
		}
		copy(p[:m], b.buf[b.pos:b.pos+m])
		b.pos += m
		b.off += int64(m)
		p = p[m:]
	}
	return nil
}

func (b *bufReader) skip(n int64) error {
	if n < 0 || n > b.remaining() {
		return io.ErrUnexpectedEOF
	}
	for n > 0 {
		if b.pos >= b.n {
			if err := b.refill(); err != nil {
				return err
			}
		}
		avail := int64(b.n - b.pos)
		m := n
		if m > avail {
			m = avail
		}
		b.pos += int(m)
		b.off += m
		n -= m
	}
	return nil
}

// ratioExceeded reports whether uncompressed/compressed exceeds ratio
// without overflowing 64-bit arithmetic. A zero uncompressed size never
// exceeds the limit; a nonzero uncompressed size with zero compressed bytes
// always does.
func ratioExceeded(uncompressed, compressed, ratio uint64) bool {
	if ratio == 0 || uncompressed == 0 {
		return false
	}
	if compressed == 0 {
		return true
	}
	if compressed > ^uint64(0)/ratio {
		return false
	}
	return uncompressed > compressed*ratio
}

// applyZip64Extra fills fields whose 32-bit (or 16-bit disk) central
// directory values are saturated, reading them in specification order from
// the Zip64 extra field (header ID 0x0001).
func applyZip64Extra(extra []byte, comp, uncomp, off *uint64, disk *uint32, needComp, needUncomp, needOff, needDisk bool) error {
	p := 0
	for p+4 <= len(extra) {
		id := encode.Uint16LE(extra[p:])
		sz := int(encode.Uint16LE(extra[p+2:]))
		p += 4
		if sz > len(extra)-p {
			return errors.New("truncated extra field")
		}
		data := extra[p : p+sz]
		p += sz
		if id != zip64ExtraID {
			continue
		}
		q := 0
		read8 := func() (uint64, bool) {
			if q+8 > len(data) {
				return 0, false
			}
			v := encode.Uint64LE(data[q:])
			q += 8
			return v, true
		}
		if needUncomp {
			v, ok := read8()
			if !ok {
				return errors.New("zip64 extra field too short")
			}
			*uncomp = v
		}
		if needComp {
			v, ok := read8()
			if !ok {
				return errors.New("zip64 extra field too short")
			}
			*comp = v
		}
		if needOff {
			v, ok := read8()
			if !ok {
				return errors.New("zip64 extra field too short")
			}
			*off = v
		}
		if needDisk {
			if q+4 > len(data) {
				return errors.New("zip64 extra field too short")
			}
			*disk = encode.Uint32LE(data[q:])
		}
		return nil
	}
	return errors.New("missing zip64 extra field")
}

// readCentralDirectory parses the central directory described by de,
// enforcing opts limits on entry count, names, sizes and compression ratio.
func readCentralDirectory(r io.ReaderAt, size int64, de *dirEnd, opts Options) ([]*File, error) {
	if de.totalEntries > uint64(opts.MaxEntries) {
		return nil, errfmt.Errorf("%w: %d entries (limit %d)", ErrTooManyEntries, de.totalEntries, opts.MaxEntries)
	}
	if de.cdSize > uint64(size) || de.cdOffset > uint64(size) {
		return nil, errfmt.Errorf("%w: central directory out of bounds", ErrFormat)
	}
	cdStart := de.baseOffset + int64(de.cdOffset)
	if cdStart < 0 || cdStart > size || de.cdSize > uint64(size-cdStart) {
		return nil, errfmt.Errorf("%w: central directory out of bounds", ErrFormat)
	}
	if de.totalEntries > de.cdSize/centralHeaderLen {
		return nil, errfmt.Errorf("%w: central directory too small for %d entries", ErrFormat, de.totalEntries)
	}
	br := newBufReader(r, cdStart, int64(de.cdSize))
	total := de.totalEntries
	initCap := total
	if initCap > 4096 {
		initCap = 4096
	}
	files := make([]*File, 0, int(initCap))
	var totalSize uint64
	var hdr [centralHeaderLen]byte
	for i := uint64(0); i < total; i++ {
		if br.remaining() < centralHeaderLen {
			return nil, errfmt.Errorf("%w: truncated central directory header", ErrFormat)
		}
		if err := br.readFull(hdr[:]); err != nil {
			return nil, wrapFormat(err)
		}
		if encode.Uint32LE(hdr[0:]) != sigCentralHeader {
			return nil, errfmt.Errorf("%w: bad central directory header signature for entry %d", ErrFormat, i)
		}
		creator := encode.Uint16LE(hdr[4:])
		flags := encode.Uint16LE(hdr[8:])
		method := encode.Uint16LE(hdr[10:])
		modTime := encode.Uint16LE(hdr[12:])
		modDate := encode.Uint16LE(hdr[14:])
		crc := encode.Uint32LE(hdr[16:])
		comp32 := encode.Uint32LE(hdr[20:])
		uncomp32 := encode.Uint32LE(hdr[24:])
		nameLen := int(encode.Uint16LE(hdr[28:]))
		extraLen := int(encode.Uint16LE(hdr[30:]))
		commentLen := int(encode.Uint16LE(hdr[32:]))
		disk16 := encode.Uint16LE(hdr[34:])
		extAttrs := encode.Uint32LE(hdr[38:])
		off32 := encode.Uint32LE(hdr[42:])

		if nameLen > opts.MaxNameLen {
			return nil, errfmt.Errorf("%w: %d bytes (limit %d)", ErrNameTooLong, nameLen, opts.MaxNameLen)
		}
		if int64(nameLen)+int64(extraLen)+int64(commentLen) > br.remaining() {
			return nil, errfmt.Errorf("%w: truncated central directory entry %d", ErrFormat, i)
		}
		var nameBuf []byte
		if nameLen > 0 {
			nameBuf = make([]byte, nameLen)
			if err := br.readFull(nameBuf); err != nil {
				return nil, wrapFormat(err)
			}
		}
		var extra []byte
		if extraLen > 0 {
			extra = make([]byte, extraLen)
			if err := br.readFull(extra); err != nil {
				return nil, wrapFormat(err)
			}
		}
		if commentLen > 0 {
			if err := br.skip(int64(commentLen)); err != nil {
				return nil, wrapFormat(err)
			}
		}

		rawName := decodeName(nameBuf, flags)
		name := strings.ReplaceAll(rawName, `\`, `/`)

		comp := uint64(comp32)
		uncomp := uint64(uncomp32)
		off := uint64(off32)
		disk := uint32(disk16)
		if comp32 == 0xffffffff || uncomp32 == 0xffffffff || off32 == 0xffffffff || disk16 == 0xffff {
			err := applyZip64Extra(extra, &comp, &uncomp, &off, &disk,
				comp32 == 0xffffffff, uncomp32 == 0xffffffff, off32 == 0xffffffff, disk16 == 0xffff)
			if err != nil {
				return nil, errfmt.Errorf("%w: entry %q: %v", ErrFormat, name, err)
			}
		}
		if disk != 0 {
			return nil, errfmt.Errorf("%w: entry %q starts on disk %d", ErrMultiDisk, name, disk)
		}
		if off > uint64(size) {
			return nil, errfmt.Errorf("%w: entry %q local header offset %d out of bounds", ErrFormat, name, off)
		}
		if uncomp > opts.MaxEntrySize {
			return nil, errfmt.Errorf("%w: entry %q declares %d bytes (limit %d)", ErrEntryTooLarge, name, uncomp, opts.MaxEntrySize)
		}
		if method == methodAES {
			if compLimit := maxCompressedSize(opts); comp > compLimit {
				return nil, errfmt.Errorf("%w: entry %q declares %d compressed bytes (limit %d)", ErrEntryTooLarge, name, comp, compLimit)
			}
		}
		if uncomp > uint64(1<<63-2) {
			return nil, errfmt.Errorf("%w: entry %q declares %d bytes, exceeding the supported maximum", ErrEntryTooLarge, name, uncomp)
		}
		if uncomp > opts.MaxTotalSize-totalSize {
			return nil, errfmt.Errorf("%w: entries exceed %d bytes at %q", ErrTotalTooLarge, opts.MaxTotalSize, name)
		}
		totalSize += uncomp
		if ratioExceeded(uncomp, comp, opts.MaxCompressionRatio) {
			return nil, errfmt.Errorf("%w: entry %q has %d compressed bytes for %d uncompressed bytes (limit %d:1)",
				ErrCompressionRatio, name, comp, uncomp, opts.MaxCompressionRatio)
		}

		aesOK, aesStrength, aesMethod := parseAESExtra(extra)
		encrypted := flags&(flagsEncrypted|flagsStrongEncryption|flagsCentralEncrypted) != 0 || method == methodAES
		actualMethod := method
		if method == methodAES && aesOK {
			actualMethod = aesMethod
		}
		unsupported := actualMethod != Store && actualMethod != Deflate
		files = append(files, &File{
			Name:              name,
			RawName:           rawName,
			Method:            method,
			Flags:             flags,
			CRC32:             crc,
			CompressedSize:    comp,
			UncompressedSize:  uncomp,
			Modified:          dosTimeToTime(modDate, modTime),
			IsDir:             strings.HasSuffix(name, "/"),
			Encrypted:         encrypted,
			Unsupported:       unsupported,
			ExternalAttrs:     extAttrs,
			CreatorVersion:    creator,
			aes:               method == methodAES && aesOK,
			aesStrength:       aesStrength,
			aesMethod:         aesMethod,
			dosTime:           modTime,
			localHeaderOffset: off,
		})
	}
	if br.remaining() != 0 {
		return nil, errfmt.Errorf("%w: %d trailing bytes after central directory", ErrFormat, br.remaining())
	}
	return files, nil
}
