package rar

import "io"

// RAR5 compressed block layout constants.
const (
	r5MainSyms    = 306
	r5LowSyms     = 16
	r5LenSyms     = 44
	r5OffSyms50   = 64
	r5OffSyms70   = 80
	r5TableSize50 = r5MainSyms + r5OffSyms50 + r5LowSyms + r5LenSyms
	r5TableSize70 = r5MainSyms + r5OffSyms70 + r5LowSyms + r5LenSyms
)

// dec5 implements the RAR 5.x LZ + Huffman decompressor.
type dec5 struct {
	br         r5bits
	ver        int
	buf        [r5TableSize70]byte
	codeLen    []byte
	offsetSyms int
	mainDec    huffDecoder
	offDec     huffDecoder
	lowDec     huffDecoder
	lenDec     huffDecoder
	prevOffset [4]int
	prevLength int
	lastBlock  bool
	emptySolid bool
}

func (d *dec5) version() int { return d.ver }

func (d *dec5) init(p *decParams) error {
	d.ver = p.ver
	d.emptySolid = p.arcSolid && p.packedSize == 0
	d.br.reset(p.src)
	d.lastBlock = false
	tableSize := r5TableSize50
	d.offsetSyms = r5OffSyms50
	if p.ver == dec70 {
		tableSize = r5TableSize70
		d.offsetSyms = r5OffSyms70
	}
	d.codeLen = d.buf[:tableSize]
	if p.reset {
		d.prevOffset = [4]int{}
		d.prevLength = 0
		clear(d.codeLen)
	}
	return nil
}

func noBlockEOF(err error) error {
	if err == io.EOF {
		return ErrCorruptData
	}
	return err
}

func (d *dec5) readBlockHeader() error {
	flags, err := d.br.ReadByte()
	if err != nil {
		return err
	}
	byteCount := int(flags>>3)&3 + 1
	hsum, err := d.br.ReadByte()
	if err != nil {
		if err == io.EOF {
			return ErrCorruptData
		}
		return err
	}
	if byteCount == 4 {
		return ErrCorruptData
	}
	blockBytes := 0
	sum := byte(0x5a) ^ flags
	for i := 0; i < byteCount; i++ {
		b, err := d.br.ReadByte()
		if err != nil {
			if err == io.EOF {
				return ErrCorruptData
			}
			return err
		}
		sum ^= b
		blockBytes |= int(b) << (8 * i)
	}
	if sum != hsum || blockBytes <= 0 || blockBytes > 1<<28 {
		return ErrCorruptData
	}
	blockBits := int(flags&7) + 1 + (blockBytes-1)*8
	d.br.setLimit(blockBits)
	d.lastBlock = flags&0x40 != 0
	if flags&0x80 != 0 {
		cl := d.codeLen
		if err := readCodeLengths(&d.br, cl, false); err != nil {
			return noBlockEOF(err)
		}
		rest := cl
		if err := d.mainDec.init(rest[:r5MainSyms]); err != nil {
			return err
		}
		rest = rest[r5MainSyms:]
		if err := d.offDec.init(rest[:d.offsetSyms]); err != nil {
			return err
		}
		rest = rest[d.offsetSyms:]
		if err := d.lowDec.init(rest[:r5LowSyms]); err != nil {
			return err
		}
		rest = rest[r5LowSyms:]
		if err := d.lenDec.init(rest[:r5LenSyms]); err != nil {
			return err
		}
	}
	return nil
}

func (d *dec5) slotToLength(slot int) (int, error) {
	if slot < 0 || slot >= 44 {
		return 0, ErrCorruptData
	}
	n := slot
	if n >= 8 {
		bits := uint8(n/4 - 1)
		n = (4 | (n & 3)) << bits
		if bits > 0 {
			extra, err := d.br.readBits(bits)
			if err != nil {
				return 0, err
			}
			n |= extra
		}
	}
	return n + 2, nil
}

