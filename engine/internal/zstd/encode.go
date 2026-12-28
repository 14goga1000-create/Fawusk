package zstd

import (
	"encoding/binary"
	"errors"
	"io"
	"math/bits"
)

// EncoderLevel selects the compression effort.
type EncoderLevel int

const (
	SpeedFastest EncoderLevel = iota
	SpeedDefault
	SpeedBestCompression
)

// EncodeOptions configures an Encoder.
type EncodeOptions struct {
	Level           EncoderLevel
	WindowSize      uint64 // desired max window in bytes; 0 = default (1 MiB); clamped to [1 KiB, 8 MiB]
	Concurrency     int    // ignored
	LowerEncoderMem bool   // ignored
}

const (
	encBlockSize    = 128 << 10
	encMaxWindow    = 8 << 20
	encMinWindow    = 1 << 10
	encDefaultWin   = 1 << 20
	minCompressLen  = 12
	blockRaw        = 0
	blockRLE        = 1
	blockCompressed = 2
)

// windowDescriptor converts a requested window size (bytes) into a zstd
// Window_Descriptor byte and the actual window size it represents.
func windowDescriptor(w uint64) (desc byte, actual uint64) {
	if w < encMinWindow {
		w = encMinWindow
	}
	if w > encMaxWindow {
		w = encMaxWindow
	}
	exp := 0
	for exp < 31 && (uint64(1)<<uint(10+exp+1)) <= w {
		exp++
	}
	base := uint64(1) << uint(10+exp)
	mant := (w - base) / (base >> 3)
	if mant > 7 {
		mant = 7
	}
	actual = base + (base>>3)*mant
	desc = byte(exp<<3) | byte(mant)
	return desc, actual
}

func appendBlockHeader(dst []byte, btype int, size int, last bool) []byte {
	v := uint32(size)<<3 | uint32(btype)<<1
	if last {
		v |= 1
	}
	return append(dst, byte(v), byte(v>>8), byte(v>>16))
}

// appendLitHeader appends the literals section header for Raw (litType 0) or
// RLE (litType 1) literals.
func appendLitHeader(dst []byte, litType byte, size int) []byte {
	switch {
	case size <= 31:
		return append(dst, byte(size)<<3|litType)
	case size <= 4095:
		return append(dst, byte(size&0xF)<<4|0x04|litType, byte(size>>4))
	default:
		return append(dst, byte(size&0xF)<<4|0x0C|litType, byte(size>>4), byte(size>>12))
	}
}

func appendSeqCount(dst []byte, n int) []byte {
	switch {
	case n < 128:
		return append(dst, byte(n))
	case n < 0x7F00:
		return append(dst, byte(128+(n>>8)), byte(n))
	default:
		v := n - 0x7F00
		return append(dst, 255, byte(v), byte(v>>8))
	}
}

func llCodeFor(ll uint32) (code uint8, extra uint32, nb uint8) {
	if ll < 16 {
		return uint8(ll), 0, 0
	}
	for c := 35; c >= 16; c-- {
		if llBaseTab[c] <= ll {
			return uint8(c), ll - llBaseTab[c], llBitsTab[c]
		}
	}
	return 0, 0, 0
}

func mlCodeFor(ml uint32) (code uint8, extra uint32, nb uint8) {
	if ml < 35 {
		return uint8(ml - 3), 0, 0
	}
	for c := 52; c >= 32; c-- {
		if mlBaseTab[c] <= ml {
			return uint8(c), ml - mlBaseTab[c], mlBitsTab[c]
		}
	}
	return 0, 0, 0
}

// matcher is a hash-chain LZ77 match finder over a contiguous byte buffer.
// Positions are stored as absolute frame offsets; data index = pos - base.
type matcher struct {
	window   uint32
	ringMask uint32
	head     []int64
	prev     []int32 // distance to previous position in the hash chain (0 = none)
}

const (
	matcherHashBits = 16
	matcherHashSize = 1 << matcherHashBits
)

func (m *matcher) reset(window uint64) {
	if len(m.head) == 0 {
		m.head = make([]int64, matcherHashSize)
	} else {
		clear(m.head)
	}
	ringCap := nextPow2(window)
	if ringCap == 0 {
		ringCap = 1
	}
	if uint64(cap(m.prev)) < ringCap {
		m.prev = make([]int32, ringCap)
	} else {
		m.prev = m.prev[:ringCap]
	}
	m.window = uint32(window)
	m.ringMask = uint32(ringCap - 1)
}

