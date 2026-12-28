package deflate

import (
	"bytes"
	"io"
)

// Decoder block states.
const (
	stateHeader = iota // expecting a block header (BFINAL/BTYPE)
	stateHuff          // inside a fixed/dynamic Huffman block
	stateStored        // inside a stored block
	stateFinish        // final block ended; wrapper trailer must be checked
)

// streamDecoder is a streaming raw DEFLATE decoder. It keeps a 64 KiB output
// buffer: the first part holds history needed for back-references and the
// remainder is pending output handed to the caller. Memory use is constant
// no matter how large the compressed or decompressed stream is.
type streamDecoder struct {
	br         bitReader
	litDyn     huffTable
	distDyn    huffTable
	clTbl      huffTable
	litTbl     *huffTable
	distTbl    *huffTable
	state      int
	final      bool
	storedLeft int
	histLen    int // bytes produced in the current member, capped at 32 KiB

	buf      [outBufSize]byte
	pos      int // write index in buf
	consumed int // read index in buf

	err       error
	closed    bool
	maxOutput int64
	delivered int64
	onOutput  func([]byte)               // optional checksum hook (wrappers)
	onEnd     func(*streamDecoder) error // optional trailer hook; io.EOF ends stream, nil = next member
}

func newStreamDecoder(r io.Reader, maxOutput int64) *streamDecoder {
	d := &streamDecoder{maxOutput: maxOutput}
	d.br = newBitReader(r)
	if r == nil {
		d.br.srcErr = errNilReader
	}
	return d
}

// ReaderOptions configures optional limits for streaming readers created by
// NewReaderOptions, NewZlibReaderOptions and NewGzipReaderOptions.
type ReaderOptions struct {
	// MaxOutput caps the total number of decompressed bytes returned by Read
	// across the whole stream (all gzip members included). A stream that would
	// produce more fails with ErrOutputTooLarge after at most MaxOutput bytes
	// have been returned. Zero or negative means unlimited. Streaming decoders
	// keep memory bounded regardless; this limit guards against decompression
	// bombs when the caller reads until EOF.
	MaxOutput int64
}

// NewReader creates a streaming raw DEFLATE (RFC 1951) decoder reading from r.
// It has no decoded-size limit; use NewReaderOptions or DecodeAllLimit to
// impose one. Close does not close r.
func NewReader(r io.Reader) (io.ReadCloser, error) {
	if r == nil {
		return nil, errNilReader
	}
	return newStreamDecoder(r, 0), nil
}

// NewReaderOptions is like NewReader with an optional output limit.
func NewReaderOptions(r io.Reader, opts ReaderOptions) io.ReadCloser {
	return newStreamDecoder(r, opts.MaxOutput)
}

// DecodeAll decodes a complete raw DEFLATE stream from src, appending the
// decompressed bytes to dst. It enforces DefaultMaxOutput (1 GiB); use
// DecodeAllLimit to choose a different cap.
func DecodeAll(src, dst []byte) ([]byte, error) {
	return DecodeAllLimit(src, dst, DefaultMaxOutput)
}

// DecodeAllLimit is like DecodeAll but returns ErrOutputTooLarge if the stream
// decodes to more than maxOutput bytes (at most maxOutput decoded bytes are
// appended in that case). A non-positive maxOutput means DefaultMaxOutput.
func DecodeAllLimit(src, dst []byte, maxOutput int64) ([]byte, error) {
	if maxOutput <= 0 {
		maxOutput = DefaultMaxOutput
	}
	d := newStreamDecoder(bytes.NewReader(src), maxOutput)
	return appendAll(d, dst)
}