func (d *dec5) decodeLength(w *decodeWnd, i int) error {
	if i < 0 || i >= len(d.prevOffset) {
		return ErrCorruptData
	}
	off := d.prevOffset[i]
	copy(d.prevOffset[1:i+1], d.prevOffset[:i])
	d.prevOffset[0] = off
	slot, err := d.lenDec.decode(&d.br)
	if err != nil {
		return err
	}
	length, err := d.slotToLength(slot)
	if err != nil {
		return err
	}
	d.prevLength = length
	w.emitCopy(length, d.prevOffset[0])
	return nil
}

func (d *dec5) decodeOffset(w *decodeWnd, slot int) error {
	if slot < 0 || slot >= r5LenSyms {
		return ErrCorruptData
	}
	length, err := d.slotToLength(slot)
	if err != nil {
		return err
	}
	offset := 1
	oslot, err := d.offDec.decode(&d.br)
	if err != nil {
		return err
	}
	if oslot < 4 {
		offset += oslot
	} else {
		bitCount := uint8(oslot/2 - 1)
		offset += (2 | (oslot & 1)) << bitCount
		if bitCount >= 4 {
			bitCount -= 4
			if bitCount > 0 {
				extra, err := d.br.readBits(bitCount)
				if err != nil {
					return err
				}
				offset += extra << 4
			}
			low, err := d.lowDec.decode(&d.br)
			if err != nil {
				return err
			}
			offset += low
		} else {
			extra, err := d.br.readBits(bitCount)
			if err != nil {
				return err
			}
			offset += extra
		}
	}
	if offset > 0x100 {
		length++
		if offset > 0x2000 {
			length++
			if offset > 0x40000 {
				length++
			}
		}
	}
	copy(d.prevOffset[1:], d.prevOffset[:])
	d.prevOffset[0] = offset
	d.prevLength = length
	w.emitCopy(length, offset)
	return nil
}

func (d *dec5) readFilterData() (int, error) {
	n, err := d.br.readBits(2)
	if err != nil {
		return 0, err
	}
	n++
	data := 0
	for i := 0; i < n; i++ {
		b, err := d.br.readBits(8)
		if err != nil {
			return 0, err
		}
		data |= b << (8 * i)
	}
	return data, nil
}

func (d *dec5) readFilter(w *decodeWnd) error {
	offset, err := d.readFilterData()
	if err != nil {
		return err
	}
	length, err := d.readFilterData()
	if err != nil {
		return err
	}
	ftype, err := d.br.readBits(3)
	if err != nil {
		return err
	}
	var fn filterFunc
	switch ftype {
	case 0:
		n, err := d.br.readBits(5)
		if err != nil {
			return err
		}
		channels := n + 1
		fn = func(b []byte, _ int64) ([]byte, error) {
			return filterDelta(channels, b)
		}
	case 1:
		fn = func(b []byte, off int64) ([]byte, error) {
			return filterE8(0xe8, true, b, off)
		}
	case 2:
		fn = func(b []byte, off int64) ([]byte, error) {
			return filterE8(0xe9, true, b, off)
		}
	case 3:
		fn = func(b []byte, off int64) ([]byte, error) {
			return filterARM(b, off)
		}
	default:
		return unsupportedErr("RAR5 filter type")
	}
	return w.queueFilter(fn, offset, length)
}

func (d *dec5) fill(w *decodeWnd) error {
	for w.notFull() {
		sym, err := d.mainDec.decode(&d.br)
		if err == nil {
			switch {
			case sym < 256:
				w.writeByte(byte(sym))
				continue
			case sym >= 262:
				err = d.decodeOffset(w, sym-262)
			case sym >= 258:
				err = d.decodeLength(w, sym-258)
			case sym == 257:
				w.emitCopy(d.prevLength, d.prevOffset[0])
				continue
			default: // sym == 256: filter descriptor
				err = d.readFilter(w)
			}
		} else if err == io.EOF {
			if d.lastBlock {
				return io.EOF
			}
			err = d.readBlockHeader()
			if err == nil {
				continue
			}
		}
		if err != nil {
			if err == io.EOF {
				if d.emptySolid {
					return io.EOF
				}
				return ErrCorruptData
			}
			return err
		}
	}
	return nil
}