func hash4(data []byte, idx int) uint32 {
	return (binary.LittleEndian.Uint32(data[idx:]) * 2654435761) >> (32 - matcherHashBits)
}

func (m *matcher) insert(data []byte, idx int, base int64) {
	h := hash4(data, idx)
	p := base + int64(idx)
	delta := int32(0)
	if hp := m.head[h]; hp > 0 {
		d := p - (hp - 1)
		if d > 0 && d <= int64(m.window) {
			delta = int32(d)
		}
	}
	m.prev[uint32(p)&m.ringMask] = delta
	m.head[h] = p + 1
}

// findAndInsert searches for the longest match at data[idx:] (limited to
// maxLen bytes), then inserts position idx into the hash chains.
func (m *matcher) findAndInsert(data []byte, idx int, base int64, maxLen, maxChain, niceLen int) (bestLen, bestOff int) {
	head := m.head
	prev := m.prev
	ringMask := m.ringMask
	window := int64(m.window)
	cur4 := binary.LittleEndian.Uint32(data[idx:])
	h := (cur4 * 2654435761) >> (32 - matcherHashBits)
	p := base + int64(idx)
	minPos := p - window
	if minPos < base {
		minPos = base
	}
	candPlus := head[h]
	for depth := 0; depth < maxChain && candPlus > 0; depth++ {
		cand := candPlus - 1
		if cand < minPos || cand >= p {
			break
		}
		ci := int(cand - base)
		if ci < 0 || ci >= idx {
			break
		}
		if binary.LittleEndian.Uint32(data[ci:]) != cur4 {
			d := prev[uint32(cand)&ringMask]
			if d <= 0 {
				candPlus = 0
			} else {
				candPlus = cand - int64(d) + 1
			}
			continue
		}
		if bestLen > 0 {
			if bestLen >= maxLen {
				break
			}
			if data[ci+bestLen] != data[idx+bestLen] {
				d := prev[uint32(cand)&ringMask]
				if d <= 0 {
					candPlus = 0
				} else {
					candPlus = cand - int64(d) + 1
				}
				continue
			}
		}
		l := 4
		if l < maxLen {
			l += matchLen(data, ci+4, idx+4, maxLen-4)
		}
		if l > bestLen {
			bestLen = l
			bestOff = int(p - cand)
			if bestLen >= niceLen || bestLen >= maxLen {
				break
			}
		}
		d := prev[uint32(cand)&ringMask]
		if d <= 0 {
			candPlus = 0
		} else {
			candPlus = cand - int64(d) + 1
		}
	}
	delta := int32(0)
	if hp := head[h]; hp > 0 {
		d := p - (hp - 1)
		if d > 0 && d <= window {
			delta = int32(d)
		}
	}
	prev[uint32(p)&ringMask] = delta
	head[h] = p + 1
	return bestLen, bestOff
}

// nextCandidate returns the next chain entry (position+1), or 0 at the end.
func (m *matcher) nextCandidate(cand int64) int64 {
	d := m.prev[uint32(cand)&m.ringMask]
	if d <= 0 {
		return 0
	}
	return cand - int64(d) + 1
}

func matchLen(data []byte, a, b, maxLen int) int {
	l := 0
	for l+8 <= maxLen {
		x := binary.LittleEndian.Uint64(data[a+l:]) ^ binary.LittleEndian.Uint64(data[b+l:])
		if x != 0 {
			return l + bits.TrailingZeros64(x)/8
		}
		l += 8
	}
	for l < maxLen && data[a+l] == data[b+l] {
		l++
	}
	return l
}

type encSeq struct {
	llCode, mlCode, ofCode    uint8
	llExtra, mlExtra, ofExtra uint32
	llBits, mlBits            uint8
}

// Encoder compresses data into standard zstd frames.
type Encoder struct {
	w         io.Writer
	opts      EncodeOptions
	level     EncoderLevel
	reqWindow uint64
	checksum  bool
	streamOn  bool
	closed    bool
	err       error

	// streaming frame state
	buf         []byte // [history (histLen bytes)][pending]
	basePos     int64  // absolute frame position of buf[0]
	histLen     int
	frameWindow uint64
	blockSize   int
	xxh         xxh64State
	outbuf      []byte

	// reusable scratch
	m      matcher
	lits   []byte
	seqLL  []uint32
	seqML  []uint32
	seqOff []uint32
	seqs   []encSeq
	cbuf   []byte
	bsBuf  []byte
}

