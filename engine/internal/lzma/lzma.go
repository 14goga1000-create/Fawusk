// Package lzma implements an original, pure-Go LZMA1 and LZMA2 decoder
// together with the streaming BCJ (branch/call/jump) filters used by the
// .xz and 7z container formats.
//
// Only the Go standard library is used. The decoder never trusts sizes or
// distances found in the input: the dictionary is a bounded ring buffer and
// every match distance is validated before use.
package lzma

import (
	"bufio"
	"errors"
	"fmt"
	"io"
)

// Errors returned by the decoders. Errors describing malformed input wrap
// ErrCorrupt; errors describing parameters that are outside the supported
// bounds wrap ErrUnsupported or ErrMemoryLimit.
var (
	ErrCorrupt     = errors.New("lzma: corrupt data")
	ErrUnsupported = errors.New("lzma: unsupported parameters")
	ErrMemoryLimit = errors.New("lzma: memory limit exceeded")
)

// DecodeOptions controls resource usage of the decoders.
type DecodeOptions struct {
	// MaxMemory bounds the dictionary size in bytes. Zero selects a
	// default of 1 GiB.
	MaxMemory uint64
}

const (
	defaultMaxMemory = 1 << 30

	kNumStates        = 12
	kNumPosStatesMax  = 1 << 4
	kNumLitStates     = 7
	kNumPosSlotBits   = 6
	kNumLenToPosState = 4
	kEndPosModelIndex = 14
	kNumAlignBits     = 4
	kNumFullDistances = 1 << (kEndPosModelIndex >> 1)
	kSpecPosSize      = kNumFullDistances - kEndPosModelIndex
	kMatchMinLen      = 2
	kMatchMaxLen      = 273
	kTopValue         = 1 << 24
	kBitModelTotal    = 1 << 11
	kMoveBits         = 5
	kProbInit         = kBitModelTotal >> 1

	kNumStatesEndMarker = 0xFFFFFFFF
)

func parseProps(prop byte) (lc, lp, pb uint32, err error) {
	if int(prop) >= 9*5*5 {
		return 0, 0, 0, fmt.Errorf("%w: invalid LZMA properties byte %#x", ErrCorrupt, prop)
	}
	lc = uint32(prop) % 9
	rem := uint32(prop) / 9
	lp = rem % 5
	pb = rem / 5
	// liblzma and the LZMA SDK limit lc+lp to 4 for LZMA2 / .xz. Accepting
	// the same bound for raw LZMA1 keeps literal probability tables small.
	if lc+lp > 4 {
		return 0, 0, 0, fmt.Errorf("%w: invalid LZMA lc/lp combination (lc=%d lp=%d)", ErrUnsupported, lc, lp)
	}
	return lc, lp, pb, nil
}

// unexpected converts a clean io.EOF (input ended in the middle of
// structured data) into io.ErrUnexpectedEOF.
func unexpected(err error) error {
	if err == io.EOF {
		return io.ErrUnexpectedEOF
	}
	return err
}

// byteSource is the minimal byte-at-a-time input used by the range decoder.
type byteSource interface {
	ReadByte() (byte, error)
}

// sliceSource adapts a byte slice to byteSource. It is used for the
// in-memory compressed payload of an LZMA2 chunk.
type sliceSource struct {
	b []byte
	i int
}

func (s *sliceSource) ReadByte() (byte, error) {
	if s.i >= len(s.b) {
		return 0, io.EOF
	}
	b := s.b[s.i]
	s.i++
	return b, nil
}

// rangeDecoder is the binary range decoder used by LZMA.
type rangeDecoder struct {
	src  byteSource
	rng  uint32
	code uint32
	cnt  int64 // bytes consumed since init (including the 5 init bytes)
	err  error // sticky read error
}

