package zstd

import (
	"bufio"
	"encoding/binary"
	"engine/v2/internal/errfmt"
	"errors"
	"io"
)

const (
	zstdMagic        uint32 = 0xFD2FB528
	skippableMagic   uint32 = 0x184D2A50
	skippableMask    uint32 = 0xFFFFFFF0
	defaultMaxWindow        = 128 << 20
	maxBlockSize            = 128 << 10
)

// DecodeOptions controls decoder limits and memory usage.
type DecodeOptions struct {
	MaxWindow uint64 // max allowed window size in bytes; 0 = sensible default (128<<20)
	MaxMemory uint64 // if >0: for DecodeAll, max decoded output bytes (return ErrSizeExceeded); also bound decoder allocations
	LowMem    bool
}

var (
	// ErrSizeExceeded is returned when decoded output exceeds DecodeOptions.MaxMemory.
	ErrSizeExceeded = errors.New("zstd: decoded size exceeds limit")
	// ErrWindowTooLarge is returned when a frame requires a window larger than
	// DecodeOptions.MaxWindow (or larger than the streaming decoder may retain
	// under DecodeOptions.MaxMemory).
	ErrWindowTooLarge = errors.New("zstd: window size exceeds limit")
)

// byteSource feeds the frame decoder either from an in-memory slice
// (DecodeAll) or from a streaming reader.
type byteSource struct {
	mem []byte
	br  *bufio.Reader
}

func (s *byteSource) readFull(p []byte) error {
	if len(p) == 0 {
		return nil
	}
	if s.br == nil {
		if len(s.mem) < len(p) {
			return io.ErrUnexpectedEOF
		}
		copy(p, s.mem[:len(p)])
		s.mem = s.mem[len(p):]
		return nil
	}
	_, err := io.ReadFull(s.br, p)
	return err
}

func (s *byteSource) readExact(p []byte) error {
	err := s.readFull(p)
	if err == io.EOF || err == io.ErrUnexpectedEOF {
		return errTruncated
	}
	return err
}

func (s *byteSource) readByte() (byte, error) {
	var b [1]byte
	if err := s.readExact(b[:]); err != nil {
		return 0, err
	}
	return b[0], nil
}

// readMagic reads a 4-byte little-endian magic number.  clean reports a clean
// end of input at a frame boundary (no bytes were available).
func (s *byteSource) readMagic() (u uint32, clean bool, err error) {
	var b [4]byte
	if s.br == nil {
		if len(s.mem) == 0 {
			return 0, true, nil
		}
		if len(s.mem) < 4 {
			return 0, false, errTruncated
		}
		u = binary.LittleEndian.Uint32(s.mem[:4])
		s.mem = s.mem[4:]
		return u, false, nil
	}
	n, err := io.ReadFull(s.br, b[:])
	if err != nil {
		if err == io.EOF && n == 0 {
			return 0, true, nil
		}
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			return 0, false, errTruncated
		}
		return 0, false, err
	}
	return binary.LittleEndian.Uint32(b[:]), false, nil
}

func (s *byteSource) skip(n uint64) error {
	if n == 0 {
		return nil
	}
	if s.br == nil {
		if uint64(len(s.mem)) < n {
			return errTruncated
		}
		s.mem = s.mem[n:]
		return nil
	}
	if _, err := io.CopyN(io.Discard, s.br, int64(n)); err != nil {
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			return errTruncated
		}
		return err
	}
	return nil
}

type frameHeader struct {
	hasFCS        bool
	fcs           uint64
	checksum      bool
	singleSegment bool
	windowSize    uint64
}