// NewWriter creates a streaming encoder writing frames to w.  Close must be
// called to finish the frame; Close does not close w itself.
func NewWriter(w io.Writer, opts EncodeOptions) (*Encoder, error) {
	if w == nil {
		return nil, errors.New("zstd: nil writer")
	}
	return newEncoder(w, opts), nil
}

func newEncoder(w io.Writer, opts EncodeOptions) *Encoder {
	req := opts.WindowSize
	if req == 0 {
		req = encDefaultWin
	}
	level := opts.Level
	if level < SpeedFastest {
		level = SpeedFastest
	}
	if level > SpeedBestCompression {
		level = SpeedBestCompression
	}
	return &Encoder{
		w:         w,
		opts:      opts,
		level:     level,
		reqWindow: req,
		checksum:  true,
		xxh:       xxh64State{},
	}
}

func (e *Encoder) levelParams() (maxChain, niceLen int) {
	switch e.level {
	case SpeedFastest:
		return 4, 24
	case SpeedBestCompression:
		return 64, 96
	default:
		return 16, 48
	}
}

func (e *Encoder) resetFrame(window uint64) {
	e.frameWindow = window
	e.m.reset(window)
	e.xxh.reset()
	e.basePos = 0
	e.histLen = 0
	e.buf = e.buf[:0]
	e.lits = e.lits[:0]
	e.seqLL = e.seqLL[:0]
	e.seqML = e.seqML[:0]
	e.seqOff = e.seqOff[:0]
	e.blockSize = encBlockSize
	if uint64(e.blockSize) > window {
		e.blockSize = int(window)
	}
}

func writeAll(w io.Writer, p []byte) error {
	n, err := w.Write(p)
	if err != nil {
		return err
	}
	if n != len(p) {
		return io.ErrShortWrite
	}
	return nil
}

func (e *Encoder) startStream() error {
	if e.streamOn {
		return nil
	}
	wd, actual := windowDescriptor(e.reqWindow)
	hdr := [6]byte{0x28, 0xb5, 0x2f, 0xfd, 0x04, wd}
	if err := writeAll(e.w, hdr[:]); err != nil {
		return err
	}
	e.streamOn = true
	e.resetFrame(actual)
	return nil
}

// insertSkipped inserts all positions of a block that were not visited by the
// match finder (positions with at least 4 bytes remaining in the block).
func (e *Encoder) insertSkipped(data []byte, blkStart, blkEnd int, base int64) {
	limit := blkEnd - 3
	for j := blkStart; j < limit; j++ {
		e.m.insert(data, j, base)
	}
}

// lz77 parses one block into literals and sequences, inserting positions into
// the match finder.
func (e *Encoder) lz77(data []byte, blkStart, blkLen int, base int64) {
	e.lits = e.lits[:0]
	e.seqLL = e.seqLL[:0]
	e.seqML = e.seqML[:0]
	e.seqOff = e.seqOff[:0]
	if e.level == SpeedFastest {
		e.lz77Fast(data, blkStart, blkLen, base)
		return
	}
	maxChain, niceLen := e.levelParams()
	blkEnd := blkStart + blkLen
	litStart := 0
	i := 0
	insertLimit := blkLen - 3
	for i+4 <= blkLen {
		ml, off := e.m.findAndInsert(data, blkStart+i, base, blkLen-i, maxChain, niceLen)
		if ml >= 4 {
			ll := i - litStart
			if ll > 0 {
				e.lits = append(e.lits, data[blkStart+litStart:blkStart+i]...)
			}
			e.seqLL = append(e.seqLL, uint32(ll))
			e.seqML = append(e.seqML, uint32(ml))
			e.seqOff = append(e.seqOff, uint32(off))
			end := i + ml
			limit := end
			if limit > insertLimit {
				limit = insertLimit
			}
			for j := i + 1; j < limit; j++ {
				e.m.insert(data, blkStart+j, base)
			}
			i = end
			litStart = i
		} else {
			i++
		}
	}
	if litStart < blkLen {
		e.lits = append(e.lits, data[blkStart+litStart:blkEnd]...)
	}
}

