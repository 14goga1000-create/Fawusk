package lzma

import "io"

// The filters below implement the decoder direction of the BCJ
// (branch/call/jump) filters defined by the .xz and 7z formats: the encoder
// converts relative addresses to absolute ones and these filters convert
// them back. State is kept across Read calls, so arbitrary chunking of the
// input stream produces the same output as a one-shot conversion.

type bcjState struct {
	// State used only by the x86 filter.
	prevMask uint32
	prevPos  uint32
}

type bcjFunc func(st *bcjState, data []byte, nowPos uint32) int

const bcjBufferSize = 64 * 1024

// bcjReader streams data through a bcjFunc. Bytes that a filter cannot yet
// process (because a complete instruction may need lookahead) are kept in
// buf and prepended to the next read.
type bcjReader struct {
	r        io.Reader
	fn       bcjFunc
	st       bcjState
	nowPos   uint32
	buf      []byte
	pending  []byte
	pendOff  int
	tmp      [32 * 1024]byte
	eof      bool
	readErr  error
	err      error
	emptyCnt int
}

func newBCJReader(r io.Reader, startOffset uint32, fn bcjFunc) *bcjReader {
	return &bcjReader{
		r:      r,
		fn:     fn,
		nowPos: startOffset,
		st: bcjState{
			// The x86 filter treats prevPos as an absolute stream
			// position; -5 makes the first candidate use offset 5.
			prevPos: ^uint32(4),
		},
	}
}

func (b *bcjReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for {
		if b.pendOff < len(b.pending) {
			n := copy(p, b.pending[b.pendOff:])
			b.pendOff += n
			if b.pendOff == len(b.pending) {
				b.pending = b.pending[:0]
				b.pendOff = 0
			}
			return n, nil
		}
		if b.err != nil {
			return 0, b.err
		}
		if b.eof && len(b.buf) == 0 {
			return 0, io.EOF
		}

		if !b.eof && len(b.buf) < bcjBufferSize {
			n, err := b.r.Read(b.tmp[:])
			if n > 0 {
				b.buf = append(b.buf, b.tmp[:n]...)
			}
			if err != nil {
				if err == io.EOF {
					b.eof = true
				} else {
					b.readErr = err
					b.eof = true
				}
			}
			if n == 0 && err == nil {
				b.emptyCnt++
				if b.emptyCnt > 100 {
					b.err = io.ErrNoProgress
					return 0, b.err
				}
			} else {
				b.emptyCnt = 0
			}
			if !b.eof && len(b.buf) < bcjBufferSize {
				continue
			}
		}

		if len(b.buf) == 0 {
			if b.readErr != nil {
				b.err = b.readErr
				return 0, b.err
			}
			if b.eof {
				return 0, io.EOF
			}
			continue
		}

		consumed := b.fn(&b.st, b.buf, b.nowPos)
		if b.eof {
			// Everything the filter left at the end of the stream is
			// emitted unchanged.
			consumed = len(b.buf)
			if b.readErr != nil {
				b.err = b.readErr
			}
		}
		if consumed > 0 {
			b.nowPos += uint32(consumed)
			b.pending = append(b.pending[:0], b.buf[:consumed]...)
			b.pendOff = 0
			rest := len(b.buf) - consumed
			copy(b.buf, b.buf[consumed:])
			b.buf = b.buf[:rest]
		}
		if consumed == 0 && !b.eof {
			// Need more input for the filter to make progress. A full
			// buffer without progress would mean a broken filter.
			if len(b.buf) >= bcjBufferSize {
				b.err = ErrCorrupt
				return 0, b.err
			}
			continue
		}
	}
}

