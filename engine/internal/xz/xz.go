// Package xz implements a pure-Go decoder for the .xz file format
// (LZMA2 with optional Delta and BCJ filters, CRC32/CRC64/SHA-256 checks,
// concatenated streams and stream padding) and a small writer that emits
// compliant .xz files using uncompressed LZMA2 chunks.
package xz

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"hash"
	"hash/crc32"
	"io"

	"engine/v2/internal/lzma"
)

// Errors returned by the package. Malformed input is reported with an error
// wrapping ErrFormat, unsupported filters/features with ErrUnsupported,
// checksum failures with ErrChecksum and memory limits with ErrMemoryLimit.
var (
	ErrFormat      = errors.New("xz: invalid format")
	ErrUnsupported = errors.New("xz: unsupported feature")
	ErrChecksum    = errors.New("xz: checksum mismatch")
	ErrMemoryLimit = errors.New("xz: memory limit exceeded")
)

const (
	defaultMaxMemory = 256 << 20
	maxFilters       = 4
	maxBlockHeader   = 1024 // (0xFF + 1) * 4

	// Check IDs from the .xz specification.
	checkNone   = 0x00
	checkCRC32  = 0x01
	checkCRC64  = 0x04
	checkSHA256 = 0x0A
)

var (
	streamMagic  = [6]byte{0xFD, '7', 'z', 'X', 'Z', 0x00}
	footerMagic  = [2]byte{'Y', 'Z'}
	streamMagic4 = [4]byte{0xFD, '7', 'z', 'X'}
)

// Options controls decoder resource limits.
type Options struct {
	// MaxMemory bounds the LZMA2 dictionary size in bytes. Zero selects
	// a default of 256 MiB.
	MaxMemory uint64
}

func checkSizeFor(id byte) (int, bool) {
	switch id {
	case checkNone:
		return 0, true
	case checkCRC32:
		return 4, true
	case checkCRC64:
		return 8, true
	case checkSHA256:
		return 32, true
	}
	return 0, false
}

// checkState accumulates the block check value over uncompressed data.
type checkState struct {
	typ   byte
	crc32 uint32
	crc64 uint64
	sha   hash.Hash
}

func (c *checkState) reset(typ byte) {
	c.typ = typ
	c.crc32 = 0
	c.crc64 = 0
	c.sha = nil
	if typ == checkSHA256 {
		c.sha = sha256.New()
	}
}

func (c *checkState) write(p []byte) {
	switch c.typ {
	case checkCRC32:
		c.crc32 = crc32.Update(c.crc32, crc32.IEEETable, p)
	case checkCRC64:
		c.crc64 = crc64Update(c.crc64, p)
	case checkSHA256:
		c.sha.Write(p)
	}
}

// sum returns the check value in its on-disk (little-endian) encoding.
func (c *checkState) sum() []byte {
	switch c.typ {
	case checkCRC32:
		b := make([]byte, 4)
		binary.LittleEndian.PutUint32(b, c.crc32)
		return b
	case checkCRC64:
		b := make([]byte, 8)
		binary.LittleEndian.PutUint64(b, c.crc64)
		return b
	case checkSHA256:
		return c.sha.Sum(nil)
	}
	return nil
}

type filterSpec struct {
	id    uint64
	props []byte
}

type blockRecord struct {
	unpadded     uint64
	uncompressed uint64
}

// countingReader counts the bytes handed to the LZMA2 decoder.
type countingReader struct {
	r io.Reader
	n uint64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += uint64(n)
	return n, err
}

// errBlockEOF signals that a block's compressed data ended before the LZMA2
// end marker. Returning a non-EOF error (instead of io.EOF) prevents the
// LZMA2 decoder from treating the boundary as a valid end of stream.
var errBlockEOF = fmt.Errorf("%w: unexpected end of block compressed data", ErrFormat)

// eofErrorReader converts a clean EOF from the input into errBlockEOF.
type eofErrorReader struct {
	r io.Reader
}