// buildCompressedBlock serializes the current literals/sequences into e.cbuf
// as a compressed block payload.
func (e *Encoder) buildCompressedBlock() []byte {
	cbuf := e.cbuf[:0]
	litLen := len(e.lits)
	allSame := false
	if litLen >= 4 {
		allSame = true
		b := e.lits[0]
		for _, c := range e.lits[1:] {
			if c != b {
				allSame = false
				break
			}
		}
	}
	if allSame {
		cbuf = appendLitHeader(cbuf, 1, litLen)
		cbuf = append(cbuf, e.lits[0])
	} else {
		cbuf = appendLitHeader(cbuf, 0, litLen)
		cbuf = append(cbuf, e.lits...)
	}
	n := len(e.seqLL)
	if n == 0 {
		cbuf = append(cbuf, 0)
	} else {
		cbuf = appendSeqCount(cbuf, n)
		cbuf = append(cbuf, 0) // predefined FSE modes for LL, OF and ML
		cbuf = append(cbuf, e.buildSeqBitstream()...)
	}
	e.cbuf = cbuf
	return cbuf
}

// buildSeqBitstream encodes the current sequences with the predefined FSE
// tables into a reversed bitstream (read backwards by decoders).
func (e *Encoder) buildSeqBitstream() []byte {
	n := len(e.seqLL)
	if cap(e.seqs) < n {
		e.seqs = make([]encSeq, n)
	}
	seqs := e.seqs[:n]
	for i := 0; i < n; i++ {
		ll := e.seqLL[i]
		ml := e.seqML[i]
		off := e.seqOff[i]
		llc, lle, llb := llCodeFor(ll)
		mlc, mle, mlb := mlCodeFor(ml)
		ov := off + 3
		ofc := uint8(bits.Len32(ov) - 1)
		ofe := ov - (uint32(1) << ofc)
		seqs[i] = encSeq{
			llCode: llc, mlCode: mlc, ofCode: ofc,
			llExtra: lle, mlExtra: mle, ofExtra: ofe,
			llBits: llb, mlBits: mlb,
		}
	}
	encLL, encOF, encML := llPredefinedEnc, ofPredefinedEnc, mlPredefinedEnc
	var w bitWriter
	w.reset(e.bsBuf)
	last := seqs[n-1]
	sLL := encLL.entries[last.llCode][0].state
	sOF := encOF.entries[last.ofCode][0].state
	sML := encML.entries[last.mlCode][0].state
	for i := n - 1; i >= 0; i-- {
		sq := seqs[i]
		w.add(sq.llExtra, uint(sq.llBits))
		w.add(sq.mlExtra, uint(sq.mlBits))
		w.add(sq.ofExtra, uint(sq.ofCode))
		if i > 0 {
			prev := seqs[i-1]
			peLL := encLL.entries[prev.llCode][sLL]
			peML := encML.entries[prev.mlCode][sML]
			peOF := encOF.entries[prev.ofCode][sOF]
			w.add(uint32(peOF.bits), uint(peOF.nb))
			w.add(uint32(peML.bits), uint(peML.nb))
			w.add(uint32(peLL.bits), uint(peLL.nb))
			sLL, sML, sOF = peLL.state, peML.state, peOF.state
		}
	}
	w.add(uint32(sML), uint(encML.log))
	w.add(uint32(sOF), uint(encOF.log))
	w.add(uint32(sLL), uint(encLL.log))
	e.bsBuf = w.close()
	return e.bsBuf
}

// appendBlock encodes data[blkStart:blkEnd] as one block (raw, RLE or
// compressed, choosing the smallest valid representation) and appends it to
// dst.  base is the absolute frame position of data[0].
func (e *Encoder) appendBlock(dst []byte, data []byte, blkStart, blkEnd int, base int64, last bool) []byte {
	blkLen := blkEnd - blkStart
	if blkLen <= 0 {
		return appendBlockHeader(dst, blockRaw, 0, last)
	}
	if blkLen >= 4 {
		b := data[blkStart]
		same := true
		for i := blkStart + 1; i < blkEnd; i++ {
			if data[i] != b {
				same = false
				break
			}
		}
		if same {
			e.insertSkipped(data, blkStart, blkEnd, base)
			dst = appendBlockHeader(dst, blockRLE, blkLen, last)
			return append(dst, b)
		}
	}
	if blkLen >= minCompressLen {
		e.lz77(data, blkStart, blkLen, base)
		comp := e.buildCompressedBlock()
		if len(comp) < blkLen {
			dst = appendBlockHeader(dst, blockCompressed, len(comp), last)
			return append(dst, comp...)
		}
	} else {
		e.insertSkipped(data, blkStart, blkEnd, base)
	}
	dst = appendBlockHeader(dst, blockRaw, blkLen, last)
	return append(dst, data[blkStart:blkEnd]...)
}