// x86Filter is the classic BCJ x86 decoder (CALL/JMP rel32).
func x86Filter(st *bcjState, data []byte, nowPos uint32) int {
	size := len(data)
	if size < 5 {
		return 0
	}
	maskToBit := [5]uint32{0, 1, 2, 2, 3}
	prevMask := st.prevMask
	prevPos := st.prevPos

	if nowPos-prevPos > 5 {
		prevPos = nowPos - 5
	}
	limit := size - 5
	bufPos := 0
	for bufPos <= limit {
		b := data[bufPos]
		if b != 0xE8 && b != 0xE9 {
			bufPos++
			continue
		}
		offset := nowPos + uint32(bufPos) - prevPos
		prevPos = nowPos + uint32(bufPos)
		if offset > 5 {
			prevMask = 0
		} else {
			for i := uint32(0); i < offset; i++ {
				prevMask &= 0x77
				prevMask <<= 1
			}
		}
		b = data[bufPos+4]
		if (b == 0x00 || b == 0xFF) && (prevMask>>1) <= 4 && (prevMask>>1) != 3 {
			src := uint32(data[bufPos+4])<<24 |
				uint32(data[bufPos+3])<<16 |
				uint32(data[bufPos+2])<<8 |
				uint32(data[bufPos+1])
			pc := nowPos + uint32(bufPos) + 5
			var dest uint32
			for {
				dest = src - pc
				if prevMask == 0 {
					break
				}
				i := maskToBit[prevMask>>1]
				b = byte(dest >> (24 - i*8))
				if b != 0x00 && b != 0xFF {
					break
				}
				src = dest ^ ((uint32(1) << (32 - i*8)) - 1)
			}
			data[bufPos+4] = byte(0 - ((dest >> 24) & 1))
			data[bufPos+3] = byte(dest >> 16)
			data[bufPos+2] = byte(dest >> 8)
			data[bufPos+1] = byte(dest)
			bufPos += 5
			prevMask = 0
		} else {
			bufPos++
			prevMask |= 1
			if b == 0x00 || b == 0xFF {
				prevMask |= 0x10
			}
		}
	}
	st.prevMask = prevMask
	st.prevPos = prevPos
	return bufPos
}

// armFilter converts ARM BL instructions (little-endian).
func armFilter(_ *bcjState, data []byte, nowPos uint32) int {
	size := len(data) &^ 3
	i := 0
	for ; i < size; i += 4 {
		if data[i+3] == 0xEB {
			src := uint32(data[i+2])<<16 | uint32(data[i+1])<<8 | uint32(data[i])
			src <<= 2
			dest := src - (nowPos + uint32(i) + 8)
			dest >>= 2
			data[i+2] = byte(dest >> 16)
			data[i+1] = byte(dest >> 8)
			data[i] = byte(dest)
		}
	}
	return i
}

// armThumbFilter converts ARM Thumb BL pairs (little-endian).
func armThumbFilter(_ *bcjState, data []byte, nowPos uint32) int {
	if len(data) < 4 {
		return 0
	}
	limit := len(data) - 4
	i := 0
	for ; i <= limit; i += 2 {
		if data[i+1]&0xF8 == 0xF0 && data[i+3]&0xF8 == 0xF8 {
			src := (uint32(data[i+1])&7)<<19 |
				uint32(data[i])<<11 |
				(uint32(data[i+3])&7)<<8 |
				uint32(data[i+2])
			src <<= 1
			dest := src - (nowPos + uint32(i) + 4)
			dest >>= 1
			data[i+1] = 0xF0 | byte((dest>>19)&7)
			data[i] = byte(dest >> 11)
			data[i+3] = 0xF8 | byte((dest>>8)&7)
			data[i+2] = byte(dest)
			i += 2
		}
	}
	return i
}

// ppcFilter converts PowerPC (big-endian) branch instructions.
func ppcFilter(_ *bcjState, data []byte, nowPos uint32) int {
	size := len(data) &^ 3
	i := 0
	for ; i < size; i += 4 {
		if data[i]>>2 == 0x12 && data[i+3]&3 == 1 {
			src := uint32(data[i]&3)<<24 |
				uint32(data[i+1])<<16 |
				uint32(data[i+2])<<8 |
				uint32(data[i+3]&^3)
			dest := src - (nowPos + uint32(i))
			data[i] = 0x48 | byte((dest>>24)&3)
			data[i+1] = byte(dest >> 16)
			data[i+2] = byte(dest >> 8)
			data[i+3] = data[i+3]&3 | byte(dest)
		}
	}
	return i
}