// readFrameHeader parses the frame header fields that follow the magic number.
func readFrameHeader(src *byteSource, maxWindow uint64) (frameHeader, error) {
	var fh frameHeader
	fhd, err := src.readByte()
	if err != nil {
		return fh, err
	}
	if fhd&0x08 != 0 {
		return fh, corruptf("reserved bit set in frame header descriptor 0x%02x", fhd)
	}
	fcsFlag := fhd >> 6
	single := fhd&0x20 != 0
	checksum := fhd&0x04 != 0
	didFlag := fhd & 3

	var wd byte
	if !single {
		if wd, err = src.readByte(); err != nil {
			return fh, err
		}
	}
	var dictID uint64
	didBytes := 0
	switch didFlag {
	case 1:
		didBytes = 1
	case 2:
		didBytes = 2
	case 3:
		didBytes = 4
	}
	for i := 0; i < didBytes; i++ {
		b, err := src.readByte()
		if err != nil {
			return fh, err
		}
		dictID |= uint64(b) << (8 * uint(i))
	}
	if dictID != 0 {
		return fh, errfmt.Errorf("zstd: dictionary ID %d is not supported", dictID)
	}
	fcsSize := 0
	switch fcsFlag {
	case 0:
		if single {
			fcsSize = 1
		}
	case 1:
		fcsSize = 2
	case 2:
		fcsSize = 4
	case 3:
		fcsSize = 8
	}
	var fcs uint64
	for i := 0; i < fcsSize; i++ {
		b, err := src.readByte()
		if err != nil {
			return fh, err
		}
		fcs |= uint64(b) << (8 * uint(i))
	}
	if fcsSize == 2 {
		fcs += 256
	}
	fh.hasFCS = fcsSize > 0
	fh.fcs = fcs
	fh.checksum = checksum
	fh.singleSegment = single
	if single {
		fh.windowSize = fcs
	} else {
		exp := uint(wd >> 3)
		mant := uint64(wd & 7)
		base := uint64(1) << (10 + exp)
		fh.windowSize = base + (base>>3)*mant
	}
	if fh.windowSize > maxWindow {
		return fh, errfmt.Errorf("%w: frame window %d exceeds limit %d", ErrWindowTooLarge, fh.windowSize, maxWindow)
	}
	return fh, nil
}

// frameState is the per-frame decoding state.  It is reset for every frame.
type frameState struct {
	windowSize uint64
	memCap     uint64 // effective max history retention (window, possibly capped by MaxMemory)
	ringMax    uint64
	blockMax   int

	hasFCS   bool
	fcs      uint64
	checksum bool

	total uint64
	hist  []byte
	xxh   xxh64State

	huf   *hufTable
	llTbl *fseTable
	ofTbl *fseTable
	mlTbl *fseTable
	rep   [3]uint64

	inBuf  []byte
	litBuf []byte
	blkBuf []byte
}

func (fs *frameState) release() {
	fs.hist = nil
	fs.inBuf = nil
	fs.litBuf = nil
	fs.blkBuf = nil
}

// Decoder decompresses zstd streams.  Create one with NewReader (streaming)
// or NewDecoder (reusable DecodeAll).
type Decoder struct {
	opts      DecodeOptions
	maxWindow uint64
	maxMem    uint64
	src       byteSource
	fs        frameState

	inFrame    bool
	pending    []byte
	pendingOff int
	closed     bool
	err        error
}

func newDecoder(opts DecodeOptions) *Decoder {
	mw := opts.MaxWindow
	if mw == 0 {
		mw = defaultMaxWindow
	}
	return &Decoder{opts: opts, maxWindow: mw, maxMem: opts.MaxMemory}
}

// NewReader returns a streaming decoder reading from r.  Frame headers and
// blocks are parsed lazily as Read is called; the stream is never buffered
// in full.
func NewReader(r io.Reader, opts DecodeOptions) (*Decoder, error) {
	if r == nil {
		return nil, errors.New("zstd: nil reader")
	}
	d := newDecoder(opts)
	bufSize := 32 << 10
	if opts.LowMem {
		bufSize = 4 << 10
	}
	d.src.br = bufio.NewReaderSize(r, bufSize)
	return d, nil
}

// NewDecoder returns a decoder for use with the DecodeAll method.
func NewDecoder(opts DecodeOptions) (*Decoder, error) {
	return newDecoder(opts), nil
}

// startFrame initializes per-frame state from a parsed frame header.
func (d *Decoder) startFrame(fh *frameHeader, decodeAll bool) error {
	if decodeAll && d.maxMem > 0 && fh.hasFCS && fh.fcs > d.maxMem {
		return ErrSizeExceeded
	}
	fs := &d.fs
	fs.windowSize = fh.windowSize
	fs.hasFCS = fh.hasFCS
	fs.fcs = fh.fcs
	fs.checksum = fh.checksum
	fs.total = 0
	fs.hist = fs.hist[:0]
	if fh.checksum {
		fs.xxh.reset()
	}
	fs.huf = nil
	fs.llTbl = nil
	fs.ofTbl = nil
	fs.mlTbl = nil
	fs.rep = [3]uint64{1, 4, 8}

	bm := fh.windowSize
	if bm > maxBlockSize {
		bm = maxBlockSize
	}
	fs.blockMax = int(bm)

	retain := fh.windowSize
	if d.maxMem > 0 && d.maxMem < retain {
		retain = d.maxMem
	}
	fs.memCap = retain
	if retain == 0 {
		fs.ringMax = 0
	} else {
		fs.ringMax = nextPow2(retain)
		if fs.ringMax < retain {
			fs.ringMax = 1 << 63
		}
	}
	if fs.blockMax > 0 {
		if cap(fs.blkBuf) < fs.blockMax {
			fs.blkBuf = make([]byte, fs.blockMax)
		}
		fs.blkBuf = fs.blkBuf[:fs.blockMax]
	} else {
		fs.blkBuf = fs.blkBuf[:0]
	}
	return nil
}

