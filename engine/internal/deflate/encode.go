package deflate

import (
	"encoding/binary"
	"io"
)

// Level selects compression effort for the encoder. Values 0 through 9 are
// accepted: NoCompression (0) emits stored blocks only, Fastest (1) uses
// greedy matching with short hash chains, Default (2) enables lazy matching
// with moderate chains, and Best (3) - as well as numeric levels 4..9 - uses
// the deepest chains and full lazy matching.
type Level int

const (
	NoCompression Level = iota // 0: stored blocks, no compression
	Fastest                    // 1: greedy LZ77, short hash chains
	Default                    // 2: lazy LZ77, moderate hash chains
	Best                       // 3: deepest hash chains and lazy matching
)

type levelConfig struct {
	storedOnly bool
	maxChain   int
	niceLen    int
	lazy       bool
}

func configFor(level Level) (levelConfig, error) {
	switch {
	case level < 0 || level > 9:
		return levelConfig{}, ErrInvalidLevel
	case level == 0:
		return levelConfig{storedOnly: true}, nil
	case level == 1:
		return levelConfig{maxChain: 6, niceLen: 32}, nil
	case level == 2:
		return levelConfig{maxChain: 40, niceLen: 128, lazy: true}, nil
	default: // 3..9
		return levelConfig{maxChain: 256, niceLen: maxMatchLen, lazy: true}, nil
	}
}

// ---------------------------------------------------------------------------
// Bit writer
// ---------------------------------------------------------------------------

// bitWriter packs bits LSB-first into bytes, buffering output so the
// underlying writer receives large chunks.
type bitWriter struct {
	w   io.Writer
	buf [8192]byte
	n   int
	bb  uint64
	nb  uint // invariant after every public operation: 0 <= nb < 8
	err error
}

func (b *bitWriter) flushBuf() {
	if b.err != nil {
		return
	}
	p := b.buf[:b.n]
	for len(p) > 0 {
		n, err := b.w.Write(p)
		if n < 0 {
			n = 0
		}
		if n > len(p) {
			n = len(p)
		}
		p = p[n:]
		if err != nil {
			b.err = err
			b.n = 0
			return
		}
		if len(p) > 0 && n == 0 {
			b.err = io.ErrShortWrite
			b.n = 0
			return
		}
	}
	b.n = 0
}

func (b *bitWriter) writeBits(v uint32, n uint) {
	if b.err != nil || n == 0 {
		return
	}
	b.bb |= (uint64(v) & ((uint64(1) << n) - 1)) << b.nb
	b.nb += n
	for b.nb >= 8 {
		b.buf[b.n] = byte(b.bb)
		b.n++
		b.bb >>= 8
		b.nb -= 8
		if b.n == len(b.buf) {
			b.flushBuf()
			if b.err != nil {
				return
			}
		}
	}
}

// alignToByte pads the current partially filled byte with zero bits.
func (b *bitWriter) alignToByte() {
	if b.err != nil || b.nb == 0 {
		return
	}
	b.buf[b.n] = byte(b.bb)
	b.n++
	b.bb = 0
	b.nb = 0
	if b.n == len(b.buf) {
		b.flushBuf()
	}
}

// writeBytesAligned appends bytes starting on a byte boundary.
func (b *bitWriter) writeBytesAligned(p []byte) {
	if b.err != nil {
		return
	}
	if b.nb != 0 {
		for _, c := range p {
			b.writeBits(uint32(c), 8)
		}
		return
	}
	for len(p) > 0 {
		space := len(b.buf) - b.n
		n := len(p)
		if n > space {
			n = space
		}
		copy(b.buf[b.n:], p[:n])
		b.n += n
		p = p[n:]
		if b.n == len(b.buf) {
			b.flushBuf()
			if b.err != nil {
				return
			}
		}
	}
}

// flush pads any trailing partial byte with zeros and pushes all buffered
// bytes to the underlying writer.
func (b *bitWriter) flush() {
	if b.err != nil {
		return
	}
	if b.nb > 0 {
		b.buf[b.n] = byte(b.bb)
		b.n++
		b.bb = 0
		b.nb = 0
	}
	b.flushBuf()
}

