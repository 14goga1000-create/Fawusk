package deflate

import (
	"encoding/binary"
	"engine/v2/internal/errfmt"
	"io"
)

// writeFull writes all of p to w, tolerating short writes.
func writeFull(w io.Writer, p []byte) error {
	for len(p) > 0 {
		n, err := w.Write(p)
		if n < 0 {
			n = 0
		}
		if n > len(p) {
			n = len(p)
		}
		p = p[n:]
		if err != nil {
			return err
		}
		if len(p) > 0 && n == 0 {
			return io.ErrShortWrite
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// zlib (RFC 1950)
// ---------------------------------------------------------------------------

// parseZlibHeader validates the two-byte zlib stream header at a byte-aligned
// position.
func parseZlibHeader(br *bitReader) error {
	cmf, err := br.readAlignedByte()
	if err != nil {
		return eofToUnexpected(err)
	}
	flg, err := br.readAlignedByte()
	if err != nil {
		return eofToUnexpected(err)
	}
	if cmf&0x0f != 8 {
		return errfmt.Errorf("%w: zlib compression method %d", ErrHeader, cmf&0x0f)
	}
	if cmf>>4 > 7 {
		return errfmt.Errorf("%w: zlib window size", ErrHeader)
	}
	if flg&0x20 != 0 {
		return ErrDictionary
	}
	if (uint16(cmf)<<8|uint16(flg))%31 != 0 {
		return errfmt.Errorf("%w: zlib header check", ErrHeader)
	}
	return nil
}

// zlibHeader chooses a valid 32 KiB-window header for the requested level,
// setting FLEVEL informationally.
func zlibHeader(level Level) [2]byte {
	var flg byte
	switch {
	case level <= Fastest:
		flg = 0x01 // FLEVEL 0 (fastest)
	case level == Default:
		flg = 0x5e // FLEVEL 1 (fast)
	case level == Best:
		flg = 0x9c // FLEVEL 2 (default)
	default:
		flg = 0xda // FLEVEL 3 (maximum), levels 4..9
	}
	return [2]byte{0x78, flg}
}

type zlibReader struct {
	d     *streamDecoder
	adler uint32
}

// NewZlibReader creates a streaming decoder for a single zlib (RFC 1950)
// member from r, verifying its Adler-32 trailer. Close does not close r.
func NewZlibReader(r io.Reader) (io.ReadCloser, error) {
	return NewZlibReaderOptions(r, ReaderOptions{})
}

// NewZlibReaderOptions is like NewZlibReader with an optional output limit.
func NewZlibReaderOptions(r io.Reader, opts ReaderOptions) (io.ReadCloser, error) {
	d := newStreamDecoder(r, opts.MaxOutput)
	if err := parseZlibHeader(&d.br); err != nil {
		return nil, err
	}
	zr := &zlibReader{d: d, adler: 1}
	d.onOutput = func(p []byte) {
		zr.adler = adler32Update(zr.adler, p)
	}
	d.onEnd = func(dd *streamDecoder) error {
		var tr [4]byte
		if err := dd.br.readAlignedFull(tr[:]); err != nil {
			return err
		}
		if want := binary.BigEndian.Uint32(tr[:]); want != zr.adler {
			return errfmt.Errorf("%w: zlib adler32 mismatch", ErrChecksum)
		}
		return io.EOF
	}
	return zr, nil
}

func (z *zlibReader) Read(p []byte) (int, error) { return z.d.Read(p) }

func (z *zlibReader) Close() error { return z.d.Close() }

// ZlibWriter writes a zlib (RFC 1950) stream: a two-byte header, raw DEFLATE
// data and a big-endian Adler-32 trailer. Close flushes and finishes the
// stream but never closes the underlying writer.
type ZlibWriter struct {
	w      io.Writer
	d      *Writer
	adler  uint32
	closed bool
}

// NewZlibWriter creates a zlib stream writer at the given compression level.
func NewZlibWriter(w io.Writer, level Level) (*ZlibWriter, error) {
	if w == nil {
		return nil, errNilWriter
	}
	if _, err := configFor(level); err != nil {
		return nil, err
	}
	hdr := zlibHeader(level)
	if err := writeFull(w, hdr[:]); err != nil {
		return nil, err
	}
	d, err := NewWriter(w, level)
	if err != nil {
		return nil, err
	}
	return &ZlibWriter{w: w, d: d, adler: 1}, nil
}

// Write compresses p, updating the running Adler-32 checksum.
func (z *ZlibWriter) Write(p []byte) (int, error) {
	n, err := z.d.Write(p)
	if n > 0 {
		z.adler = adler32Update(z.adler, p[:n])
	}
	return n, err
}

// Flush writes all buffered input as a decodable prefix of the stream.
func (z *ZlibWriter) Flush() error { return z.d.Flush() }

// Close finishes the compressed stream, writes the Adler-32 trailer and does
// not close the underlying writer. Calling Close again is a no-op.
func (z *ZlibWriter) Close() error {
	if z.closed {
		return nil
	}
	z.closed = true
	if err := z.d.Close(); err != nil {
		return err
	}
	var tr [4]byte
	binary.BigEndian.PutUint32(tr[:], z.adler)
	return writeFull(z.w, tr[:])
}

// ---------------------------------------------------------------------------
// gzip (RFC 1952)
// ---------------------------------------------------------------------------

// parseGzipHeader parses a gzip member header at a byte-aligned position. If
// haveFirst is true, first is the already-read initial header byte (used for
// multi-member streams); otherwise the first byte is read from br.
func parseGzipHeader(br *bitReader, first byte, haveFirst bool) error {
	crc := uint32(0xffffffff)
	var id1 byte
	if haveFirst {
		id1 = first
	} else {
		b, err := br.readAlignedByte()
		if err != nil {
			return eofToUnexpected(err)
		}
		id1 = b
	}
	if id1 != 0x1f {
		return errfmt.Errorf("%w: gzip magic", ErrHeader)
	}
	crc = crcTable[byte(crc)^id1] ^ (crc >> 8)
	read := func() (byte, error) {
		b, err := br.readAlignedByte()
		if err != nil {
			return 0, eofToUnexpected(err)
		}
		crc = crcTable[byte(crc)^b] ^ (crc >> 8)
		return b, nil
	}
	id2, err := read()
	if err != nil {
		return err
	}
	if id2 != 0x8b {
		return errfmt.Errorf("%w: gzip magic", ErrHeader)
	}
	cm, err := read()
	if err != nil {
		return err
	}
	if cm != 8 {
		return errfmt.Errorf("%w: gzip compression method %d", ErrHeader, cm)
	}
	flg, err := read()
	if err != nil {
		return err
	}
	if flg&0xe0 != 0 {
		return errfmt.Errorf("%w: gzip reserved flags", ErrHeader)
	}
	// MTIME (4), XFL (1), OS (1).
	for i := 0; i < 6; i++ {
		if _, err := read(); err != nil {
			return err
		}
	}
	if flg&0x04 != 0 { // FEXTRA
		lo, err := read()
		if err != nil {
			return err
		}
		hi, err := read()
		if err != nil {
			return err
		}
		xlen := int(lo) | int(hi)<<8
		for i := 0; i < xlen; i++ {
			if _, err := read(); err != nil {
				return err
			}
		}
	}
	if flg&0x08 != 0 { // FNAME, zero-terminated
		for {
			b, err := read()
			if err != nil {
				return err
			}
			if b == 0 {
				break
			}
		}
	}
	if flg&0x10 != 0 { // FCOMMENT, zero-terminated
		for {
			b, err := read()
			if err != nil {
				return err
			}
			if b == 0 {
				break
			}
		}
	}
	if flg&0x02 != 0 { // FHCRC: low 16 bits of CRC32 of preceding header bytes
		lo, err := br.readAlignedByte()
		if err != nil {
			return eofToUnexpected(err)
		}
		hi, err := br.readAlignedByte()
		if err != nil {
			return eofToUnexpected(err)
		}
		want := uint16(lo) | uint16(hi)<<8
		if want != uint16(^crc) {
			return errfmt.Errorf("%w: gzip header crc16 mismatch", ErrHeader)
		}
	}
	return nil
}

type gzipReader struct {
	d    *streamDecoder
	crc  uint32
	size uint32
}

// NewGzipReader creates a streaming decoder for one or more concatenated gzip
// (RFC 1952) members from r. Every member's CRC32 and ISIZE are verified and
// the optional FEXTRA/FNAME/FCOMMENT/FHCRC header fields are parsed. Close
// does not close r.
func NewGzipReader(r io.Reader) (io.ReadCloser, error) {
	return NewGzipReaderOptions(r, ReaderOptions{})
}

// NewGzipReaderOptions is like NewGzipReader with an optional output limit
// applied across all members.
func NewGzipReaderOptions(r io.Reader, opts ReaderOptions) (io.ReadCloser, error) {
	d := newStreamDecoder(r, opts.MaxOutput)
	if err := parseGzipHeader(&d.br, 0, false); err != nil {
		return nil, err
	}
	gz := &gzipReader{d: d}
	d.onOutput = func(p []byte) {
		gz.crc = crc32Update(gz.crc, p)
		gz.size += uint32(len(p))
	}
	d.onEnd = func(dd *streamDecoder) error {
		var tr [8]byte
		if err := dd.br.readAlignedFull(tr[:]); err != nil {
			return err
		}
		wantCRC := binary.LittleEndian.Uint32(tr[0:4])
		wantSize := binary.LittleEndian.Uint32(tr[4:8])
		if wantCRC != gz.crc {
			return errfmt.Errorf("%w: gzip crc32 mismatch", ErrChecksum)
		}
		if wantSize != gz.size {
			return errfmt.Errorf("%w: gzip isize mismatch", ErrChecksum)
		}
		gz.crc, gz.size = 0, 0
		// Multi-member gzip: after the trailer, another member may follow.
		// Clean EOF ends the stream; anything else must be a valid header.
		first, err := dd.br.readAlignedByte()
		if err != nil {
			if err == io.EOF {
				return io.EOF
			}
			return err
		}
		if err := parseGzipHeader(&dd.br, first, true); err != nil {
			return err
		}
		// Each member is an independent DEFLATE stream: distances must not
		// reach into the previous member's output.
		dd.histLen = 0
		dd.state = stateHeader
		dd.final = false
		return nil
	}
	return gz, nil
}

func (g *gzipReader) Read(p []byte) (int, error) { return g.d.Read(p) }

func (g *gzipReader) Close() error { return g.d.Close() }

// GzipWriter writes a gzip (RFC 1952) stream with a minimal 10-byte header,
// raw DEFLATE data and the CRC32 + ISIZE trailer. Close finishes the stream
// but never closes the underlying writer.
type GzipWriter struct {
	w      io.Writer
	d      *Writer
	crc    uint32
	size   uint32
	closed bool
}

// NewGzipWriter creates a gzip stream writer at the given compression level.
func NewGzipWriter(w io.Writer, level Level) (*GzipWriter, error) {
	if w == nil {
		return nil, errNilWriter
	}
	if _, err := configFor(level); err != nil {
		return nil, err
	}
	// ID1 ID2 CM FLG MTIME(4) XFL OS. XFL is informational only.
	hdr := [10]byte{0x1f, 0x8b, 8, 0, 0, 0, 0, 0, 0, 0xff}
	switch {
	case level == NoCompression || level == Fastest:
		hdr[8] = 4
	case level >= Best:
		hdr[8] = 2
	}
	if err := writeFull(w, hdr[:]); err != nil {
		return nil, err
	}
	d, err := NewWriter(w, level)
	if err != nil {
		return nil, err
	}
	return &GzipWriter{w: w, d: d}, nil
}

// Write compresses p, updating the running CRC32 and ISIZE.
func (g *GzipWriter) Write(p []byte) (int, error) {
	n, err := g.d.Write(p)
	if n > 0 {
		g.crc = crc32Update(g.crc, p[:n])
		g.size += uint32(n)
	}
	return n, err
}

// Flush writes all buffered input as a decodable prefix of the stream.
func (g *GzipWriter) Flush() error { return g.d.Flush() }

// Close finishes the compressed stream, writes the CRC32/ISIZE trailer and
// does not close the underlying writer. Calling Close again is a no-op.
func (g *GzipWriter) Close() error {
	if g.closed {
		return nil
	}
	g.closed = true
	if err := g.d.Close(); err != nil {
		return err
	}
	var tr [8]byte
	binary.LittleEndian.PutUint32(tr[0:4], g.crc)
	binary.LittleEndian.PutUint32(tr[4:8], g.size)
	return writeFull(g.w, tr[:])
}