// appendAll reads d to EOF appending to dst, growing the slice geometrically.
func appendAll(d io.Reader, dst []byte) ([]byte, error) {
	for {
		if len(dst) == cap(dst) {
			n := len(dst) * 2
			if n < 512 {
				n = 512
			}
			if n < len(dst)+32*1024 {
				n = len(dst) + 32*1024
			}
			nd := make([]byte, len(dst), n)
			copy(nd, dst)
			dst = nd
		}
		m, err := d.Read(dst[len(dst):cap(dst)])
		dst = dst[:len(dst)+m]
		if err != nil {
			if err == io.EOF {
				return dst, nil
			}
			return dst, err
		}
		if m == 0 {
			return dst, io.ErrNoProgress
		}
	}
}

// Read implements io.Reader.
func (d *streamDecoder) Read(p []byte) (int, error) {
	if d.closed {
		return 0, ErrClosed
	}
	if len(p) == 0 {
		return 0, nil
	}
	for {
		if d.consumed < d.pos {
			avail := d.pos - d.consumed
			if d.maxOutput > 0 {
				rem := d.maxOutput - d.delivered
				if rem <= 0 {
					// More decompressed bytes exist past the configured limit.
					d.consumed = d.pos
					return 0, ErrOutputTooLarge
				}
				if int64(avail) > rem {
					avail = int(rem)
				}
			}
			if avail > len(p) {
				avail = len(p)
			}
			n := copy(p[:avail], d.buf[d.consumed:d.consumed+avail])
			d.consumed += n
			d.delivered += int64(n)
			return n, nil
		}
		if d.err != nil {
			return 0, d.err
		}
		d.run()
	}
}

// Close implements io.Closer. It does not close the underlying reader.
func (d *streamDecoder) Close() error {
	d.closed = true
	return nil
}

// compact discards delivered bytes while keeping the last 32 KiB of history
// at the front of buf. It is only called when no pending bytes remain
// (consumed == pos), so after compaction all retained bytes are history and
// consumed == pos again.
func (d *streamDecoder) compact() {
	if d.pos > windowSize {
		shift := d.pos - windowSize
		copy(d.buf[:windowSize], d.buf[shift:d.pos])
		d.pos = windowSize
	}
	d.consumed = d.pos
}

// run decodes until pending output is available, the output buffer is nearly
// full, or the stream ends with an error/EOF.
func (d *streamDecoder) run() {
	d.compact()
	for d.err == nil {
		if d.state == stateFinish {
			if err := d.finishMember(); err != nil {
				d.err = err
				return
			}
			if d.pos > 0 {
				return
			}
			continue
		}
		if d.pos >= outBufSize-maxMatchLen {
			return
		}
		start := d.pos
		switch d.state {
		case stateHeader:
			d.readBlockHeader()
		case stateStored:
			d.copyStored()
		case stateHuff:
			d.inflateHuff()
		default:
			d.err = ErrCorrupt
		}
		produced := d.pos - start
		if produced > 0 {
			if d.onOutput != nil {
				d.onOutput(d.buf[start:d.pos])
			}
			if d.state == stateHeader {
				// A non-final block ended and produced output. Deliver it now
				// so interactive/streaming peers do not block on the next
				// block header.
				return
			}
		}
	}
}

// finishMember is called at the end of a final block. It byte-aligns the
// reader and lets a wrapper verify the trailer. A nil return means the wrapper
// prepared another member (gzip); io.EOF ends the stream.
func (d *streamDecoder) finishMember() error {
	d.br.align()
	d.state = stateHeader
	d.final = false
	if d.onEnd == nil {
		return io.EOF
	}
	return d.onEnd(d)
}

