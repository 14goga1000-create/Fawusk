package rar

import "io"

// byteSource is a byte-oriented, sequential source of packed archive data.
type byteSource interface {
	io.Reader
	io.ByteReader
}

// bitReader is implemented by both bit-stream readers used by the decoders.
type bitReader interface {
	readBits(n uint8) (int, error)
	unreadBits(n uint8)
}

// r5bits reads bits MSB-first from a byteSource while honouring a per-block
// bit budget. Reaching the budget returns io.EOF, while physical exhaustion of
// the source returns ErrCorruptData.
type r5bits struct {
	src  byteSource
	v    uint64
	n    uint8
	left int
}

func (r *r5bits) reset(src byteSource) { r.src = src }

func (r *r5bits) setLimit(bits int) {
	r.left = bits
	r.n = 0
}

// ReadByte returns the next byte of the stream. It is used for block headers,
// which are byte aligned and not covered by the previous block's bit budget.
func (r *r5bits) ReadByte() (byte, error) {
	if r.n == 0 {
		b, err := r.src.ReadByte()
		if err != nil {
			if err == io.EOF {
				return 0, io.EOF
			}
			return 0, err
		}
		return b, nil
	}
	v, err := r.readBits(8)
	if err != nil {
		return 0, err
	}
	return byte(v), nil
}

func (r *r5bits) readBits(n uint8) (int, error) {
	for r.n < n {
		if r.left == 0 {
			return 0, io.EOF
		}
		c, err := r.src.ReadByte()
		if err != nil {
			if err == io.EOF {
				return 0, ErrCorruptData
			}
			return 0, err
		}
		r.v = r.v<<8 | uint64(c)
		r.n += 8
		r.left -= 8
		if r.left < 0 {
			extra := uint8(-r.left)
			r.left = 0
			if extra >= r.n {
				r.v, r.n = 0, 0
			} else {
				r.v >>= extra
				r.n -= extra
			}
		}
	}
	r.n -= n
	if n == 0 {
		return 0, nil
	}
	return int((r.v >> r.n) & (uint64(1)<<n - 1)), nil
}

func (r *r5bits) unreadBits(n uint8) {
	r.n += n
}

// r3bits reads bits MSB-first from a byteSource without a block budget
// (RAR 1.5-4.x packed streams are delimited by end markers instead).
type r3bits struct {
	src byteSource
	v   uint64
	n   uint8
}

func (r *r3bits) reset(src byteSource) {
	r.src = src
	r.v = 0
	r.n = 0
}

func (r *r3bits) readBits(n uint8) (int, error) {
	for r.n < n {
		b, err := r.src.ReadByte()
		if err != nil {
			return 0, err
		}
		r.v = r.v<<8 | uint64(b)
		r.n += 8
	}
	r.n -= n
	if n == 0 {
		return 0, nil
	}
	return int((r.v >> r.n) & (uint64(1)<<n - 1)), nil
}

func (r *r3bits) unreadBits(n uint8) { r.n += n }

func (r *r3bits) alignByte() { r.n -= r.n & 7 }

// ReadByte returns the next byte, taking buffered bits into account.
func (r *r3bits) ReadByte() (byte, error) {
	if r.n == 0 {
		return r.src.ReadByte()
	}
	v, err := r.readBits(8)
	if err != nil {
		return 0, err
	}
	return byte(v), nil
}

// Read implements io.Reader over the bit stream.
func (r *r3bits) Read(p []byte) (int, error) {
	if r.n == 0 {
		return r.src.Read(p)
	}
	for i := 0; i < len(p); i++ {
		b, err := r.readBits(8)
		if err != nil {
			return i, err
		}
		p[i] = byte(b)
	}
	return len(p), nil
}

// r3uint32 reads a variable-length unsigned 32-bit integer as used by RAR3
// filter descriptors and the VM bytecode.
func (r *r3bits) readUint32() (uint32, error) {
	n, err := r.readBits(2)
	if err != nil {
		return 0, err
	}
	switch n {
	case 0:
		v, err := r.readBits(4)
		return uint32(v), err
	case 1:
		a, err := r.readBits(4)
		if err != nil {
			return 0, err
		}
		if a == 0 {
			b, err := r.readBits(8)
			if err != nil {
				return 0, err
			}
			return uint32(b) | 0xFFFFFF00, nil
		}
		b, err := r.readBits(4)
		if err != nil {
			return 0, err
		}
		return uint32(a<<4 | b), nil
	case 2:
		v, err := r.readBits(16)
		return uint32(v), err
	default:
		v, err := r.readBits(32)
		return uint32(v), err
	}
}

const (
	huffMaxBits   = 15
	huffQuickBits = 10
	huffQuickSize = 1 << huffQuickBits
)

// huffDecoder is a canonical, MSB-first Huffman decoder with a fast lookup
// table for short codes. Code lengths are limited to 15 bits.
type huffDecoder struct {
	limit  [huffMaxBits + 1]uint32
	pos    [huffMaxBits + 1]uint32
	symbol []uint16
	quick  [huffQuickSize]uint32 // (symbol<<4)|length, 0 means slow path
	minLen uint8
	valid  bool
}