func (rc *rangeDecoder) init(src byteSource) error {
	rc.src = src
	rc.rng = 0xFFFFFFFF
	rc.code = 0
	rc.cnt = 0
	rc.err = nil
	b, err := src.ReadByte()
	if err != nil {
		return unexpected(err)
	}
	rc.cnt++
	if b != 0 {
		return fmt.Errorf("%w: range decoder init byte is %#x, want 0", ErrCorrupt, b)
	}
	for i := 0; i < 4; i++ {
		b, err = src.ReadByte()
		if err != nil {
			return unexpected(err)
		}
		rc.cnt++
		rc.code = rc.code<<8 | uint32(b)
	}
	return nil
}

func (rc *rangeDecoder) nextByte() byte {
	b, err := rc.src.ReadByte()
	if err != nil {
		rc.err = err
		return 0
	}
	rc.cnt++
	return b
}

func (rc *rangeDecoder) normalize() {
	if rc.rng < kTopValue {
		b := rc.nextByte()
		rc.rng <<= 8
		rc.code = rc.code<<8 | uint32(b)
	}
}

func (rc *rangeDecoder) decodeBit(prob *uint16) uint32 {
	bound := (rc.rng >> 11) * uint32(*prob)
	if rc.code < bound {
		rc.rng = bound
		*prob += (kBitModelTotal - *prob) >> kMoveBits
		rc.normalize()
		return 0
	}
	rc.rng -= bound
	rc.code -= bound
	*prob -= *prob >> kMoveBits
	rc.normalize()
	return 1
}

func (rc *rangeDecoder) decodeDirectBits(n uint32) uint32 {
	var res uint32
	for ; n > 0; n-- {
		rc.rng >>= 1
		res <<= 1
		if rc.code >= rc.rng {
			rc.code -= rc.rng
			res |= 1
		}
		rc.normalize()
	}
	return res
}

// bitTree decodes a normal (most significant bit first) bit tree.
// probs must have room for indices 1 .. (1<<bits)-1.
func (rc *rangeDecoder) bitTree(probs []uint16, bits uint32) uint32 {
	m := uint32(1)
	for i := uint32(0); i < bits; i++ {
		m = m<<1 | rc.decodeBit(&probs[m])
	}
	return m - (1 << bits)
}

// reverseBitTree decodes a reverse (least significant bit first) bit tree.
func (rc *rangeDecoder) reverseBitTree(probs []uint16, bits uint32) uint32 {
	m := uint32(1)
	var sym uint32
	for i := uint32(0); i < bits; i++ {
		bit := rc.decodeBit(&probs[m])
		m = m<<1 | bit
		sym |= bit << i
	}
	return sym
}

// window is the bounded ring buffer holding decoded bytes (the dictionary).
type window struct {
	buf   []byte
	pos   int   // next write position
	size  int   // ring capacity
	total int64 // bytes written since the last dictionary reset
}

func (w *window) reset() {
	w.pos = 0
	w.total = 0
}

func (w *window) put(b byte) {
	w.buf[w.pos] = b
	w.pos++
	if w.pos == w.size {
		w.pos = 0
	}
	w.total++
}

// get returns the byte at zero-based distance dist behind the write cursor.
// Callers must validate dist with valid first.
func (w *window) get(dist uint32) byte {
	idx := int64(w.pos) - 1 - int64(dist)
	if idx < 0 {
		idx += int64(w.size)
	}
	return w.buf[idx]
}

func (w *window) last() byte {
	if w.total == 0 {
		return 0
	}
	idx := w.pos - 1
	if idx < 0 {
		idx += w.size
	}
	return w.buf[idx]
}

// valid reports whether a zero-based distance points at a byte that has
// actually been produced and is still inside the dictionary.
func (w *window) valid(dist uint32) bool {
	return uint64(dist) < uint64(w.size) && uint64(dist) < uint64(w.total)
}

type lenDecoder struct {
	choice  uint16
	choice2 uint16
	low     [kNumPosStatesMax][8]uint16
	mid     [kNumPosStatesMax][8]uint16
	high    [256]uint16
}