func (e *eofErrorReader) Read(p []byte) (int, error) {
	n, err := e.r.Read(p)
	if err == io.EOF {
		return n, errBlockEOF
	}
	return n, err
}

// limitReader restricts a block's compressed data to the size declared in
// the block header. Reaching the limit also reports errBlockEOF.
type limitReader struct {
	r io.Reader
	n uint64
}

func (l *limitReader) Read(p []byte) (int, error) {
	if l.n == 0 {
		return 0, errBlockEOF
	}
	if uint64(len(p)) > l.n {
		p = p[:l.n]
	}
	n, err := l.r.Read(p)
	l.n -= uint64(n)
	return n, err
}

// deltaReader applies the inverse of the .xz Delta filter.
type deltaReader struct {
	r    io.Reader
	dist uint8 // (property + 1) mod 256
	pos  uint8
	hist [256]byte
}

func newDeltaReader(r io.Reader, prop byte) io.Reader {
	return &deltaReader{r: r, dist: prop + 1}
}

func (d *deltaReader) Read(p []byte) (int, error) {
	n, err := d.r.Read(p)
	for i := 0; i < n; i++ {
		tmp := d.hist[d.dist+d.pos]
		out := p[i] + tmp
		d.hist[d.pos] = out
		d.pos--
		p[i] = out
	}
	return n, err
}

// reader is the streaming .xz decoder.
type reader struct {
	br     *bufio.Reader
	maxMem uint64
	first  bool

	streamActive bool
	streamFlags  byte // second byte of Stream Flags
	checkID      byte
	checkSize    int
	blocks       []blockRecord

	blockActive    bool
	blockReader    io.Reader
	blockCount     *countingReader
	blockHeaderLen int
	blockHasComp   bool
	blockCompSize  uint64
	blockHasUncomp bool
	blockUncomp    uint64
	blockOut       uint64
	blockCheck     checkState

	done bool
	err  error
}

// NewReader returns a decoder for the .xz stream(s) read from r. It uses the
// default memory limit (256 MiB dictionary).
func NewReader(r io.Reader) (io.Reader, error) {
	return NewReaderOptions(r, Options{})
}

// NewReaderOptions is like NewReader but allows configuring resource limits.
// The stream header magic and options are validated immediately; the rest
// of the stream is parsed lazily as it is read.
func NewReaderOptions(r io.Reader, opts Options) (io.Reader, error) {
	if r == nil {
		return nil, fmt.Errorf("%w: nil reader", ErrFormat)
	}
	maxMem := opts.MaxMemory
	if maxMem == 0 {
		maxMem = defaultMaxMemory
	}
	br := bufio.NewReaderSize(r, 32*1024)
	hdr, err := br.Peek(len(streamMagic))
	if err != nil {
		if err == io.EOF {
			err = io.ErrUnexpectedEOF
		}
		return nil, fmt.Errorf("%w: reading stream header: %v", ErrFormat, err)
	}
	if !bytes.Equal(hdr, streamMagic[:]) {
		return nil, fmt.Errorf("%w: bad stream header magic", ErrFormat)
	}
	return &reader{br: br, maxMem: maxMem, first: true}, nil
}