// ensureRing grows the power-of-two history ring lazily so it can hold the
// most recent bytes needed for back-references (bounded by the window).
func (fs *frameState) ensureRing(total uint64) {
	if fs.ringMax == 0 {
		return
	}
	want := total
	if want > fs.ringMax {
		want = fs.ringMax
	}
	if want > fs.windowSize {
		want = fs.windowSize
	}
	if uint64(len(fs.hist)) >= want {
		return
	}
	newCap := uint64(1024)
	if newCap > fs.ringMax {
		newCap = fs.ringMax
	}
	for newCap < want {
		newCap <<= 1
	}
	if newCap > fs.ringMax {
		newCap = fs.ringMax
	}
	old := fs.hist
	oldCap := uint64(len(old))
	var nh []byte
	if oldCap == 0 && uint64(cap(old)) >= newCap {
		nh = old[:newCap]
	} else {
		nh = make([]byte, newCap)
	}
	if oldCap > 0 {
		keep := fs.total
		if keep > oldCap {
			keep = oldCap
		}
		start := fs.total - keep
		nmask := newCap - 1
		omask := oldCap - 1
		for i := uint64(0); i < keep; i++ {
			pos := start + i
			nh[pos&nmask] = old[pos&omask]
		}
	}
	fs.hist = nh
}

// commit appends a decoded block to the frame history, checksum and counters.
func (fs *frameState) commit(block []byte) error {
	if len(block) == 0 {
		return nil
	}
	newTotal := fs.total + uint64(len(block))
	if fs.hasFCS && newTotal > fs.fcs {
		return corruptf("decoded size exceeds frame content size")
	}
	fs.ensureRing(newTotal)
	if len(fs.hist) > 0 {
		mask := uint64(len(fs.hist)) - 1
		base := fs.total
		ringLen := len(fs.hist)
		for off := 0; off < len(block); {
			start := int((base + uint64(off)) & mask)
			n := ringLen - start
			if n > len(block)-off {
				n = len(block) - off
			}
			copy(fs.hist[start:start+n], block[off:off+n])
			off += n
		}
	}
	if fs.checksum {
		fs.xxh.update(block)
	}
	fs.total = newTotal
	return nil
}

// copyMatch copies ml bytes from offset bytes back into out at op.  Sources
// may be in the history ring (previous blocks) or earlier in out itself, and
// copies may overlap.
func (fs *frameState) copyMatch(out []byte, op int, offset uint64, ml int) error {
	absDst := fs.total + uint64(op)
	absSrc := absDst - offset
	n := ml
	if absSrc < fs.total {
		retained := uint64(len(fs.hist))
		if retained > fs.total {
			retained = fs.total
		}
		if absSrc < fs.total-retained {
			if fs.memCap < fs.windowSize {
				return errfmt.Errorf("%w: required history is not retained under MaxMemory", ErrWindowTooLarge)
			}
			return corruptf("match offset references unavailable history")
		}
		ringBytes := int(fs.total - absSrc)
		if ringBytes > n {
			ringBytes = n
		}
		hl := len(fs.hist)
		if hl == 0 {
			return corruptf("match offset references unavailable history")
		}
		mask := uint64(hl) - 1
		start := int(absSrc & mask)
		first := hl - start
		if first > ringBytes {
			first = ringBytes
		}
		copy(out[op:op+first], fs.hist[start:start+first])
		if ringBytes > first {
			rest := ringBytes - first
			copy(out[op+first:op+ringBytes], fs.hist[:rest])
		}
		op += ringBytes
		n -= ringBytes
		absSrc += uint64(ringBytes)
	}
	if n > 0 {
		srcIdx := int(absSrc - fs.total)
		if offset >= uint64(n) {
			copy(out[op:op+n], out[srcIdx:srcIdx+n])
		} else {
			srcBase := srcIdx
			avail := int(offset)
			if avail <= 0 {
				return corruptf("invalid match offset")
			}
			for n > 0 {
				c := avail
				if c > n {
					c = n
				}
				copy(out[op:op+c], out[srcBase:srcBase+c])
				op += c
				n -= c
				avail += c
			}
		}
	}
	return nil
}