func (ld *lenDecoder) reset() {
	ld.choice = kProbInit
	ld.choice2 = kProbInit
	for i := range ld.low {
		for j := range ld.low[i] {
			ld.low[i][j] = kProbInit
			ld.mid[i][j] = kProbInit
		}
	}
	for i := range ld.high {
		ld.high[i] = kProbInit
	}
}

// lzmaCore holds the LZMA symbol decoder state. It is shared by the LZMA1
// and LZMA2 readers. Output is pulled through decodeInto, which keeps at
// most one partially copied match as pending state.
type lzmaCore struct {
	rc  rangeDecoder
	win window

	lc, lp, pb uint32
	posMask    uint32
	lpMask     uint32

	state uint32
	rep   [4]uint32 // zero-based match distances

	isMatch    [kNumStates][kNumPosStatesMax]uint16
	isRep      [kNumStates]uint16
	isRepG0    [kNumStates]uint16
	isRepG1    [kNumStates]uint16
	isRepG2    [kNumStates]uint16
	isRep0Long [kNumStates][kNumPosStatesMax]uint16
	posSlot    [kNumLenToPosState][1 << kNumPosSlotBits]uint16
	posDec     [kSpecPosSize + 1]uint16
	align      [1 << kNumAlignBits]uint16
	lenDec     lenDecoder
	repLenDec  lenDecoder

	litProbs []uint16

	matchLeft uint32
	matchDist uint32 // zero-based distance of pending match bytes
	endMarker bool
}

func (c *lzmaCore) setProps(lc, lp, pb uint32) {
	c.lc, c.lp, c.pb = lc, lp, pb
	c.posMask = (1 << pb) - 1
	c.lpMask = (1 << lp) - 1
	n := 0x300 << (lc + lp)
	if cap(c.litProbs) >= n {
		c.litProbs = c.litProbs[:n]
	} else {
		c.litProbs = make([]uint16, n)
	}
}

func (c *lzmaCore) resetState() {
	c.state = 0
	c.rep = [4]uint32{}
	c.matchLeft = 0
	c.matchDist = 0
	c.endMarker = false
	for i := range c.isMatch {
		c.isRep[i] = kProbInit
		c.isRepG0[i] = kProbInit
		c.isRepG1[i] = kProbInit
		c.isRepG2[i] = kProbInit
		for j := range c.isMatch[i] {
			c.isMatch[i][j] = kProbInit
			c.isRep0Long[i][j] = kProbInit
		}
	}
	for i := range c.posSlot {
		for j := range c.posSlot[i] {
			c.posSlot[i][j] = kProbInit
		}
	}
	for i := range c.posDec {
		c.posDec[i] = kProbInit
	}
	for i := range c.align {
		c.align[i] = kProbInit
	}
	for i := range c.litProbs {
		c.litProbs[i] = kProbInit
	}
	c.lenDec.reset()
	c.repLenDec.reset()
}

func (c *lzmaCore) decodeLen(ld *lenDecoder, posState uint32) uint32 {
	if c.rc.decodeBit(&ld.choice) == 0 {
		return kMatchMinLen + c.rc.bitTree(ld.low[posState][:], 3)
	}
	if c.rc.decodeBit(&ld.choice2) == 0 {
		return 10 + c.rc.bitTree(ld.mid[posState][:], 3)
	}
	return 18 + c.rc.bitTree(ld.high[:], 8)
}

// decodeDistance decodes a zero-based match distance. 0xFFFFFFFF signals an
// end-of-stream marker.
func (c *lzmaCore) decodeDistance(length uint32) uint64 {
	lenState := length - kMatchMinLen
	if lenState >= kNumLenToPosState {
		lenState = kNumLenToPosState - 1
	}
	posSlot := c.rc.bitTree(c.posSlot[lenState][:], kNumPosSlotBits)
	if posSlot < 4 {
		return uint64(posSlot)
	}
	numDirectBits := (posSlot >> 1) - 1
	dist := uint64(2|(posSlot&1)) << numDirectBits
	if posSlot < kEndPosModelIndex {
		base := dist - uint64(posSlot)
		dist += uint64(c.rc.reverseBitTree(c.posDec[base:], numDirectBits))
	} else {
		dist += uint64(c.rc.decodeDirectBits(numDirectBits-kNumAlignBits)) << kNumAlignBits
		dist += uint64(c.rc.reverseBitTree(c.align[:], kNumAlignBits))
	}
	return dist
}