func (z *reader) Read(p []byte) (int, error) {
	if z.err != nil {
		return 0, z.err
	}
	if z.done {
		return 0, io.EOF
	}
	if len(p) == 0 {
		return 0, nil
	}
	empty := 0
	for {
		if !z.streamActive {
			ok, err := z.beginStream()
			if err != nil {
				z.err = err
				return 0, err
			}
			if !ok {
				z.done = true
				z.err = io.EOF
				return 0, io.EOF
			}
		}
		if !z.blockActive {
			ok, err := z.beginNext()
			if err != nil {
				z.err = err
				return 0, err
			}
			if !ok {
				z.streamActive = false
				continue
			}
		}

		n, err := z.blockReader.Read(p)
		if n > 0 {
			z.blockOut += uint64(n)
			z.blockCheck.write(p[:n])
			if z.blockHasUncomp && z.blockOut > z.blockUncomp {
				z.err = fmt.Errorf("%w: block uncompressed size exceeded", ErrFormat)
				return 0, z.err
			}
			if err != nil {
				if err == io.EOF {
					if ferr := z.finishBlock(); ferr != nil {
						z.err = ferr
						return 0, ferr
					}
					return n, nil
				}
				z.err = mapLZMAErr(err)
				return n, nil
			}
			return n, nil
		}
		if err != nil {
			if err == io.EOF {
				if ferr := z.finishBlock(); ferr != nil {
					z.err = ferr
					return 0, ferr
				}
				continue
			}
			z.err = mapLZMAErr(err)
			return 0, z.err
		}
		empty++
		if empty > 1000 {
			z.err = io.ErrNoProgress
			return 0, z.err
		}
	}
}

// beginStream parses the next stream header. On the first call the reader is
// positioned at the first header (already peeked by the constructor). On
// later calls it first consumes optional stream padding (zero bytes in
// multiples of four) and reports ok=false at a clean end of input.
func (z *reader) beginStream() (bool, error) {
	if !z.first {
		for {
			var b [4]byte
			n, err := io.ReadFull(z.br, b[:])
			if err != nil {
				if err == io.EOF && n == 0 {
					return false, nil
				}
				return false, fmt.Errorf("%w: truncated stream padding: %v", ErrFormat, unexpectedEOF(err))
			}
			if b == [4]byte{0, 0, 0, 0} {
				continue // stream padding
			}
			if b == streamMagic4 {
				var hdr [12]byte
				copy(hdr[:4], b[:])
				if _, err := io.ReadFull(z.br, hdr[4:]); err != nil {
					return false, fmt.Errorf("%w: truncated stream header: %v", ErrFormat, unexpectedEOF(err))
				}
				if err := z.parseStreamHeader(hdr[:]); err != nil {
					return false, err
				}
				return true, nil
			}
			return false, fmt.Errorf("%w: invalid stream padding or magic after stream", ErrFormat)
		}
	}
	z.first = false
	var hdr [12]byte
	if _, err := io.ReadFull(z.br, hdr[:]); err != nil {
		return false, fmt.Errorf("%w: truncated stream header: %v", ErrFormat, unexpectedEOF(err))
	}
	if err := z.parseStreamHeader(hdr[:]); err != nil {
		return false, err
	}
	return true, nil
}

func unexpectedEOF(err error) error {
	if err == io.EOF {
		return io.ErrUnexpectedEOF
	}
	return err
}

func (z *reader) parseStreamHeader(hdr []byte) error {
	if !bytes.Equal(hdr[:6], streamMagic[:]) {
		return fmt.Errorf("%w: bad stream header magic", ErrFormat)
	}
	// Check the CRC before looking at the flags so that a corrupt header
	// is reported as corrupt rather than unsupported.
	storedCRC := binary.LittleEndian.Uint32(hdr[8:12])
	if crc32.ChecksumIEEE(hdr[6:8]) != storedCRC {
		return fmt.Errorf("%w: stream header CRC32 mismatch", ErrFormat)
	}
	if hdr[6] != 0 {
		return fmt.Errorf("%w: unsupported stream flags byte %#x", ErrUnsupported, hdr[6])
	}
	if hdr[7]&0xF0 != 0 {
		return fmt.Errorf("%w: reserved stream flags bits set (%#x)", ErrFormat, hdr[7])
	}
	checkID := hdr[7] & 0x0F
	checkSize, ok := checkSizeFor(checkID)
	if !ok {
		return fmt.Errorf("%w: unsupported check type %d", ErrUnsupported, checkID)
	}
	z.streamActive = true
	z.streamFlags = hdr[7]
	z.checkID = checkID
	z.checkSize = checkSize
	z.blocks = z.blocks[:0]
	return nil
}