func (fs *frameState) inBufFor(n int) []byte {
	if cap(fs.inBuf) < n {
		fs.inBuf = make([]byte, n)
	}
	return fs.inBuf[:n]
}

// finishFrame validates the frame content size and checksum.
func (d *Decoder) finishFrame() error {
	fs := &d.fs
	if fs.hasFCS && fs.total != fs.fcs {
		return corruptf("frame content size mismatch: decoded %d bytes, declared %d", fs.total, fs.fcs)
	}
	if fs.checksum {
		var b [4]byte
		if err := d.src.readExact(b[:]); err != nil {
			return err
		}
		want := binary.LittleEndian.Uint32(b[:])
		got := uint32(fs.xxh.digest())
		if want != got {
			return corruptf("content checksum mismatch: got %08x, want %08x", got, want)
		}
	}
	return nil
}

// readBlock reads one block (header + content) and decodes it.  The returned
// slice aliases internal scratch buffers and is valid until the next block is
// decoded.
func (d *Decoder) readBlock(src *byteSource) ([]byte, bool, error) {
	fs := &d.fs
	var hb [3]byte
	if err := src.readExact(hb[:]); err != nil {
		return nil, false, err
	}
	v := uint32(hb[0]) | uint32(hb[1])<<8 | uint32(hb[2])<<16
	last := v&1 != 0
	btype := (v >> 1) & 3
	bsize := int(v >> 3)
	switch btype {
	case 0: // Raw_Block
		if bsize > fs.blockMax {
			return nil, false, corruptf("raw block size %d exceeds block maximum %d", bsize, fs.blockMax)
		}
		if bsize == 0 {
			return nil, last, nil
		}
		buf := fs.inBufFor(bsize)
		if err := src.readExact(buf); err != nil {
			return nil, false, err
		}
		return buf, last, nil
	case 1: // RLE_Block
		if bsize > fs.blockMax {
			return nil, false, corruptf("RLE block size %d exceeds block maximum %d", bsize, fs.blockMax)
		}
		b, err := src.readByte()
		if err != nil {
			return nil, false, err
		}
		if bsize == 0 {
			return nil, last, nil
		}
		if cap(fs.blkBuf) < bsize {
			fs.blkBuf = make([]byte, bsize)
		}
		out := fs.blkBuf[:bsize]
		for i := range out {
			out[i] = b
		}
		return out, last, nil
	case 2: // Compressed_Block
		if bsize == 0 {
			return nil, false, corruptf("empty compressed block")
		}
		if bsize > fs.blockMax {
			return nil, false, corruptf("compressed block size %d exceeds block maximum %d", bsize, fs.blockMax)
		}
		buf := fs.inBufFor(bsize)
		if err := src.readExact(buf); err != nil {
			return nil, false, err
		}
		out, err := d.decodeCompressedBlock(buf)
		if err != nil {
			return nil, false, err
		}
		return out, last, nil
	default:
		return nil, false, corruptf("reserved block type 3")
	}
}

func (d *Decoder) decodeCompressedBlock(src []byte) ([]byte, error) {
	lits, consumed, err := d.decodeLiterals(src)
	if err != nil {
		return nil, err
	}
	if consumed > len(src) {
		return nil, corruptf("literals section overruns block")
	}
	op, err := d.decodeSequences(src[consumed:], lits)
	if err != nil {
		return nil, err
	}
	return d.fs.blkBuf[:op], nil
}