func (c *lzmaCore) decodeLiteral(posState uint32) byte {
	_ = posState
	prev := c.win.last()
	litState := ((uint32(c.win.total) & c.lpMask) << c.lc) + (uint32(prev) >> (8 - c.lc))
	probs := c.litProbs[litState*0x300:]

	symbol := uint32(1)
	if c.state < kNumLitStates {
		for symbol < 0x100 {
			symbol = symbol<<1 | c.rc.decodeBit(&probs[symbol])
			if c.rc.err != nil {
				return 0
			}
		}
		return byte(symbol)
	}

	// Matched literal: the previous byte here comes from rep0.
	matchByte := c.win.get(c.rep[0])
	for symbol < 0x100 {
		matchBit := uint32(matchByte>>7) & 1
		matchByte <<= 1
		bit := c.rc.decodeBit(&probs[((1+matchBit)<<8)+symbol])
		symbol = symbol<<1 | bit
		if c.rc.err != nil {
			return 0
		}
		if matchBit != bit {
			for symbol < 0x100 {
				symbol = symbol<<1 | c.rc.decodeBit(&probs[symbol])
				if c.rc.err != nil {
					return 0
				}
			}
			break
		}
	}
	return byte(symbol)
}

// decodeInto decodes symbols into dst until dst is full, an end marker is
// reached (only if allowEnd is set) or the input is exhausted/corrupt.
// Pending match bytes that do not fit in dst stay in the core and are
// emitted on the next call.
func (c *lzmaCore) decodeInto(dst []byte, allowEnd bool) (n int, end bool, err error) {
	for n < len(dst) {
		if c.matchLeft > 0 {
			k := len(dst) - n
			if uint32(k) > c.matchLeft {
				k = int(c.matchLeft)
			}
			dist := c.matchDist
			for i := 0; i < k; i++ {
				b := c.win.get(dist)
				c.win.put(b)
				dst[n] = b
				n++
			}
			c.matchLeft -= uint32(k)
			continue
		}
		if c.rc.err != nil {
			return n, false, unexpected(c.rc.err)
		}

		posState := uint32(c.win.total) & c.posMask
		st := c.state

		if c.rc.decodeBit(&c.isMatch[st][posState]) == 0 {
			b := c.decodeLiteral(posState)
			if c.rc.err != nil {
				return n, false, unexpected(c.rc.err)
			}
			switch {
			case st < 4:
				c.state = 0
			case st < 10:
				c.state = st - 3
			default:
				c.state = st - 6
			}
			c.win.put(b)
			dst[n] = b
			n++
			continue
		}

		if c.rc.decodeBit(&c.isRep[st]) == 1 {
			if c.rc.decodeBit(&c.isRepG0[st]) == 0 {
				// Reuse rep0.
				if c.rc.decodeBit(&c.isRep0Long[st][posState]) == 0 {
					// Short rep: one byte from rep0.
					if c.rc.err != nil {
						return n, false, unexpected(c.rc.err)
					}
					if !c.win.valid(c.rep[0]) {
						return n, false, fmt.Errorf("%w: LZMA rep0 distance out of range", ErrCorrupt)
					}
					if st < kNumLitStates {
						c.state = 9
					} else {
						c.state = 11
					}
					c.matchDist = c.rep[0]
					c.matchLeft = 1
					continue
				}
				length := c.decodeLen(&c.repLenDec, posState)
				if c.rc.err != nil {
					return n, false, unexpected(c.rc.err)
				}
				if !c.win.valid(c.rep[0]) {
					return n, false, fmt.Errorf("%w: LZMA rep0 distance out of range", ErrCorrupt)
				}
				if st < kNumLitStates {
					c.state = 8
				} else {
					c.state = 11
				}
				c.matchDist = c.rep[0]
				c.matchLeft = length
				continue
			}

			// Reuse rep1, rep2 or rep3 and move it to front.
			var nr [4]uint32
			if c.rc.decodeBit(&c.isRepG1[st]) == 0 {
				nr = [4]uint32{c.rep[1], c.rep[0], c.rep[2], c.rep[3]}
			} else if c.rc.decodeBit(&c.isRepG2[st]) == 0 {
				nr = [4]uint32{c.rep[2], c.rep[0], c.rep[1], c.rep[3]}
			} else {
				nr = [4]uint32{c.rep[3], c.rep[0], c.rep[1], c.rep[2]}
			}
			length := c.decodeLen(&c.repLenDec, posState)
			if c.rc.err != nil {
				return n, false, unexpected(c.rc.err)
			}
			if !c.win.valid(nr[0]) {
				return n, false, fmt.Errorf("%w: LZMA rep distance out of range", ErrCorrupt)
			}
			c.rep = nr
			if st < kNumLitStates {
				c.state = 8
			} else {
				c.state = 11
			}
			c.matchDist = nr[0]
			c.matchLeft = length
			continue
		}

		// New match.
		length := c.decodeLen(&c.lenDec, posState)
		if c.rc.err != nil {
			return n, false, unexpected(c.rc.err)
		}
		dist := c.decodeDistance(length)
		if c.rc.err != nil {
			return n, false, unexpected(c.rc.err)
		}
		if dist == kNumStatesEndMarker {
			if !allowEnd {
				return n, false, fmt.Errorf("%w: unexpected LZMA end marker", ErrCorrupt)
			}
			c.endMarker = true
			return n, true, nil
		}
		if dist >= uint64(c.win.size) || dist >= uint64(c.win.total) {
			return n, false, fmt.Errorf("%w: LZMA match distance %d out of range", ErrCorrupt, dist)
		}
		c.rep[3] = c.rep[2]
		c.rep[2] = c.rep[1]
		c.rep[1] = c.rep[0]
		c.rep[0] = uint32(dist)
		if st < kNumLitStates {
			c.state = 7
		} else {
			c.state = 10
		}
		c.matchDist = uint32(dist)
		c.matchLeft = length
	}
	return n, false, nil
}