// sparcFilter converts SPARC (big-endian) CALL instructions.
func sparcFilter(_ *bcjState, data []byte, nowPos uint32) int {
	size := len(data) &^ 3
	i := 0
	for ; i < size; i += 4 {
		if (data[i] == 0x40 && data[i+1]&0xC0 == 0x00) ||
			(data[i] == 0x7F && data[i+1]&0xC0 == 0xC0) {
			src := uint32(data[i])<<24 | uint32(data[i+1])<<16 | uint32(data[i+2])<<8 | uint32(data[i+3])
			src <<= 2
			dest := src - (nowPos + uint32(i))
			dest >>= 2
			dest = ((0-((dest>>22)&1))<<22)&0x3FFFFFFF |
				(dest & 0x3FFFFF) |
				0x40000000
			data[i] = byte(dest >> 24)
			data[i+1] = byte(dest >> 16)
			data[i+2] = byte(dest >> 8)
			data[i+3] = byte(dest)
		}
	}
	return i
}

// ia64Filter converts IA64 (Itanium) branch bundles.
func ia64Filter(_ *bcjState, data []byte, nowPos uint32) int {
	branchTable := [32]uint32{
		0, 0, 0, 0, 0, 0, 0, 0,
		0, 0, 0, 0, 0, 0, 0, 0,
		4, 4, 6, 6, 0, 0, 7, 7,
		4, 4, 0, 0, 4, 4, 0, 0,
	}
	size := len(data) &^ 15
	for i := 0; i < size; i += 16 {
		instrTemplate := uint32(data[i] & 0x1F)
		mask := branchTable[instrTemplate]
		bitPos := uint32(5)
		for slot := 0; slot < 3; slot, bitPos = slot+1, bitPos+41 {
			if (mask>>uint(slot))&1 == 0 {
				continue
			}
			bytePos := bitPos >> 3
			bitRes := bitPos & 7
			var instruction uint64
			for j := 0; j < 6; j++ {
				instruction |= uint64(data[i+int(bytePos)+j]) << (8 * uint(j))
			}
			instNorm := instruction >> bitRes
			if (instNorm>>37)&0xF == 0x5 && (instNorm>>9)&0x7 == 0 {
				src := uint32((instNorm >> 13) & 0xFFFFF)
				src |= uint32((instNorm>>36)&1) << 20
				src <<= 4
				dest := src - (nowPos + uint32(i))
				dest >>= 4
				instNorm &^= uint64(0x8FFFFF) << 13
				instNorm |= uint64(dest&0xFFFFF) << 13
				instNorm |= uint64(dest&0x100000) << (36 - 20)
				instruction &= (uint64(1) << bitRes) - 1
				instruction |= instNorm << bitRes
				for j := 0; j < 6; j++ {
					data[i+int(bytePos)+j] = byte(instruction >> (8 * uint(j)))
				}
			}
		}
	}
	return size
}

// NewX86Filter returns a reader that applies the BCJ x86 decoder filter
// (CALL/JMP rel32) to the bytes read from r. startOffset is the stream
// position of the first byte.
func NewX86Filter(r io.Reader, startOffset uint32) io.Reader {
	return newBCJReader(r, startOffset, x86Filter)
}

// NewARMFilter returns a reader that applies the BCJ ARM decoder filter.
func NewARMFilter(r io.Reader, startOffset uint32) io.Reader {
	return newBCJReader(r, startOffset, armFilter)
}

// NewARMThumbFilter returns a reader that applies the BCJ ARM Thumb decoder
// filter.
func NewARMThumbFilter(r io.Reader, startOffset uint32) io.Reader {
	return newBCJReader(r, startOffset, armThumbFilter)
}

// NewSPARCFilter returns a reader that applies the BCJ SPARC decoder filter.
func NewSPARCFilter(r io.Reader, startOffset uint32) io.Reader {
	return newBCJReader(r, startOffset, sparcFilter)
}

// NewPPCFilter returns a reader that applies the BCJ PowerPC (big-endian)
// decoder filter.
func NewPPCFilter(r io.Reader, startOffset uint32) io.Reader {
	return newBCJReader(r, startOffset, ppcFilter)
}

// NewIA64Filter returns a reader that applies the BCJ IA64 decoder filter.
func NewIA64Filter(r io.Reader, startOffset uint32) io.Reader {
	return newBCJReader(r, startOffset, ia64Filter)
}