func (d *Decoder) decodeLiterals(src []byte) ([]byte, int, error) {
	fs := &d.fs
	if len(src) < 1 {
		return nil, 0, corruptf("empty compressed block")
	}
	b0 := src[0]
	litType := b0 & 3
	format := (b0 >> 2) & 3

	switch litType {
	case 0, 1: // Raw / RLE literals
		hdrSize := 1
		regen := int(b0 >> 3)
		switch format {
		case 0, 2:
			// one-byte header
		case 1:
			hdrSize = 2
			if len(src) < hdrSize {
				return nil, 0, corruptf("truncated literals header")
			}
			regen = int(b0>>4) | int(src[1])<<4
		case 3:
			hdrSize = 3
			if len(src) < hdrSize {
				return nil, 0, corruptf("truncated literals header")
			}
			regen = int(b0>>4) | int(src[1])<<4 | int(src[2])<<12
		}
		if regen > fs.blockMax {
			return nil, 0, corruptf("literals size %d exceeds block maximum %d", regen, fs.blockMax)
		}
		if litType == 0 {
			if regen > len(src)-hdrSize {
				return nil, 0, corruptf("truncated raw literals")
			}
			return src[hdrSize : hdrSize+regen], hdrSize + regen, nil
		}
		if len(src) < hdrSize+1 {
			return nil, 0, corruptf("truncated RLE literals")
		}
		if cap(fs.litBuf) < regen {
			fs.litBuf = make([]byte, regen)
		}
		lits := fs.litBuf[:regen]
		for i := range lits {
			lits[i] = src[hdrSize]
		}
		return lits, hdrSize + 1, nil

	default: // 2 = Compressed_Literals_Block, 3 = Treeless_Literals_Block
		var hdrSize, regen, compSize int
		fourStreams := false
		switch format {
		case 0, 1:
			hdrSize = 3
			if len(src) < hdrSize {
				return nil, 0, corruptf("truncated literals header")
			}
			v := uint32(src[0]) | uint32(src[1])<<8 | uint32(src[2])<<16
			regen = int((v >> 4) & 0x3ff)
			compSize = int((v >> 14) & 0x3ff)
			fourStreams = format == 1
		case 2:
			hdrSize = 4
			if len(src) < hdrSize {
				return nil, 0, corruptf("truncated literals header")
			}
			v := uint32(src[0]) | uint32(src[1])<<8 | uint32(src[2])<<16 | uint32(src[3])<<24
			regen = int((v >> 4) & 0x3fff)
			compSize = int((v >> 18) & 0x3fff)
			fourStreams = true
		case 3:
			hdrSize = 5
			if len(src) < hdrSize {
				return nil, 0, corruptf("truncated literals header")
			}
			v := uint64(src[0]) | uint64(src[1])<<8 | uint64(src[2])<<16 |
				uint64(src[3])<<24 | uint64(src[4])<<32
			regen = int((v >> 4) & 0x3ffff)
			compSize = int((v >> 22) & 0x3ffff)
			fourStreams = true
		}
		if regen > fs.blockMax {
			return nil, 0, corruptf("literals size %d exceeds block maximum %d", regen, fs.blockMax)
		}
		if compSize > len(src)-hdrSize {
			return nil, 0, corruptf("compressed literals overrun block")
		}
		content := src[hdrSize : hdrSize+compSize]
		consumed := hdrSize + compSize
		var tbl *hufTable
		if litType == 2 {
			t, treeSize, err := readHufTreeDescription(content)
			if err != nil {
				return nil, 0, err
			}
			fs.huf = t
			tbl = t
			content = content[treeSize:]
		} else {
			if fs.huf == nil {
				return nil, 0, corruptf("treeless literals without previous Huffman table")
			}
			tbl = fs.huf
		}
		if cap(fs.litBuf) < regen {
			fs.litBuf = make([]byte, regen)
		}
		lits := fs.litBuf[:regen]
		if !fourStreams {
			if len(content) == 0 {
				return nil, 0, corruptf("missing Huffman literals stream")
			}
			if err := decodeHufStream(lits, content, tbl); err != nil {
				return nil, 0, err
			}
		} else {
			if len(content) < 6 {
				return nil, 0, corruptf("truncated jump table")
			}
			s1 := int(binary.LittleEndian.Uint16(content[0:2]))
			s2 := int(binary.LittleEndian.Uint16(content[2:4]))
			s3 := int(binary.LittleEndian.Uint16(content[4:6]))
			streams := content[6:]
			total := len(streams)
			if s1+s2+s3 > total {
				return nil, 0, corruptf("invalid jump table sizes")
			}
			s4 := total - s1 - s2 - s3
			if s1 == 0 || s2 == 0 || s3 == 0 || s4 == 0 {
				return nil, 0, corruptf("empty Huffman stream")
			}
			seg := (regen + 3) / 4
			lastSize := regen - 3*seg
			if lastSize < 0 {
				return nil, 0, corruptf("invalid 4-stream literals size")
			}
			sizes := [4]int{seg, seg, seg, lastSize}
			lens := [4]int{s1, s2, s3, s4}
			p := 0
			for i := 0; i < 4; i++ {
				part := streams[:lens[i]]
				if sizes[i] > 0 {
					if err := decodeHufStream(lits[p:p+sizes[i]], part, tbl); err != nil {
						return nil, 0, err
					}
				} else {
					if _, err := newRevBitReader(part); err != nil {
						return nil, 0, err
					}
				}
				p += sizes[i]
				streams = streams[lens[i]:]
			}
		}
		return lits, consumed, nil
	}
}