func (c *lzmaCore) initWindow(dictSize uint32) error {
	if dictSize == 0 {
		dictSize = 4096
	}
	c.win.buf = make([]byte, dictSize)
	c.win.size = int(dictSize)
	c.win.reset()
	return nil
}

func effectiveMaxMemory(opts DecodeOptions) uint64 {
	if opts.MaxMemory == 0 {
		return defaultMaxMemory
	}
	return opts.MaxMemory
}

// lzma1Reader decodes a raw LZMA1 stream.
type lzma1Reader struct {
	core      lzmaCore
	br        *bufio.Reader
	remaining int64 // >= 0: known output size; < 0: until end marker
	started   bool
	done      bool
	err       error
}

// NewLZMA1Decoder returns a reader for a raw LZMA1 stream.
//
// propByte is the LZMA properties byte (lc/lp/pb). dictSize is the dictionary
// size in bytes (0 is treated as 4096). If outSize >= 0 the decoder stops
// after outSize bytes; if outSize < 0 it decodes until the LZMA end marker.
func NewLZMA1Decoder(r io.Reader, propByte byte, dictSize uint32, outSize int64, opts DecodeOptions) (io.Reader, error) {
	lc, lp, pb, err := parseProps(propByte)
	if err != nil {
		return nil, err
	}
	if dictSize == 0 {
		dictSize = 4096
	}
	maxMem := effectiveMaxMemory(opts)
	if uint64(dictSize) > maxMem {
		return nil, fmt.Errorf("%w: dictionary size %d exceeds limit %d", ErrMemoryLimit, dictSize, maxMem)
	}
	d := &lzma1Reader{
		br:        bufio.NewReaderSize(r, 32*1024),
		remaining: outSize,
	}
	if err := d.core.initWindow(dictSize); err != nil {
		return nil, err
	}
	d.core.setProps(lc, lp, pb)
	d.core.resetState()
	if outSize == 0 {
		d.started = true
		d.done = true
	}
	return d, nil
}