// beginNext starts the next block or, if the Index Indicator is found,
// parses the Index and Stream Footer. It returns ok=false when the stream
// has ended and ok=true when a block has been prepared for reading.
func (z *reader) beginNext() (bool, error) {
	b, err := z.br.Peek(1)
	if err != nil {
		return false, fmt.Errorf("%w: truncated block: %v", ErrFormat, unexpectedEOF(err))
	}
	if b[0] == 0x00 {
		if err := z.readIndexAndFooter(); err != nil {
			return false, err
		}
		return false, nil
	}
	if err := z.readBlockHeader(); err != nil {
		return false, err
	}
	return true, nil
}

func readVarintBytes(data []byte, pos *int, end int) (uint64, error) {
	var num uint64
	for i := 0; i < 9; i++ {
		if *pos >= end {
			return 0, errors.New("truncated varint")
		}
		b := data[*pos]
		*pos++
		if i > 0 && b == 0 {
			return 0, errors.New("non-canonical varint")
		}
		num |= uint64(b&0x7F) << (7 * uint(i))
		if b&0x80 == 0 {
			return num, nil
		}
	}
	return 0, errors.New("varint too long")
}

// readBlockHeader consumes and validates a block header (including its
// first size byte) and prepares the decompression pipeline for the block.
func (z *reader) readBlockHeader() error {
	first, err := z.br.ReadByte()
	if err != nil {
		return fmt.Errorf("%w: truncated block header: %v", ErrFormat, unexpectedEOF(err))
	}
	headerLen := (int(first) + 1) * 4
	if headerLen < 8 || headerLen > maxBlockHeader {
		return fmt.Errorf("%w: invalid block header size", ErrFormat)
	}
	hdr := make([]byte, headerLen)
	hdr[0] = first
	if _, err := io.ReadFull(z.br, hdr[1:]); err != nil {
		return fmt.Errorf("%w: truncated block header: %v", ErrFormat, unexpectedEOF(err))
	}
	body := hdr[:headerLen-4]
	storedCRC := binary.LittleEndian.Uint32(hdr[headerLen-4:])
	if crc32.ChecksumIEEE(body) != storedCRC {
		return fmt.Errorf("%w: block header CRC32 mismatch", ErrFormat)
	}

	flags := hdr[1]
	if flags&0x3C != 0 {
		return fmt.Errorf("%w: reserved block flags bits set (%#x)", ErrFormat, flags)
	}
	nFilters := int(flags&3) + 1
	hasComp := flags&0x40 != 0
	hasUncomp := flags&0x80 != 0

	pos := 2
	end := headerLen - 4
	var compSize, uncompSize uint64
	if hasComp {
		compSize, err = readVarintBytes(hdr, &pos, end)
		if err != nil {
			return fmt.Errorf("%w: bad compressed size in block header: %v", ErrFormat, err)
		}
		if compSize == 0 {
			return fmt.Errorf("%w: block compressed size is zero", ErrFormat)
		}
	}
	if hasUncomp {
		uncompSize, err = readVarintBytes(hdr, &pos, end)
		if err != nil {
			return fmt.Errorf("%w: bad uncompressed size in block header: %v", ErrFormat, err)
		}
	}
	filters := make([]filterSpec, 0, nFilters)
	for i := 0; i < nFilters; i++ {
		id, err := readVarintBytes(hdr, &pos, end)
		if err != nil {
			return fmt.Errorf("%w: bad filter id in block header: %v", ErrFormat, err)
		}
		psize, err := readVarintBytes(hdr, &pos, end)
		if err != nil {
			return fmt.Errorf("%w: bad filter properties size in block header: %v", ErrFormat, err)
		}
		if psize > uint64(end-pos) {
			return fmt.Errorf("%w: filter properties exceed block header", ErrFormat)
		}
		props := make([]byte, int(psize))
		copy(props, hdr[pos:pos+int(psize)])
		pos += int(psize)
		filters = append(filters, filterSpec{id: id, props: props})
	}
	for ; pos < end; pos++ {
		if hdr[pos] != 0 {
			return fmt.Errorf("%w: non-zero block header padding", ErrFormat)
		}
	}

	// Validate the filter chain. The last filter must be LZMA2; filters
	// before it must be size-preserving Delta/BCJ filters.
	last := filters[nFilters-1]
	if last.id != 0x21 {
		return fmt.Errorf("%w: filter id %#x is not supported as the last filter", ErrUnsupported, last.id)
	}
	if len(last.props) != 1 {
		return fmt.Errorf("%w: LZMA2 filter needs exactly 1 property byte", ErrFormat)
	}
	prop := last.props[0]
	if prop&0xC0 != 0 || prop > 40 {
		return fmt.Errorf("%w: invalid LZMA2 dictionary property %#x", ErrFormat, prop)
	}
	var dictSize uint64
	if prop == 40 {
		dictSize = 0xFFFFFFFF
	} else {
		dictSize = uint64(2|(prop&1)) << (prop/2 + 11)
	}
	if dictSize > z.maxMem {
		return fmt.Errorf("%w: LZMA2 dictionary %d bytes exceeds limit %d", ErrMemoryLimit, dictSize, z.maxMem)
	}

	for i := 0; i < nFilters-1; i++ {
		f := filters[i]
		switch f.id {
		case 0x03: // Delta
			if len(f.props) != 1 {
				return fmt.Errorf("%w: Delta filter needs exactly 1 property byte", ErrFormat)
			}
		case 0x04, 0x05, 0x06, 0x07, 0x08, 0x09: // BCJ filters
			switch len(f.props) {
			case 0:
			case 4:
				off := binary.LittleEndian.Uint32(f.props)
				if off%bcjAlignment(f.id) != 0 {
					return fmt.Errorf("%w: BCJ filter %#x start offset %#x is misaligned", ErrFormat, f.id, off)
				}
			default:
				return fmt.Errorf("%w: BCJ filter %#x needs 0 or 4 property bytes", ErrFormat, f.id)
			}
		default:
			return fmt.Errorf("%w: filter id %#x", ErrUnsupported, f.id)
		}
	}

	// Compressed data source with optional size limit, counting the bytes
	// actually consumed by the LZMA2 decoder. A clean EOF is turned into
	// an error so that a missing LZMA2 end marker is never accepted as a
	// valid end of block data.
	counter := &countingReader{r: &eofErrorReader{r: z.br}}
	var src io.Reader = counter
	if hasComp {
		src = &limitReader{r: counter, n: compSize}
	}
	dec, err := lzma.NewLZMA2Decoder(src, uint32(dictSize), -1, lzma.DecodeOptions{MaxMemory: z.maxMem})
	if err != nil {
		return mapLZMAErr(err)
	}
	var pipeline io.Reader = dec
	for i := nFilters - 2; i >= 0; i-- {
		f := filters[i]
		switch f.id {
		case 0x03:
			pipeline = newDeltaReader(pipeline, f.props[0])
		case 0x04, 0x05, 0x06, 0x07, 0x08, 0x09:
			var off uint32
			if len(f.props) == 4 {
				off = binary.LittleEndian.Uint32(f.props)
			}
			switch f.id {
			case 0x04:
				pipeline = lzma.NewX86Filter(pipeline, off)
			case 0x05:
				pipeline = lzma.NewPPCFilter(pipeline, off)
			case 0x06:
				pipeline = lzma.NewIA64Filter(pipeline, off)
			case 0x07:
				pipeline = lzma.NewARMFilter(pipeline, off)
			case 0x08:
				pipeline = lzma.NewARMThumbFilter(pipeline, off)
			case 0x09:
				pipeline = lzma.NewSPARCFilter(pipeline, off)
			}
		}
	}

	z.blockActive = true
	z.blockReader = pipeline
	z.blockCount = counter
	z.blockHeaderLen = headerLen
	z.blockHasComp = hasComp
	z.blockCompSize = compSize
	z.blockHasUncomp = hasUncomp
	z.blockUncomp = uncompSize
	z.blockOut = 0
	z.blockCheck.reset(z.checkID)
	return nil
}