// ---------------------------------------------------------------------------
// Public writer API
// ---------------------------------------------------------------------------

// Writer is a streaming raw DEFLATE (RFC 1951) encoder. It implements
// io.Writer and adds Flush and Close. Close writes the final block and flushes
// the stream but never closes the underlying io.Writer.
type Writer struct {
	bw      bitWriter
	cfg     levelConfig
	pending []byte
	lz      compressor
	closed  bool
}

// NewWriter creates a raw DEFLATE writer sending compressed data to w at the
// given compression level.
func NewWriter(w io.Writer, level Level) (*Writer, error) {
	if w == nil {
		return nil, errNilWriter
	}
	cfg, err := configFor(level)
	if err != nil {
		return nil, err
	}
	wr := &Writer{cfg: cfg, pending: make([]byte, 0, blockSize)}
	wr.bw.w = w
	return wr, nil
}

// Write compresses p. Data is accumulated into blocks of up to 65535 bytes;
// a block is emitted whenever the internal buffer fills.
func (w *Writer) Write(p []byte) (int, error) {
	if w.closed {
		return 0, ErrClosed
	}
	if w.bw.err != nil {
		return 0, w.bw.err
	}
	total := 0
	for len(p) > 0 {
		space := blockSize - len(w.pending)
		n := len(p)
		if n > space {
			n = space
		}
		w.pending = append(w.pending, p[:n]...)
		p = p[n:]
		total += n
		if len(w.pending) == blockSize {
			if err := w.compressBlock(w.pending, false); err != nil {
				return total, err
			}
			w.pending = w.pending[:0]
		}
	}
	return total, nil
}

// Flush emits all buffered input as a non-final block followed by an empty
// stored block on a byte boundary, then flushes pending output to the
// underlying writer. The flushed bytes form a decodable prefix of the stream.
func (w *Writer) Flush() error {
	if w.closed {
		return ErrClosed
	}
	if w.bw.err != nil {
		return w.bw.err
	}
	if len(w.pending) > 0 {
		if err := w.compressBlock(w.pending, false); err != nil {
			return err
		}
		w.pending = w.pending[:0]
	}
	// Empty stored block (BFINAL=0, LEN=0, NLEN=0xffff) aligns the stream to
	// a byte boundary like the classic zlib sync flush.
	w.emitStored(nil, false)
	w.bw.flush()
	return w.bw.err
}

// Close finishes the stream (writing the final block and flushing output) and
// does not close the underlying writer. Calling Close again is a no-op.
func (w *Writer) Close() error {
	if w.closed {
		return nil
	}
	w.closed = true
	if w.bw.err != nil {
		return w.bw.err
	}
	if err := w.compressBlock(w.pending, true); err != nil {
		return err
	}
	w.pending = w.pending[:0]
	w.bw.flush()
	return w.bw.err
}

// EncodeAll compresses src as a complete raw DEFLATE stream, appending the
// result to dst.
func EncodeAll(src, dst []byte, level Level) ([]byte, error) {
	if _, err := configFor(level); err != nil {
		return dst, err
	}
	sw := sliceWriter{buf: dst}
	w, err := NewWriter(&sw, level)
	if err != nil {
		return dst, err
	}
	if len(src) > 0 {
		if _, err := w.Write(src); err != nil {
			return sw.buf, err
		}
	}
	if err := w.Close(); err != nil {
		return sw.buf, err
	}
	return sw.buf, nil
}

// sliceWriter appends everything written to it to buf. Writes never fail.
type sliceWriter struct {
	buf []byte
}

func (s *sliceWriter) Write(p []byte) (int, error) {
	s.buf = append(s.buf, p...)
	return len(p), nil
}

// ---------------------------------------------------------------------------
// Block emission
// ---------------------------------------------------------------------------