// EncodeAll compresses src as one complete zstd frame appended to dst and
// returns the extended slice.  It resets encoder state per call and may be
// reused; src is never modified.
func (e *Encoder) EncodeAll(src, dst []byte) []byte {
	dst = append(dst, 0x28, 0xb5, 0x2f, 0xfd)
	eff := e.reqWindow
	if len(src) > 0 {
		if wp := nextPow2(uint64(len(src))); wp < eff {
			eff = wp
		}
	} else {
		eff = encMinWindow
	}
	wd, actual := windowDescriptor(eff)
	dst = append(dst, 0x04, wd) // no FCS, no single segment, checksum flag
	e.resetFrame(actual)
	if len(src) == 0 {
		dst = appendBlockHeader(dst, blockRaw, 0, true)
	} else {
		for off := 0; off < len(src); off += e.blockSize {
			end := off + e.blockSize
			if end > len(src) {
				end = len(src)
			}
			dst = e.appendBlock(dst, src, off, end, 0, end == len(src))
		}
	}
	var cs [4]byte
	binary.LittleEndian.PutUint32(cs[:], uint32(xxh64Sum(src)))
	return append(dst, cs[:]...)
}

// Write buffers p and emits compressed blocks (up to 128 KiB of input each)
// as they fill up.
func (e *Encoder) Write(p []byte) (int, error) {
	if e.closed {
		return 0, errWriterClose
	}
	if e.err != nil {
		return 0, e.err
	}
	if len(p) == 0 {
		return 0, nil
	}
	if err := e.startStream(); err != nil {
		e.err = err
		return 0, err
	}
	e.buf = append(e.buf, p...)
	if err := e.flushBlocks(false); err != nil {
		e.err = err
		return 0, err
	}
	return len(p), nil
}

func (e *Encoder) slide(processed int) {
	total := e.basePos + int64(e.histLen) + int64(processed)
	newHist := total
	if uint64(newHist) > e.frameWindow {
		newHist = int64(e.frameWindow)
	}
	nh := int(newHist)
	drop := e.histLen + processed - nh
	copy(e.buf, e.buf[drop:])
	e.buf = e.buf[:len(e.buf)-drop]
	e.basePos += int64(drop)
	e.histLen = nh
}

func (e *Encoder) flushBlocks(final bool) error {
	for {
		pending := len(e.buf) - e.histLen
		if !final && pending < e.blockSize {
			return nil
		}
		if pending == 0 {
			if !final {
				return nil
			}
			out := appendBlockHeader(e.outbuf[:0], blockRaw, 0, true)
			e.outbuf = out
			return writeAll(e.w, out)
		}
		n := pending
		if n > e.blockSize {
			n = e.blockSize
		}
		last := final && n == pending
		out := e.appendBlock(e.outbuf[:0], e.buf, e.histLen, e.histLen+n, e.basePos, last)
		e.outbuf = out
		if e.checksum {
			e.xxh.update(e.buf[e.histLen : e.histLen+n])
		}
		if err := writeAll(e.w, out); err != nil {
			return err
		}
		e.slide(n)
		if last {
			return nil
		}
	}
}

// Close flushes buffered data, writes the frame checksum and finishes the
// frame.  It does not close the underlying writer.  Close is idempotent.
func (e *Encoder) Close() error {
	if e.closed {
		return nil
	}
	e.closed = true
	if e.w == nil {
		return nil
	}
	if e.err != nil {
		return e.err
	}
	if !e.streamOn {
		if err := e.startStream(); err != nil {
			e.err = err
			return err
		}
	}
	if err := e.flushBlocks(true); err != nil {
		e.err = err
		return err
	}
	var cs [4]byte
	binary.LittleEndian.PutUint32(cs[:], uint32(e.xxh.digest()))
	if err := writeAll(e.w, cs[:]); err != nil {
		e.err = err
		return err
	}
	return nil
}