func bcjAlignment(id uint64) uint32 {
	switch id {
	case 0x04:
		return 1
	case 0x05:
		return 4
	case 0x06:
		return 16
	case 0x07:
		return 4
	case 0x08:
		return 2
	case 0x09:
		return 4
	}
	return 1
}

func mapLZMAErr(err error) error {
	switch {
	case errors.Is(err, lzma.ErrMemoryLimit):
		return fmt.Errorf("%w: %v", ErrMemoryLimit, err)
	case errors.Is(err, ErrFormat), errors.Is(err, ErrChecksum), errors.Is(err, ErrMemoryLimit), errors.Is(err, ErrUnsupported):
		return err
	}
	return fmt.Errorf("%w: %v", ErrFormat, err)
}

// finishBlock verifies sizes, consumes block padding and the check field,
// verifies the check and records the block for Index verification.
func (z *reader) finishBlock() error {
	z.blockActive = false
	actualComp := z.blockCount.n
	if z.blockHasComp && actualComp != z.blockCompSize {
		return fmt.Errorf("%w: block compressed size mismatch (decoded %d, header %d)", ErrFormat, actualComp, z.blockCompSize)
	}
	if z.blockHasUncomp && z.blockOut != z.blockUncomp {
		return fmt.Errorf("%w: block uncompressed size mismatch (decoded %d, header %d)", ErrFormat, z.blockOut, z.blockUncomp)
	}

	pad := (4 - int((uint64(z.blockHeaderLen)+actualComp)%4)) % 4
	if pad > 0 {
		var pb [3]byte
		if _, err := io.ReadFull(z.br, pb[:pad]); err != nil {
			return fmt.Errorf("%w: truncated block padding: %v", ErrFormat, unexpectedEOF(err))
		}
		for i := 0; i < pad; i++ {
			if pb[i] != 0 {
				return fmt.Errorf("%w: non-zero block padding", ErrFormat)
			}
		}
	}

	if z.checkSize > 0 {
		want := z.blockCheck.sum()
		got := make([]byte, z.checkSize)
		if _, err := io.ReadFull(z.br, got); err != nil {
			return fmt.Errorf("%w: truncated block check: %v", ErrFormat, unexpectedEOF(err))
		}
		if !bytes.Equal(want, got) {
			return fmt.Errorf("%w: block check mismatch", ErrChecksum)
		}
	}

	unpadded := uint64(z.blockHeaderLen) + actualComp + uint64(z.checkSize)
	if unpadded >= 1<<63 || z.blockOut >= 1<<63 {
		return fmt.Errorf("%w: block size out of range", ErrFormat)
	}
	z.blocks = append(z.blocks, blockRecord{unpadded: unpadded, uncompressed: z.blockOut})
	return nil
}