func (w *Writer) emitStored(data []byte, final bool) {
	bfinal := uint32(0)
	if final {
		bfinal = 1
	}
	w.bw.writeBits(bfinal, 1)
	w.bw.writeBits(0, 2) // BTYPE=00
	w.bw.alignToByte()
	var hdr [4]byte
	binary.LittleEndian.PutUint16(hdr[0:2], uint16(len(data)))
	binary.LittleEndian.PutUint16(hdr[2:4], ^uint16(len(data)))
	w.bw.writeBytesAligned(hdr[:])
	w.bw.writeBytesAligned(data)
}

func (w *Writer) compressBlock(data []byte, final bool) error {
	if w.bw.err != nil {
		return w.bw.err
	}
	if w.cfg.storedOnly {
		w.emitStored(data, final)
		return w.bw.err
	}
	c := &w.lz
	c.findTokens(data, &w.cfg)
	fixedBits := c.fixedBits()
	c.plan.build(&c.litFreq, &c.distFreq)
	pad := (8 - ((int(w.bw.nb) + 3) & 7)) & 7
	storedBits := int64(3 + pad + 32 + len(data)*8)
	bfinal := uint32(0)
	if final {
		bfinal = 1
	}
	switch {
	case storedBits < fixedBits && storedBits < c.plan.bits:
		w.emitStored(data, final)
	case fixedBits <= c.plan.bits:
		w.emitFixed(bfinal, c.tokens)
	default:
		w.emitDynamic(bfinal, &c.plan, c.tokens)
	}
	return w.bw.err
}

func (w *Writer) emitFixed(bfinal uint32, tokens []token) {
	bw := &w.bw
	bw.writeBits(bfinal, 1)
	bw.writeBits(1, 2) // BTYPE=01
	for i := range tokens {
		t := &tokens[i]
		if t.length == 0 {
			sym := t.lit
			bw.writeBits(uint32(fixedLitCodes[sym]), uint(fixedLitLens[sym]))
			continue
		}
		li := lenCodeIdx[t.length]
		sym := 257 + uint16(li)
		bw.writeBits(uint32(fixedLitCodes[sym]), uint(fixedLitLens[sym]))
		if eb := lengthExtra[li]; eb != 0 {
			bw.writeBits(uint32(lenExtraVal[t.length]), uint(eb))
		}
		di := distCodeIdx[t.dist]
		bw.writeBits(uint32(fixedDistCodes[di]), uint(fixedDistLens[di]))
		if eb := distExtra[di]; eb != 0 {
			bw.writeBits(uint32(distExtraVal[t.dist]), uint(eb))
		}
	}
	bw.writeBits(uint32(fixedLitCodes[256]), uint(fixedLitLens[256]))
}

func (w *Writer) emitDynamic(bfinal uint32, p *dynPlan, tokens []token) {
	bw := &w.bw
	bw.writeBits(bfinal, 1)
	bw.writeBits(2, 2) // BTYPE=10
	bw.writeBits(uint32(p.hlit-257), 5)
	bw.writeBits(uint32(p.hdist-1), 5)
	bw.writeBits(uint32(p.hclen-4), 4)
	for i := 0; i < p.hclen; i++ {
		bw.writeBits(uint32(p.clLens[codeLengthOrder[i]]), 3)
	}
	for _, t := range p.rle {
		bw.writeBits(uint32(p.clCodes[t.sym]), uint(p.clLens[t.sym]))
		if t.nbits != 0 {
			bw.writeBits(uint32(t.extra), uint(t.nbits))
		}
	}
	for i := range tokens {
		t := &tokens[i]
		if t.length == 0 {
			sym := t.lit
			bw.writeBits(uint32(p.litCodes[sym]), uint(p.litLens[sym]))
			continue
		}
		li := lenCodeIdx[t.length]
		sym := 257 + uint16(li)
		bw.writeBits(uint32(p.litCodes[sym]), uint(p.litLens[sym]))
		if eb := lengthExtra[li]; eb != 0 {
			bw.writeBits(uint32(lenExtraVal[t.length]), uint(eb))
		}
		di := distCodeIdx[t.dist]
		bw.writeBits(uint32(p.distCodes[di]), uint(p.distLens[di]))
		if eb := distExtra[di]; eb != 0 {
			bw.writeBits(uint32(distExtraVal[t.dist]), uint(eb))
		}
	}
	bw.writeBits(uint32(p.litCodes[256]), uint(p.litLens[256]))
}