// readBlockHeader parses BFINAL, BTYPE (and the stored-block header or the
// dynamic Huffman tables) and switches state accordingly.
func (d *streamDecoder) readBlockHeader() {
	bfinal, err := d.br.readBits(1)
	if err != nil {
		d.err = err
		return
	}
	d.final = bfinal != 0
	btype, err := d.br.readBits(2)
	if err != nil {
		d.err = err
		return
	}
	switch btype {
	case 0:
		d.br.align()
		var hdr [4]byte
		for i := 0; i < 4; i++ {
			b, err := d.br.readAlignedByte()
			if err != nil {
				d.err = eofToUnexpected(err)
				return
			}
			hdr[i] = b
		}
		length := int(hdr[0]) | int(hdr[1])<<8
		nlength := int(hdr[2]) | int(hdr[3])<<8
		if length != (^nlength)&0xffff {
			d.err = ErrCorrupt
			return
		}
		if length == 0 {
			if d.final {
				d.state = stateFinish
			} else {
				d.state = stateHeader
			}
			return
		}
		d.storedLeft = length
		d.state = stateStored
	case 1:
		d.litTbl = &fixedLit
		d.distTbl = &fixedDist
		d.state = stateHuff
	case 2:
		if err := d.readDynamicHeader(); err != nil {
			d.err = err
			return
		}
		d.litTbl = &d.litDyn
		d.distTbl = &d.distDyn
		d.state = stateHuff
	default:
		d.err = ErrCorrupt
	}
}

// readDynamicHeader parses the dynamic Huffman block header (RFC 1951 3.2.7)
// and builds the literal/length and distance decoding tables.
func (d *streamDecoder) readDynamicHeader() error {
	br := &d.br
	v, err := br.readBits(5)
	if err != nil {
		return err
	}
	hlit := int(v) + 257
	if hlit > literalSymbols {
		return ErrCorrupt
	}
	v, err = br.readBits(5)
	if err != nil {
		return err
	}
	hdist := int(v) + 1
	if hdist > distanceSymbols {
		return ErrCorrupt
	}
	v, err = br.readBits(4)
	if err != nil {
		return err
	}
	hclen := int(v) + 4
	var clLens [codeLengthSymbols]uint8
	for i := 0; i < hclen; i++ {
		x, err := br.readBits(3)
		if err != nil {
			return err
		}
		clLens[codeLengthOrder[i]] = uint8(x)
	}
	if err := d.clTbl.build(clLens[:]); err != nil {
		return err
	}
	var lens [literalSymbols + 32]uint8
	total := hlit + hdist
	for i := 0; i < total; {
		sym, err := d.decodeSymbol(&d.clTbl)
		if err != nil {
			return err
		}
		switch {
		case sym < 16:
			lens[i] = uint8(sym)
			i++
		case sym == 16:
			if i == 0 {
				return ErrCorrupt
			}
			x, err := br.readBits(2)
			if err != nil {
				return err
			}
			rep := int(x) + 3
			if i+rep > total {
				return ErrCorrupt
			}
			prev := lens[i-1]
			for k := 0; k < rep; k++ {
				lens[i] = prev
				i++
			}
		case sym == 17:
			x, err := br.readBits(3)
			if err != nil {
				return err
			}
			rep := int(x) + 3
			if i+rep > total {
				return ErrCorrupt
			}
			for k := 0; k < rep; k++ {
				lens[i] = 0
				i++
			}
		case sym == 18:
			x, err := br.readBits(7)
			if err != nil {
				return err
			}
			rep := int(x) + 11
			if i+rep > total {
				return ErrCorrupt
			}
			for k := 0; k < rep; k++ {
				lens[i] = 0
				i++
			}
		default:
			return ErrCorrupt
		}
	}
	litLens := lens[:hlit]
	distLens := lens[hlit:total]
	if litLens[256] == 0 {
		return ErrCorrupt
	}
	if err := d.litDyn.build(litLens); err != nil {
		return err
	}
	if err := d.distDyn.build(distLens); err != nil {
		return err
	}
	return nil
}