// indexReader feeds bytes to the Index CRC32 and counts them.
type indexReader struct {
	r *bufio.Reader
	h hash.Hash32
	n int
}

func (ir *indexReader) ReadByte() (byte, error) {
	b, err := ir.r.ReadByte()
	if err != nil {
		return 0, err
	}
	var one [1]byte
	one[0] = b
	ir.h.Write(one[:])
	ir.n++
	return b, nil
}

func readVarintStream(r io.ByteReader) (uint64, error) {
	var num uint64
	for i := 0; i < 9; i++ {
		b, err := r.ReadByte()
		if err != nil {
			return 0, err
		}
		if i > 0 && b == 0 {
			return 0, errors.New("non-canonical varint")
		}
		num |= uint64(b&0x7F) << (7 * uint(i))
		if b&0x80 == 0 {
			return num, nil
		}
	}
	return 0, errors.New("varint too long")
}

func (z *reader) readIndexAndFooter() error {
	ir := &indexReader{r: z.br, h: crc32.NewIEEE()}
	ind, err := ir.ReadByte()
	if err != nil {
		return fmt.Errorf("%w: truncated index: %v", ErrFormat, unexpectedEOF(err))
	}
	if ind != 0x00 {
		return fmt.Errorf("%w: bad index indicator %#x", ErrFormat, ind)
	}
	numRecords, err := readVarintStream(ir)
	if err != nil {
		return fmt.Errorf("%w: bad index record count: %v", ErrFormat, unexpectedEOF(err))
	}
	if numRecords != uint64(len(z.blocks)) {
		return fmt.Errorf("%w: index has %d records, stream has %d blocks", ErrFormat, numRecords, len(z.blocks))
	}
	for i, want := range z.blocks {
		unpadded, err := readVarintStream(ir)
		if err != nil {
			return fmt.Errorf("%w: bad index record %d: %v", ErrFormat, i, unexpectedEOF(err))
		}
		uncompressed, err := readVarintStream(ir)
		if err != nil {
			return fmt.Errorf("%w: bad index record %d: %v", ErrFormat, i, unexpectedEOF(err))
		}
		if unpadded != want.unpadded || uncompressed != want.uncompressed {
			return fmt.Errorf("%w: index record %d does not match block (unpadded %d/%d, uncompressed %d/%d)",
				ErrFormat, i, unpadded, want.unpadded, uncompressed, want.uncompressed)
		}
	}
	// Index padding: 0-3 zero bytes making the Index field (without CRC)
	// a multiple of four bytes.
	pad := (4 - ir.n%4) % 4
	for i := 0; i < pad; i++ {
		b, err := ir.ReadByte()
		if err != nil {
			return fmt.Errorf("%w: truncated index padding: %v", ErrFormat, unexpectedEOF(err))
		}
		if b != 0 {
			return fmt.Errorf("%w: non-zero index padding", ErrFormat)
		}
	}
	indexSize := ir.n + 4
	var crcBuf [4]byte
	if _, err := io.ReadFull(z.br, crcBuf[:]); err != nil {
		return fmt.Errorf("%w: truncated index CRC32: %v", ErrFormat, unexpectedEOF(err))
	}
	if binary.LittleEndian.Uint32(crcBuf[:]) != ir.h.Sum32() {
		return fmt.Errorf("%w: index CRC32 mismatch", ErrFormat)
	}

	// Stream footer: CRC32(4), Backward Size(4), Stream Flags(2), "YZ"(2).
	var footer [12]byte
	if _, err := io.ReadFull(z.br, footer[:]); err != nil {
		return fmt.Errorf("%w: truncated stream footer: %v", ErrFormat, unexpectedEOF(err))
	}
	if footer[10] != footerMagic[0] || footer[11] != footerMagic[1] {
		return fmt.Errorf("%w: bad stream footer magic", ErrFormat)
	}
	if binary.LittleEndian.Uint32(footer[0:4]) != crc32.ChecksumIEEE(footer[4:10]) {
		return fmt.Errorf("%w: stream footer CRC32 mismatch", ErrFormat)
	}
	if footer[8] != 0 || footer[9] != z.streamFlags {
		return fmt.Errorf("%w: stream flags in footer do not match header", ErrFormat)
	}
	backward := binary.LittleEndian.Uint32(footer[4:8])
	if uint64(backward)+1 != uint64(indexSize/4) {
		return fmt.Errorf("%w: footer backward size %d does not match index size %d", ErrFormat, backward, indexSize)
	}
	if indexSize%4 != 0 {
		return fmt.Errorf("%w: index size is not a multiple of four", ErrFormat)
	}
	return nil
}