// ---------------------------------------------------------------------------
// Dynamic Huffman plan
// ---------------------------------------------------------------------------

// clToken is one symbol of the code-length RLE stream in a dynamic header.
type clToken struct {
	sym   uint8
	extra uint8
	nbits uint8
}

// dynPlan holds the code lengths, reversed codes and RLE-encoded header for
// one dynamic Huffman block, together with its exact encoded size in bits.
type dynPlan struct {
	litLens   [literalSymbols]uint8
	distLens  [distanceSymbols]uint8
	litCodes  [literalSymbols]uint16
	distCodes [distanceSymbols]uint16
	clLens    [codeLengthSymbols]uint8
	clCodes   [codeLengthSymbols]uint16
	rle       []clToken
	allLens   [literalSymbols + distanceSymbols]uint8
	hlit      int
	hdist     int
	hclen     int
	bits      int64
}

func (p *dynPlan) build(litFreq *[literalSymbols]int32, distFreq *[distanceSymbols]int32) {
	buildCodeLengths(litFreq[:], maxCodeBits, p.litLens[:])
	buildCodeLengths(distFreq[:], maxCodeBits, p.distLens[:])
	buildCodes(p.litLens[:], p.litCodes[:])
	buildCodes(p.distLens[:], p.distCodes[:])

	p.hlit = literalSymbols
	for p.hlit > 257 && p.litLens[p.hlit-1] == 0 {
		p.hlit--
	}
	p.hdist = distanceSymbols
	for p.hdist > 1 && p.distLens[p.hdist-1] == 0 {
		p.hdist--
	}
	copy(p.allLens[:p.hlit], p.litLens[:p.hlit])
	copy(p.allLens[p.hlit:p.hlit+p.hdist], p.distLens[:p.hdist])
	p.rle = rleCodeLengths(p.allLens[:p.hlit+p.hdist], p.rle[:0])

	var clFreq [codeLengthSymbols]int32
	for _, t := range p.rle {
		clFreq[t.sym]++
	}
	buildCodeLengths(clFreq[:], 7, p.clLens[:])
	buildCodes(p.clLens[:], p.clCodes[:])
	p.hclen = codeLengthSymbols
	for p.hclen > 4 && p.clLens[codeLengthOrder[p.hclen-1]] == 0 {
		p.hclen--
	}

	// Exact size in bits: 3 block-header bits, 5+5+4 counts, 3 bits per
	// code-length code length, the RLE-encoded header and the token data.
	bits := int64(3 + 5 + 5 + 4 + 3*p.hclen)
	for _, t := range p.rle {
		bits += int64(int(p.clLens[t.sym]) + int(t.nbits))
	}
	for sym, f := range litFreq {
		if f != 0 {
			bits += int64(f) * int64(int(p.litLens[sym])+int(litExtraBits[sym]))
		}
	}
	for d, f := range distFreq {
		if f != 0 {
			bits += int64(f) * int64(int(p.distLens[d])+int(distExtra[d]))
		}
	}
	p.bits = bits
}