// decodeSeqCount parses Number_of_Sequences at the start of a sequences
// section, returning the count and the number of header bytes consumed.
func decodeSeqCount(src []byte) (nbSeq, pos int, err error) {
	if len(src) == 0 {
		return 0, 0, corruptf("missing sequences section")
	}
	b0 := src[0]
	switch {
	case b0 == 0:
		return 0, 1, nil
	case b0 < 128:
		return int(b0), 1, nil
	case b0 < 255:
		if len(src) < 2 {
			return 0, 0, corruptf("truncated sequence count")
		}
		return ((int(b0) - 128) << 8) + int(src[1]), 2, nil
	default:
		if len(src) < 3 {
			return 0, 0, corruptf("truncated sequence count")
		}
		return int(src[1]) + (int(src[2]) << 8) + 0x7F00, 3, nil
	}
}

// decodeSequences parses the sequences section and executes it into the block
// output buffer.  It returns the number of decoded bytes of the block.
func (d *Decoder) decodeSequences(seqSrc []byte, lits []byte) (int, error) {
	fs := &d.fs
	blockMax := fs.blockMax
	out := fs.blkBuf[:blockMax]
	nbSeq, pos, err := decodeSeqCount(seqSrc)
	if err != nil {
		return 0, err
	}
	if nbSeq == 0 {
		if pos != len(seqSrc) {
			return 0, corruptf("trailing bytes after zero-sequence header")
		}
		if len(lits) > blockMax {
			return 0, corruptf("literals exceed block size")
		}
		copy(out, lits)
		return len(lits), nil
	}
	if nbSeq > blockMax/3 {
		return 0, corruptf("sequence count %d too large for block", nbSeq)
	}
	if pos >= len(seqSrc) {
		return 0, corruptf("missing sequence compression modes")
	}
	modes := seqSrc[pos]
	pos++
	if modes&3 != 0 {
		return 0, corruptf("reserved bits set in sequence compression modes")
	}
	llMode := modes >> 6
	ofMode := (modes >> 4) & 3
	mlMode := (modes >> 2) & 3

	parseTable := func(mode uint8, maxSym int, maxLog uint8, prev, predef *fseTable) (*fseTable, error) {
		switch mode {
		case 0:
			return predef, nil
		case 1:
			if pos >= len(seqSrc) {
				return nil, corruptf("truncated RLE sequence table")
			}
			sym := seqSrc[pos]
			pos++
			if int(sym) > maxSym {
				return nil, corruptf("RLE symbol %d out of range", sym)
			}
			return newRLEFseTable(sym), nil
		case 2:
			norm, _, log, used, err := readFseNCount(seqSrc[pos:], maxSym, maxLog)
			if err != nil {
				return nil, err
			}
			pos += used
			return buildFSETable(norm, log)
		default: // 3 = Repeat_Mode
			if prev == nil {
				return nil, corruptf("repeat mode without a previous FSE table")
			}
			return prev, nil
		}
	}
	llTbl, err := parseTable(llMode, 35, 9, fs.llTbl, llPredefinedTable)
	if err != nil {
		return 0, err
	}
	ofTbl, err := parseTable(ofMode, 31, 8, fs.ofTbl, ofPredefinedTable)
	if err != nil {
		return 0, err
	}
	mlTbl, err := parseTable(mlMode, 52, 9, fs.mlTbl, mlPredefinedTable)
	if err != nil {
		return 0, err
	}
	fs.llTbl, fs.ofTbl, fs.mlTbl = llTbl, ofTbl, mlTbl

	if pos >= len(seqSrc) {
		return 0, corruptf("missing sequences bitstream")
	}
	br, err := newRevBitReader(seqSrc[pos:])
	if err != nil {
		return 0, err
	}
	lls, ok := br.read(llTbl.log)
	if !ok {
		return 0, corruptf("truncated sequences bitstream")
	}
	ofs, ok := br.read(ofTbl.log)
	if !ok {
		return 0, corruptf("truncated sequences bitstream")
	}
	mls, ok := br.read(mlTbl.log)
	if !ok {
		return 0, corruptf("truncated sequences bitstream")
	}
	llState, ofState, mlState := int(lls), int(ofs), int(mls)
	llEntries, ofEntries, mlEntries := llTbl.entries, ofTbl.entries, mlTbl.entries

	lp := 0
	op := 0
	for i := 0; i < nbSeq; i++ {
		if llState >= len(llEntries) || ofState >= len(ofEntries) || mlState >= len(mlEntries) {
			return 0, corruptf("FSE state out of range")
		}
		eLL := llEntries[llState]
		eOF := ofEntries[ofState]
		eML := mlEntries[mlState]
		llCode, ofCode, mlCode := eLL.symbol, eOF.symbol, eML.symbol
		if llCode > 35 || mlCode > 52 || ofCode > 31 {
			return 0, corruptf("sequence code out of range (ll=%d of=%d ml=%d)", llCode, ofCode, mlCode)
		}
		ofExtra, ok := br.read(ofCode)
		if !ok {
			return 0, corruptf("sequences bitstream underflow")
		}
		mlExtra, ok := br.read(mlBitsTab[mlCode])
		if !ok {
			return 0, corruptf("sequences bitstream underflow")
		}
		llExtra, ok := br.read(llBitsTab[llCode])
		if !ok {
			return 0, corruptf("sequences bitstream underflow")
		}
		if i < nbSeq-1 {
			v, ok := br.read(eLL.nbBits)
			if !ok {
				return 0, corruptf("sequences bitstream underflow")
			}
			llState = int(eLL.newState) + int(v)
			v, ok = br.read(eML.nbBits)
			if !ok {
				return 0, corruptf("sequences bitstream underflow")
			}
			mlState = int(eML.newState) + int(v)
			v, ok = br.read(eOF.nbBits)
			if !ok {
				return 0, corruptf("sequences bitstream underflow")
			}
			ofState = int(eOF.newState) + int(v)
		}
		ll := uint64(llBaseTab[llCode]) + uint64(llExtra)
		ml := int(uint64(mlBaseTab[mlCode]) + uint64(mlExtra))
		ov := (uint64(1) << ofCode) + uint64(ofExtra)

		// Copy literals.
		if ll > uint64(len(lits)-lp) {
			return 0, corruptf("sequence literals exceed literals section")
		}
		if ll > uint64(blockMax-op) {
			return 0, corruptf("block output exceeds maximum size")
		}
		copy(out[op:op+int(ll)], lits[lp:lp+int(ll)])
		op += int(ll)
		lp += int(ll)

		// Resolve offset / repeat offset.
		var offset uint64
		if ov > 3 {
			offset = ov - 3
			fs.rep[2] = fs.rep[1]
			fs.rep[1] = fs.rep[0]
			fs.rep[0] = offset
		} else {
			repCode := int(ov) - 1
			if ll == 0 {
				repCode++
			}
			switch repCode {
			case 0:
				offset = fs.rep[0]
			case 1:
				offset = fs.rep[1]
				fs.rep[1] = fs.rep[0]
				fs.rep[0] = offset
			case 2:
				offset = fs.rep[2]
				fs.rep[2] = fs.rep[1]
				fs.rep[1] = fs.rep[0]
				fs.rep[0] = offset
			case 3:
				if fs.rep[0] == 0 {
					return 0, corruptf("invalid repeat offset")
				}
				r1 := fs.rep[0]
				offset = r1 - 1
				fs.rep[2] = fs.rep[1]
				fs.rep[1] = r1
				fs.rep[0] = offset
			}
		}
		if offset == 0 || offset > fs.windowSize {
			return 0, corruptf("offset %d outside window size %d", offset, fs.windowSize)
		}
		curPos := fs.total + uint64(op)
		if offset > curPos {
			return 0, corruptf("offset %d exceeds decoded position %d", offset, curPos)
		}
		if ml > blockMax-op {
			return 0, corruptf("match exceeds block maximum size")
		}
		if err := fs.copyMatch(out, op, offset, ml); err != nil {
			return 0, err
		}
		op += ml
	}
	if br.bitPos != 0 {
		return 0, corruptf("sequences bitstream has %d unconsumed bits", br.bitPos)
	}
	rem := len(lits) - lp
	if rem > blockMax-op {
		return 0, corruptf("block output exceeds maximum size")
	}
	copy(out[op:op+rem], lits[lp:])
	op += rem
	return op, nil
}