func (r *lzma1Reader) Read(p []byte) (int, error) {
	if r.err != nil {
		return 0, r.err
	}
	if r.done {
		return 0, io.EOF
	}
	if len(p) == 0 {
		return 0, nil
	}
	if !r.started {
		r.started = true
		if err := r.core.rc.init(r.br); err != nil {
			r.err = err
			return 0, err
		}
	}

	dst := p
	if r.remaining > 0 && int64(len(dst)) > r.remaining {
		dst = dst[:r.remaining]
	}
	n, end, err := r.core.decodeInto(dst, true)
	if r.remaining > 0 {
		r.remaining -= int64(n)
	}
	if err != nil {
		r.err = err
		if n > 0 {
			return n, nil
		}
		return 0, err
	}
	if end {
		if r.remaining > 0 {
			r.err = fmt.Errorf("%w: LZMA end marker before expected size", ErrCorrupt)
			if n > 0 {
				return n, nil
			}
			return 0, r.err
		}
		r.done = true
		if n > 0 {
			return n, nil
		}
		return 0, io.EOF
	}
	if r.remaining == 0 {
		r.done = true
		if n > 0 {
			return n, nil
		}
		return 0, io.EOF
	}
	if n == 0 {
		r.err = io.ErrNoProgress
		return 0, r.err
	}
	return n, nil
}

// LZMA2 chunk modes.
const (
	l2Control = iota
	l2Uncompressed
	l2Compressed
)

// lzma2Reader decodes a chunked LZMA2 stream. All input is read in exact
// amounts (no read-ahead buffering), so after EOF the underlying reader is
// positioned right after the LZMA2 end marker.
type lzma2Reader struct {
	r io.Reader

	core      lzmaCore
	outSize   int64
	total     int64
	needProps bool
	needDict  bool

	mode       int
	chunkLeft  int
	compSize   int
	scratch    []byte
	endChecked bool // end marker verified after reaching a known outSize

	err error
}

// NewLZMA2Decoder returns a reader for an LZMA2 stream.
//
// dictSize is the dictionary size in bytes. If outSize >= 0 it is the exact
// expected uncompressed size: a shorter stream yields an error and a chunk
// that would exceed it is rejected. If outSize < 0 decoding continues until
// the 0x00 end marker or a clean EOF at a chunk boundary.
func NewLZMA2Decoder(r io.Reader, dictSize uint32, outSize int64, opts DecodeOptions) (io.Reader, error) {
	if dictSize == 0 {
		dictSize = 4096
	}
	maxMem := effectiveMaxMemory(opts)
	if uint64(dictSize) > maxMem {
		return nil, fmt.Errorf("%w: dictionary size %d exceeds limit %d", ErrMemoryLimit, dictSize, maxMem)
	}
	d := &lzma2Reader{
		r:         r,
		outSize:   outSize,
		needProps: true,
		needDict:  true,
	}
	if err := d.core.initWindow(dictSize); err != nil {
		return nil, err
	}
	return d, nil
}