// rleCodeLengths encodes a sequence of code lengths using symbols 0..15 and
// repeat codes 16 (repeat previous 3..6 times), 17 (zero 3..10 times) and
// 18 (zero 11..138 times).
func rleCodeLengths(lens []uint8, out []clToken) []clToken {
	for i := 0; i < len(lens); {
		v := lens[i]
		j := i + 1
		for j < len(lens) && lens[j] == v {
			j++
		}
		run := j - i
		if v == 0 {
			for run >= 11 {
				n := run
				if n > 138 {
					n = 138
				}
				out = append(out, clToken{sym: 18, extra: uint8(n - 11), nbits: 7})
				run -= n
			}
			if run >= 3 {
				out = append(out, clToken{sym: 17, extra: uint8(run - 3), nbits: 3})
			} else {
				for k := 0; k < run; k++ {
					out = append(out, clToken{sym: 0})
				}
			}
		} else {
			out = append(out, clToken{sym: v})
			run--
			for run >= 3 {
				n := run
				if n > 6 {
					n = 6
				}
				out = append(out, clToken{sym: 16, extra: uint8(n - 3), nbits: 2})
				run -= n
			}
			for k := 0; k < run; k++ {
				out = append(out, clToken{sym: v})
			}
		}
		i = j
	}
	return out
}

// ---------------------------------------------------------------------------
// LZ77 compressor
// ---------------------------------------------------------------------------

const (
	hashBits  = 15
	hashSize  = 1 << hashBits
	hashShift = 32 - hashBits
)

// token is one LZ77 output item: a literal (length == 0, lit is the byte) or
// a match (length >= 3, dist 1..32768).
type token struct {
	lit    uint16
	length uint16
	dist   uint16
}

// compressor holds persistent LZ77 state across blocks: the history/input
// window, hash chains and reusable token/frequency/header scratch buffers.
type compressor struct {
	win      []byte
	base     int64 // absolute stream position of win[0]
	head     []int64
	prev     []int64
	tokens   []token
	litFreq  [literalSymbols]int32
	distFreq [distanceSymbols]int32
	plan     dynPlan
}

func (c *compressor) init() {
	if c.head != nil {
		return
	}
	c.head = make([]int64, hashSize)
	c.prev = make([]int64, windowSize)
	for i := range c.head {
		c.head[i] = -1
	}
	for i := range c.prev {
		c.prev[i] = -1
	}
	c.win = make([]byte, 0, windowSize+blockSize)
	c.tokens = make([]token, 0, blockSize)
	c.plan.rle = make([]clToken, 0, literalSymbols+distanceSymbols)
}

func hash3(b []byte, i int) uint32 {
	v := uint32(b[i]) | uint32(b[i+1])<<8 | uint32(b[i+2])<<16
	return (v * 2654435761) >> hashShift
}

func (c *compressor) insert(win []byte, idx int, cur int64) {
	h := hash3(win, idx)
	c.prev[cur&windowMask] = c.head[h]
	c.head[h] = cur
}

// findMatch searches the hash chain for the longest match at win[idx] (whose
// absolute position is cur), looking at most maxChain candidates and stopping
// early once niceLen bytes match.
func (c *compressor) findMatch(win []byte, idx int, cur int64, maxChain, niceLen int) (int, int) {
	n := len(win) - idx
	if n < minMatchLen {
		return 0, 0
	}
	if n > maxMatchLen {
		n = maxMatchLen
	}
	lower := cur - windowSize
	if lower < c.base {
		lower = c.base
	}
	cand := c.head[hash3(win, idx)]
	bestLen := 2
	bestDist := 0
	chain := 0
	for cand >= lower && chain < maxChain {
		cidx := int(cand - c.base)
		if cidx < 0 || cidx >= idx {
			break
		}
		if win[cidx+bestLen] == win[idx+bestLen] && win[cidx] == win[idx] && win[cidx+1] == win[idx+1] {
			l := 0
			for l < n && win[cidx+l] == win[idx+l] {
				l++
			}
			if l > bestLen {
				bestLen = l
				bestDist = int(cur - cand)
				if l >= niceLen || l == n {
					break
				}
			}
		}
		next := c.prev[cand&windowMask]
		if next >= cand {
			break
		}
		cand = next
		chain++
	}
	if bestLen >= minMatchLen {
		return bestLen, bestDist
	}
	return 0, 0
}