// Read implements io.Reader, returning decompressed data from the stream.
func (d *Decoder) Read(p []byte) (int, error) {
	if d.closed {
		return 0, errClosed
	}
	if d.err != nil {
		return 0, d.err
	}
	if len(p) == 0 {
		return 0, nil
	}
	for d.pendingOff >= len(d.pending) {
		if err := d.advance(); err != nil {
			d.err = err
			return 0, err
		}
	}
	n := copy(p, d.pending[d.pendingOff:])
	d.pendingOff += n
	return n, nil
}

// advance decodes blocks until a non-empty pending buffer is available, the
// stream ends (io.EOF) or an error occurs.
func (d *Decoder) advance() error {
	for {
		if d.pendingOff < len(d.pending) {
			return nil
		}
		d.pending = nil
		d.pendingOff = 0
		if !d.inFrame {
			magic, clean, err := d.src.readMagic()
			if err != nil {
				return err
			}
			if clean {
				return io.EOF
			}
			if magic&skippableMask == skippableMagic {
				var sz [4]byte
				if err := d.src.readExact(sz[:]); err != nil {
					return err
				}
				if err := d.src.skip(uint64(binary.LittleEndian.Uint32(sz[:]))); err != nil {
					return err
				}
				continue
			}
			if magic != zstdMagic {
				return corruptf("invalid frame magic 0x%08x", magic)
			}
			fh, err := readFrameHeader(&d.src, d.maxWindow)
			if err != nil {
				return err
			}
			if err := d.startFrame(&fh, false); err != nil {
				return err
			}
			d.inFrame = true
		}
		out, last, err := d.readBlock(&d.src)
		if err != nil {
			return err
		}
		if len(out) > 0 {
			if err := d.fs.commit(out); err != nil {
				return err
			}
			d.pending = out
			d.pendingOff = 0
		}
		if last {
			if err := d.finishFrame(); err != nil {
				return err
			}
			d.inFrame = false
		}
		if len(out) > 0 {
			return nil
		}
	}
}