func (h *huffDecoder) init(lengths []byte) error {
	var count [huffMaxBits + 1]uint32
	for _, l := range lengths {
		if l > huffMaxBits {
			return ErrCorruptData
		}
		if l == 0 {
			continue
		}
		count[l]++
	}
	h.limit[0] = 0
	h.pos[0] = 0
	h.minLen = 0
	for i := 1; i <= huffMaxBits; i++ {
		h.limit[i] = h.limit[i-1] + count[i]<<(huffMaxBits-i)
		h.pos[i] = h.pos[i-1] + count[i-1]
		if h.minLen == 0 && count[i] > 0 {
			h.minLen = uint8(i)
		}
	}
	if h.minLen == 0 {
		// An empty table is legal in blocks that do not use the alphabet;
		// attempting to decode a symbol with it is an error.
		h.valid = false
		return nil
	}
	if cap(h.symbol) >= len(lengths) {
		h.symbol = h.symbol[:len(lengths)]
	} else {
		h.symbol = make([]uint16, len(lengths))
	}
	next := h.pos
	for sym, l := range lengths {
		if l > 0 {
			h.symbol[next[l]] = uint16(sym)
			next[l]++
		}
	}
	for i := range h.quick {
		h.quick[i] = 0
	}
	for p := 0; p < huffQuickSize; p++ {
		v := uint32(p) << (huffMaxBits - huffQuickBits)
		for l := 1; l <= huffQuickBits; l++ {
			if v < h.limit[l] {
				first := h.limit[l-1] >> (huffMaxBits - l)
				code := uint32(p) >> (huffQuickBits - l)
				idx := h.pos[l] + code - first
				if idx < uint32(len(h.symbol)) {
					h.quick[p] = uint32(h.symbol[idx])<<4 | uint32(l)
				}
				break
			}
		}
	}
	h.valid = true
	return nil
}

// decode reads the next symbol. It returns io.EOF only when br reports the end
// of the current bit block.
func (h *huffDecoder) decode(br bitReader) (int, error) {
	n, err := br.readBits(huffQuickBits)
	if err == nil {
		if e := h.quick[n]; e != 0 {
			l := uint8(e & 0xf)
			br.unreadBits(huffQuickBits - l)
			return int(e >> 4), nil
		}
		code := uint32(n)
		for l := uint8(huffQuickBits + 1); l <= huffMaxBits; l++ {
			b, err := br.readBits(1)
			if err != nil {
				return 0, err
			}
			code = code<<1 | uint32(b)
			if code<<(huffMaxBits-l) < h.limit[l] {
				first := h.limit[l-1] >> (huffMaxBits - l)
				idx := h.pos[l] + code - first
				if idx >= uint32(len(h.symbol)) {
					return 0, ErrCorruptData
				}
				return int(h.symbol[idx]), nil
			}
		}
		return 0, ErrCorruptData
	}
	if err != io.EOF {
		return 0, err
	}
	// Fewer than huffQuickBits bits remain in the block: decode bit by bit.
	var code uint32
	for l := uint8(1); l <= huffMaxBits; l++ {
		b, err := br.readBits(1)
		if err != nil {
			return 0, err
		}
		code = code<<1 | uint32(b)
		if code<<(huffMaxBits-l) < h.limit[l] {
			first := h.limit[l-1] >> (huffMaxBits - l)
			idx := h.pos[l] + code - first
			if idx >= uint32(len(h.symbol)) {
				return 0, ErrCorruptData
			}
			return int(h.symbol[idx]), nil
		}
	}
	return 0, ErrCorruptData
}

// readCodeLengths reads the code length table shared by the RAR3 and RAR5
// decoders. When addOld is set the decoded lengths are added to the existing
// table values (modulo 16), otherwise they replace them.
func readCodeLengths(br bitReader, codeLengths []byte, addOld bool) error {
	var bl [20]byte
	for i := 0; i < len(bl); i++ {
		n, err := br.readBits(4)
		if err != nil {
			return err
		}
		if n == 15 {
			cnt, err := br.readBits(4)
			if err != nil {
				return err
			}
			if cnt > 0 {
				i += cnt + 1
				continue
			}
		}
		bl[i] = byte(n)
	}
	var dec huffDecoder
	if err := dec.init(bl[:]); err != nil {
		return err
	}
	for i := 0; i < len(codeLengths); i++ {
		l, err := dec.decode(br)
		if err != nil {
			return err
		}
		if l < 16 {
			if addOld {
				codeLengths[i] = (codeLengths[i] + byte(l)) & 0xf
			} else {
				codeLengths[i] = byte(l)
			}
			continue
		}
		var count int
		var value byte
		switch l {
		case 16, 18:
			count, err = br.readBits(3)
			count += 3
		case 17, 19:
			count, err = br.readBits(7)
			count += 11
		default:
			return ErrCorruptData
		}
		if err != nil {
			return err
		}
		if l < 18 {
			if i == 0 {
				return ErrCorruptData
			}
			value = codeLengths[i-1]
		}
		for ; count > 0 && i < len(codeLengths); i++ {
			codeLengths[i] = value
			count--
		}
		i--
	}
	return nil
}