// findTokens runs LZ77 matching over one block (with access to the previous
// 32 KiB of history) and fills c.tokens, c.litFreq and c.distFreq. The EOB
// symbol (256) is counted once in litFreq.
func (c *compressor) findTokens(data []byte, cfg *levelConfig) {
	c.init()
	if len(c.win) > windowSize {
		shift := len(c.win) - windowSize
		copy(c.win[:windowSize], c.win[shift:])
		c.win = c.win[:windowSize]
		c.base += int64(shift)
	}
	blockStart := len(c.win)
	c.win = append(c.win, data...)
	win := c.win
	end := len(win)
	base := c.base

	for i := range c.litFreq {
		c.litFreq[i] = 0
	}
	for i := range c.distFreq {
		c.distFreq[i] = 0
	}
	c.tokens = c.tokens[:0]

	idx := blockStart
	for idx < end {
		if idx+2 >= end {
			for ; idx < end; idx++ {
				c.tokens = append(c.tokens, token{lit: uint16(win[idx])})
				c.litFreq[win[idx]]++
			}
			break
		}
		cur := base + int64(idx)
		bestLen, bestDist := c.findMatch(win, idx, cur, cfg.maxChain, cfg.niceLen)
		if bestLen >= minMatchLen && cfg.lazy && bestLen < cfg.niceLen && idx+3 < end {
			// Lazy evaluation: if the next position starts a strictly longer
			// match, emit this byte as a literal and reconsider there.
			if nextLen, _ := c.findMatch(win, idx+1, cur+1, cfg.maxChain, cfg.niceLen); nextLen > bestLen {
				c.insert(win, idx, cur)
				c.tokens = append(c.tokens, token{lit: uint16(win[idx])})
				c.litFreq[win[idx]]++
				idx++
				continue
			}
		}
		c.insert(win, idx, cur)
		if bestLen >= minMatchLen {
			c.tokens = append(c.tokens, token{length: uint16(bestLen), dist: uint16(bestDist)})
			c.litFreq[257+int(lenCodeIdx[bestLen])]++
			c.distFreq[distCodeIdx[bestDist]]++
			limit := idx + bestLen
			for k := idx + 1; k < limit && k+2 < end; k++ {
				c.insert(win, k, base+int64(k))
			}
			idx += bestLen
		} else {
			c.tokens = append(c.tokens, token{lit: uint16(win[idx])})
			c.litFreq[win[idx]]++
			idx++
		}
	}
	c.litFreq[256]++
}

// fixedBits returns the exact size in bits of the current token stream when
// encoded as a fixed-Huffman block, including the 3-bit block header.
func (c *compressor) fixedBits() int64 {
	bits := int64(3)
	for sym, f := range c.litFreq {
		if f != 0 {
			bits += int64(f) * int64(int(fixedLitLens[sym])+int(litExtraBits[sym]))
		}
	}
	for d, f := range c.distFreq {
		if f != 0 {
			bits += int64(f) * int64(int(fixedDistLens[d])+int(distExtra[d]))
		}
	}
	return bits
}

// Encoder lookup tables.
var (
	lenCodeIdx   [maxMatchLen + 1]uint8
	lenExtraVal  [maxMatchLen + 1]uint8
	distCodeIdx  [windowSize + 1]uint8
	distExtraVal [windowSize + 1]uint16
	litExtraBits [literalSymbols]uint8
)

func init() {
	for i := 0; i < 29; i++ {
		base := int(lengthBase[i])
		cnt := 1 << int(lengthExtra[i])
		if i == 28 {
			cnt = 1
		}
		for k := 0; k < cnt; k++ {
			l := base + k
			if l <= maxMatchLen {
				lenCodeIdx[l] = uint8(i)
				lenExtraVal[l] = uint8(k)
			}
		}
		litExtraBits[257+i] = lengthExtra[i]
	}
	for i := 0; i < 30; i++ {
		base := int(distBase[i])
		cnt := 1 << int(distExtra[i])
		for k := 0; k < cnt; k++ {
			d := base + k
			if d <= windowSize {
				distCodeIdx[d] = uint8(i)
				distExtraVal[d] = uint16(k)
			}
		}
	}
}