func (d *lzma2Reader) Read(p []byte) (int, error) {
	if d.err != nil {
		return 0, d.err
	}
	if len(p) == 0 {
		return 0, nil
	}
	if d.outSize >= 0 && d.total == d.outSize {
		if d.endChecked {
			d.err = io.EOF
			return 0, io.EOF
		}
		// Verify that the stream really ends here: anything other than
		// the 0x00 end marker means the declared size was exceeded.
		if err := d.checkEndMarker(); err != nil {
			d.err = err
			return 0, err
		}
		d.endChecked = true
		d.err = io.EOF
		return 0, io.EOF
	}
	empty := 0
	for {
		dst := p
		if d.outSize >= 0 && int64(len(dst)) > d.outSize-d.total {
			dst = dst[:d.outSize-d.total]
		}
		n, err := d.readSome(dst)
		if n > 0 {
			d.total += int64(n)
			if err != nil {
				d.err = err
			}
			return n, nil
		}
		if err != nil {
			d.err = err
			return 0, err
		}
		if len(dst) == 0 {
			d.err = io.EOF
			return 0, io.EOF
		}
		empty++
		if empty > 1000 {
			d.err = io.ErrNoProgress
			return 0, d.err
		}
	}
}

// checkEndMarker reads the next chunk control byte after the expected output
// size has been produced. Only the 0x00 end marker (or a clean EOF at the
// chunk boundary) is acceptable; any further chunk exceeds outSize.
func (d *lzma2Reader) checkEndMarker() error {
	var b [1]byte
	_, err := io.ReadFull(d.r, b[:])
	if err != nil {
		return unexpected(err)
	}
	if b[0] == 0x00 {
		return nil
	}
	if b[0] <= 0x02 || b[0] >= 0x80 {
		return fmt.Errorf("%w: LZMA2 output exceeds expected size %d", ErrCorrupt, d.outSize)
	}
	return fmt.Errorf("%w: invalid LZMA2 control byte %#x", ErrCorrupt, b[0])
}

func (d *lzma2Reader) readSome(dst []byte) (int, error) {
	if d.mode == l2Control {
		if err := d.readChunkHeader(); err != nil {
			return 0, err
		}
	}
	switch d.mode {
	case l2Uncompressed:
		k := len(dst)
		if k > d.chunkLeft {
			k = d.chunkLeft
		}
		n, err := d.r.Read(dst[:k])
		if n > 0 {
			for _, b := range dst[:n] {
				d.core.win.put(b)
			}
			d.chunkLeft -= n
			if d.chunkLeft == 0 {
				d.mode = l2Control
			}
			if err != nil && n < k {
				return n, unexpected(err)
			}
			return n, nil
		}
		if err != nil {
			return 0, unexpected(err)
		}
		return 0, nil

	case l2Compressed:
		k := len(dst)
		if k > d.chunkLeft {
			k = d.chunkLeft
		}
		n, _, err := d.core.decodeInto(dst[:k], false)
		if err != nil {
			if n > 0 {
				return n, err
			}
			return 0, err
		}
		if n == 0 {
			return 0, nil
		}
		d.chunkLeft -= n
		if d.chunkLeft == 0 {
			if ferr := d.finishCompressedChunk(); ferr != nil {
				return n, ferr
			}
		}
		return n, nil
	}
	return 0, nil
}

func (d *lzma2Reader) finishCompressedChunk() error {
	if d.core.matchLeft != 0 {
		return fmt.Errorf("%w: LZMA2 chunk produces more than its declared size", ErrCorrupt)
	}
	if d.core.rc.err != nil {
		return unexpected(d.core.rc.err)
	}
	if d.core.rc.cnt != int64(d.compSize) {
		return fmt.Errorf("%w: LZMA2 chunk used %d of %d compressed bytes", ErrCorrupt, d.core.rc.cnt, d.compSize)
	}
	d.mode = l2Control
	return nil
}

func (d *lzma2Reader) checkChunkSize(size int) error {
	if d.outSize >= 0 && d.total+int64(size) > d.outSize {
		return fmt.Errorf("%w: LZMA2 output exceeds expected size %d", ErrCorrupt, d.outSize)
	}
	return nil
}