// Close releases decoder resources.  It does not close the underlying reader.
func (d *Decoder) Close() error {
	if d.closed {
		return nil
	}
	d.closed = true
	d.inFrame = false
	d.pending = nil
	d.pendingOff = 0
	d.src = byteSource{}
	d.fs.release()
	return nil
}

// DecodeAll decodes all concatenated frames in src, appending the result to
// dst.  The decoder is reusable: internal state is reset on every call.
func (d *Decoder) DecodeAll(src, dst []byte) ([]byte, error) {
	if d.closed {
		return dst, errClosed
	}
	d.inFrame = false
	d.pending = nil
	d.pendingOff = 0
	d.err = nil
	d.src = byteSource{mem: src}
	out := dst
	baseLen := len(dst)
	defer func() {
		d.src = byteSource{}
		d.fs.hist = d.fs.hist[:0]
		if d.opts.LowMem {
			d.fs.release()
		}
	}()
	for {
		magic, clean, err := d.src.readMagic()
		if err != nil {
			return out, err
		}
		if clean {
			return out, nil
		}
		if magic&skippableMask == skippableMagic {
			var sz [4]byte
			if err := d.src.readExact(sz[:]); err != nil {
				return out, err
			}
			if err := d.src.skip(uint64(binary.LittleEndian.Uint32(sz[:]))); err != nil {
				return out, err
			}
			continue
		}
		if magic != zstdMagic {
			return out, corruptf("invalid frame magic 0x%08x", magic)
		}
		fh, err := readFrameHeader(&d.src, d.maxWindow)
		if err != nil {
			return out, err
		}
		if err := d.startFrame(&fh, true); err != nil {
			return out, err
		}
		for {
			outBlock, last, err := d.readBlock(&d.src)
			if err != nil {
				return out, err
			}
			if len(outBlock) > 0 {
				if d.maxMem > 0 && uint64(len(out)-baseLen)+uint64(len(outBlock)) > d.maxMem {
					return out, ErrSizeExceeded
				}
				if err := d.fs.commit(outBlock); err != nil {
					return out, err
				}
				out = append(out, outBlock...)
			}
			if last {
				if err := d.finishFrame(); err != nil {
					return out, err
				}
				break
			}
		}
	}
}

// DecodeAll decodes all concatenated frames in src, appending the result to
// dst and returning the extended slice.
func DecodeAll(src, dst []byte, opts DecodeOptions) ([]byte, error) {
	d, _ := NewDecoder(opts)
	return d.DecodeAll(src, dst)
}