// decodeSymbol decodes one Huffman symbol from the current bit position.
func (d *streamDecoder) decodeSymbol(t *huffTable) (int, error) {
	br := &d.br
	if br.nb < primaryBits {
		br.more()
	}
	e := &t.primary[uint32(br.bb)&primaryMask]
	if e.bits == 0 {
		if br.nb < primaryBits {
			return 0, br.shortErr()
		}
		return 0, ErrCorrupt
	}
	if e.bits == huffSubtable {
		subBits := uint(t.subBits)
		total := uint(primaryBits) + subBits
		if br.nb < total {
			br.more()
		}
		idx := (br.bb >> primaryBits) & ((uint64(1) << subBits) - 1)
		e2 := &t.subs[e.sub+uint32(idx)]
		if e2.bits == 0 {
			if br.nb < total {
				return 0, br.shortErr()
			}
			return 0, ErrCorrupt
		}
		n := uint(e2.bits)
		if br.nb < n {
			return 0, br.shortErr()
		}
		br.bb >>= n
		br.nb -= n
		return int(e2.sym), nil
	}
	n := uint(e.bits)
	if br.nb < n {
		return 0, br.shortErr()
	}
	br.bb >>= n
	br.nb -= n
	return int(e.sym), nil
}

// inflateHuff decodes symbols of the current Huffman block until end-of-block
// or until the output buffer has no room for another maximum-length match.
func (d *streamDecoder) inflateHuff() {
	for d.pos < outBufSize-maxMatchLen {
		sym, err := d.decodeSymbol(d.litTbl)
		if err != nil {
			d.err = err
			return
		}
		if sym < 256 {
			d.buf[d.pos] = byte(sym)
			d.pos++
			if d.histLen < windowSize {
				d.histLen++
			}
			continue
		}
		if sym == 256 {
			if d.final {
				d.state = stateFinish
			} else {
				d.state = stateHeader
			}
			return
		}
		if sym > 285 {
			d.err = ErrCorrupt
			return
		}
		li := sym - 257
		x, err := d.br.readBits(uint(lengthExtra[li]))
		if err != nil {
			d.err = err
			return
		}
		length := int(lengthBase[li]) + int(x)
		dsym, err := d.decodeSymbol(d.distTbl)
		if err != nil {
			d.err = err
			return
		}
		if dsym > 29 {
			d.err = ErrCorrupt
			return
		}
		x, err = d.br.readBits(uint(distExtra[dsym]))
		if err != nil {
			d.err = err
			return
		}
		dist := int(distBase[dsym]) + int(x)
		if dist > d.histLen {
			d.err = ErrCorrupt
			return
		}
		d.copyMatch(dist, length)
		if d.histLen < windowSize {
			d.histLen += length
			if d.histLen > windowSize {
				d.histLen = windowSize
			}
		}
	}
}

// copyMatch appends length bytes copied from distance dist back in the output
// window. Overlapping copies (dist < length) repeat the last dist bytes; the
// loop copies progressively larger non-overlapping chunks so the amount
// copied roughly doubles each step.
func (d *streamDecoder) copyMatch(dist, length int) {
	pos := d.pos
	if dist >= length {
		copy(d.buf[pos:pos+length], d.buf[pos-dist:pos-dist+length])
		d.pos = pos + length
		return
	}
	first := dist
	if first > length {
		first = length
	}
	copy(d.buf[pos:pos+first], d.buf[pos-dist:pos-dist+first])
	filled := first
	for filled < length {
		m := dist + filled
		if m > length-filled {
			m = length - filled
		}
		copy(d.buf[pos+filled:pos+filled+m], d.buf[pos-dist:pos-dist+m])
		filled += m
	}
	d.pos = pos + length
}

// copyStored copies as much of the current stored block as fits into buf.
func (d *streamDecoder) copyStored() {
	space := outBufSize - d.pos
	n := d.storedLeft
	if n > space {
		n = space
	}
	if err := d.br.readAlignedFull(d.buf[d.pos : d.pos+n]); err != nil {
		d.err = err
		return
	}
	d.pos += n
	d.storedLeft -= n
	if d.histLen < windowSize {
		d.histLen += n
		if d.histLen > windowSize {
			d.histLen = windowSize
		}
	}
	if d.storedLeft == 0 {
		if d.final {
			d.state = stateFinish
		} else {
			d.state = stateHeader
		}
	}
}