func (d *lzma2Reader) readChunkHeader() error {
	var b [1]byte
	_, err := io.ReadFull(d.r, b[:])
	if err != nil {
		if err == io.EOF {
			// Clean EOF exactly at a chunk boundary is only acceptable when
			// the caller did not specify an exact output size.
			if d.outSize < 0 {
				return io.EOF
			}
			return fmt.Errorf("%w: LZMA2 stream ended at %d bytes, expected %d", io.ErrUnexpectedEOF, d.total, d.outSize)
		}
		return unexpected(err)
	}
	ctl := b[0]
	switch {
	case ctl == 0x00:
		if d.outSize >= 0 && d.total != d.outSize {
			return fmt.Errorf("%w: LZMA2 stream ended at %d bytes, expected %d", io.ErrUnexpectedEOF, d.total, d.outSize)
		}
		return io.EOF

	case ctl == 0x01 || ctl == 0x02:
		if ctl == 0x01 {
			d.needProps = true
			d.needDict = true
		} else if d.needDict {
			return fmt.Errorf("%w: LZMA2 stream does not start with a dictionary reset", ErrCorrupt)
		}
		var sz [2]byte
		if _, err := io.ReadFull(d.r, sz[:]); err != nil {
			return fmt.Errorf("%w: truncated LZMA2 chunk header: %v", ErrCorrupt, unexpected(err))
		}
		size := (int(sz[0])<<8 | int(sz[1])) + 1
		if err := d.checkChunkSize(size); err != nil {
			return err
		}
		if d.needDict {
			d.core.win.reset()
			d.needDict = false
		}
		d.mode = l2Uncompressed
		d.chunkLeft = size
		return nil

	case ctl >= 0x80:
		dictReset := ctl >= 0xE0
		withProps := ctl >= 0xC0
		stateReset := ctl >= 0xA0
		if dictReset {
			d.needProps = true
			d.needDict = true
		} else if d.needDict {
			return fmt.Errorf("%w: LZMA2 dictionary reset missing", ErrCorrupt)
		}

		var sz [2]byte
		if _, err := io.ReadFull(d.r, sz[:]); err != nil {
			return fmt.Errorf("%w: truncated LZMA2 chunk header: %v", ErrCorrupt, unexpected(err))
		}
		uncompSize := (int(ctl&0x1F)<<16 | int(sz[0])<<8 | int(sz[1])) + 1
		if _, err := io.ReadFull(d.r, sz[:]); err != nil {
			return fmt.Errorf("%w: truncated LZMA2 chunk header: %v", ErrCorrupt, unexpected(err))
		}
		compSize := (int(sz[0])<<8 | int(sz[1])) + 1

		var (
			lc, lp, pb uint32
		)
		if withProps {
			if _, err := io.ReadFull(d.r, b[:]); err != nil {
				return fmt.Errorf("%w: truncated LZMA2 properties: %v", ErrCorrupt, unexpected(err))
			}
			var perr error
			lc, lp, pb, perr = parseProps(b[0])
			if perr != nil {
				return perr
			}
		} else if d.needProps {
			return fmt.Errorf("%w: LZMA2 compressed chunk without properties after reset", ErrCorrupt)
		}
		if err := d.checkChunkSize(uncompSize); err != nil {
			return err
		}

		if cap(d.scratch) < compSize {
			d.scratch = make([]byte, compSize)
		}
		data := d.scratch[:compSize]
		if _, err := io.ReadFull(d.r, data); err != nil {
			return fmt.Errorf("%w: truncated LZMA2 chunk data: %v", ErrCorrupt, unexpected(err))
		}

		if dictReset {
			d.core.win.reset()
			d.needDict = false
		}
		if withProps {
			d.core.setProps(lc, lp, pb)
			d.core.resetState()
			d.needProps = false
		} else if stateReset {
			d.core.resetState()
		}

		src := &sliceSource{b: data}
		if err := d.core.rc.init(src); err != nil {
			return fmt.Errorf("%w: LZMA2 chunk range decoder init: %v", ErrCorrupt, err)
		}
		d.mode = l2Compressed
		d.chunkLeft = uncompSize
		d.compSize = compSize
		return nil

	default:
		return fmt.Errorf("%w: invalid LZMA2 control byte %#x", ErrCorrupt, ctl)
	}
}
