package rar

import (
	"bytes"
	"errors"
	"fmt"
	"io"
)

// RAR3 LZ decoder table sizes.
const (
	lz3MainSyms   = 299
	lz3OffSyms    = 60
	lz3LowSyms    = 17
	lz3LenSyms    = 28
	lz3TableSize  = lz3MainSyms + lz3OffSyms + lz3LowSyms + lz3LenSyms
	lz3MaxCode    = 0x10000
	lz3MaxFilters = 1024
)

var (
	lz3LengthBase = [28]int{0, 1, 2, 3, 4, 5, 6, 7, 8, 10, 12, 14, 16, 20,
		24, 28, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224}
	lz3LengthExtra = [28]uint8{0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 1, 1, 2, 2,
		2, 2, 3, 3, 3, 3, 4, 4, 4, 4, 5, 5, 5, 5}
	lz3OffBase = [60]int{0, 1, 2, 3, 4, 6, 8, 12, 16, 24, 32, 48, 64, 96,
		128, 192, 256, 384, 512, 768, 1024, 1536, 2048, 3072, 4096,
		6144, 8192, 12288, 16384, 24576, 32768, 49152, 65536, 98304,
		131072, 196608, 262144, 327680, 393216, 458752, 524288,
		589824, 655360, 720896, 786432, 851968, 917504, 983040,
		1048576, 1310720, 1572864, 1835008, 2097152, 2359296, 2621440,
		2883584, 3145728, 3407872, 3670016, 3932160}
	lz3OffExtra = [60]uint8{0, 0, 0, 0, 1, 1, 2, 2, 3, 3, 4, 4, 5, 5, 6,
		6, 7, 7, 8, 8, 9, 9, 10, 10, 11, 11, 12, 12, 13, 13, 14, 14,
		15, 15, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16,
		18, 18, 18, 18, 18, 18, 18, 18, 18, 18, 18, 18}
	lz3ShortBase  = [8]int{0, 4, 8, 16, 32, 64, 128, 192}
	lz3ShortExtra = [8]uint8{2, 2, 3, 4, 5, 6, 6, 6}
)

// dec3 implements the RAR 3.x-4.x decompressor (LZ block headers plus the
// filter descriptor stream). PPMd blocks are reported as unsupported.
type dec3 struct {
	br      r3bits
	codeLen [lz3TableSize]byte
	mainDec huffDecoder
	offDec  huffDecoder
	lowDec  huffDecoder
	lenDec  huffDecoder
	prevOff [4]int
	prevLen int
	lowOff  int
	lowRept int
	hdrRead bool
	isPPM   bool
	eof     bool
	fnum    int
	flen    []int
	filters []v3FilterFunc
}

func (d *dec3) version() int { return dec29 }

func (d *dec3) init(p *decParams) error {
	d.br.reset(p.src)
	d.eof = false
	if p.reset {
		d.hdrRead = false
		d.isPPM = false
		d.prevOff = [4]int{}
		d.prevLen = 0
		d.codeLen = [lz3TableSize]byte{}
		d.fnum = 0
		d.flen = nil
		d.filters = nil
	}
	return nil
}

func (d *dec3) fill(w *decodeWnd) error {
	if d.eof {
		return io.EOF
	}
	for w.notFull() {
		var err error
		if !d.hdrRead {
			if err = d.readBlockHeader(); err != nil {
				return err
			}
		}
		if d.isPPM {
			return unsupportedErr("RAR3 PPMd compression")
		}
		var fb []byte
		fb, err = d.fillLZ(w)
		if len(fb) > 0 && err == nil {
			if err = d.queueVMFilter(w, fb); err != nil {
				return err
			}
		}
		switch {
		case err == nil:
			continue
		case errors.Is(err, errEndBlock):
			d.hdrRead = false
			continue
		case err == errEndBlockFile:
			d.eof = true
			d.hdrRead = false
			return io.EOF
		case err == errEndFile:
			d.eof = true
			return io.EOF
		case err == io.EOF:
			return ErrCorruptData
		default:
			return err
		}
	}
	return nil
}

func (d *dec3) readBlockHeader() error {
	d.br.alignByte()
	n, err := d.br.readBits(1)
	if err != nil {
		if err == io.EOF {
			return ErrCorruptData
		}
		return err
	}
	d.hdrRead = true
	if n > 0 {
		d.isPPM = true
		return unsupportedErr("RAR3 PPMd compression")
	}
	d.isPPM = false
	return d.initLZ()
}

func (d *dec3) initLZ() error {
	d.lowOff = 0
	d.lowRept = 0
	n, err := d.br.readBits(1)
	if err != nil {
		if err == io.EOF {
			return ErrCorruptData
		}
		return err
	}
	cl := d.codeLen[:]
	if err := readCodeLengths(&d.br, cl, n > 0); err != nil {
		if err == io.EOF {
			return ErrCorruptData
		}
		return err
	}
	rest := cl
	if err := d.mainDec.init(rest[:lz3MainSyms]); err != nil {
		return err
	}
	rest = rest[lz3MainSyms:]
	if err := d.offDec.init(rest[:lz3OffSyms]); err != nil {
		return err
	}
	rest = rest[lz3OffSyms:]
	if err := d.lowDec.init(rest[:lz3LowSyms]); err != nil {
		return err
	}
	rest = rest[lz3LowSyms:]
	if err := d.lenDec.init(rest[:lz3LenSyms]); err != nil {
		return err
	}
	return nil
}

func (d *dec3) decodeLength(i int) error {
	off := d.prevOff[i]
	copy(d.prevOff[1:i+1], d.prevOff[:i])
	d.prevOff[0] = off
	slot, err := d.lenDec.decode(&d.br)
	if err != nil {
		return err
	}
	if slot < 0 || slot >= lz3LenSyms {
		return ErrCorruptData
	}
	d.prevLen = lz3LengthBase[slot] + 2
	if bits := lz3LengthExtra[slot]; bits > 0 {
		n, err := d.br.readBits(bits)
		if err != nil {
			return err
		}
		d.prevLen += n
	}
	return nil
}

func (d *dec3) decodeShortOffset(i int) error {
	if i < 0 || i >= len(lz3ShortBase) {
		return ErrCorruptData
	}
	copy(d.prevOff[1:], d.prevOff[:])
	off := lz3ShortBase[i] + 1
	if bits := lz3ShortExtra[i]; bits > 0 {
		n, err := d.br.readBits(bits)
		if err != nil {
			return err
		}
		off += n
	}
	d.prevOff[0] = off
	d.prevLen = 2
	return nil
}

func (d *dec3) decodeOffset(i int) error {
	if i < 0 || i >= lz3LenSyms {
		return ErrCorruptData
	}
	d.prevLen = lz3LengthBase[i] + 3
	if bits := lz3LengthExtra[i]; bits > 0 {
		n, err := d.br.readBits(bits)
		if err != nil {
			return err
		}
		d.prevLen += n
	}
	slot, err := d.offDec.decode(&d.br)
	if err != nil {
		return err
	}
	if slot < 0 || slot >= lz3OffSyms {
		return ErrCorruptData
	}
	off := lz3OffBase[slot] + 1
	bits := lz3OffExtra[slot]
	if bits >= 4 {
		if bits > 4 {
			n, err := d.br.readBits(bits - 4)
			if err != nil {
				return err
			}
			off += n << 4
		}
		if d.lowRept > 0 {
			d.lowRept--
			off += d.lowOff
		} else {
			n, err := d.lowDec.decode(&d.br)
			if err != nil {
				return err
			}
			if n == 16 {
				d.lowRept = 15
				off += d.lowOff
			} else {
				off += n
				d.lowOff = n
			}
		}
	} else if bits > 0 {
		n, err := d.br.readBits(bits)
		if err != nil {
			return err
		}
		off += n
	}
	if off >= 0x2000 {
		d.prevLen++
		if off >= 0x40000 {
			d.prevLen++
		}
	}
	copy(d.prevOff[1:], d.prevOff[:])
	d.prevOff[0] = off
	return nil
}

func (d *dec3) readFilterData() ([]byte, error) {
	flags, err := d.br.readBits(8)
	if err != nil {
		return nil, err
	}
	n := flags&7 + 1
	switch n {
	case 7:
		n, err = d.br.readBits(8)
		n += 7
		if err != nil {
			return nil, err
		}
	case 8:
		n, err = d.br.readBits(16)
		if err != nil {
			return nil, err
		}
	}
	buf := make([]byte, n+1)
	buf[0] = byte(flags)
	if _, err := io.ReadFull(&d.br, buf[1:]); err != nil {
		return nil, err
	}
	return buf, nil
}

func (d *dec3) readEndOfBlock() error {
	n, err := d.br.readBits(1)
	if err != nil {
		return err
	}
	if n > 0 {
		return errEndBlock
	}
	n, err = d.br.readBits(1)
	if err != nil {
		return err
	}
	if n > 0 {
		return errEndBlockFile
	}
	return errEndFile
}

func (d *dec3) fillLZ(w *decodeWnd) ([]byte, error) {
	for w.notFull() {
		sym, err := d.mainDec.decode(&d.br)
		if err != nil {
			return nil, err
		}
		switch {
		case sym < 256:
			w.writeByte(byte(sym))
			continue
		case sym == 258:
			w.emitCopy(d.prevLen, d.prevOff[0])
			continue
		case sym >= 271:
			err = d.decodeOffset(sym - 271)
		case sym >= 263:
			err = d.decodeShortOffset(sym - 263)
		case sym >= 259:
			err = d.decodeLength(sym - 259)
		case sym == 256:
			return nil, d.readEndOfBlock()
		default: // sym == 257: filter descriptor
			return d.readFilterData()
		}
		if err != nil {
			return nil, err
		}
		w.emitCopy(d.prevLen, d.prevOff[0])
	}
	return nil, nil
}

func readVMCode(br *r3bits) ([]byte, error) {
	n, err := br.readUint32()
	if err != nil {
		return nil, err
	}
	if n == 0 || n > lz3MaxCode {
		return nil, ErrInvalidFilter
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(br, buf); err != nil {
		return nil, ErrInvalidFilter
	}
	var x byte
	for _, c := range buf[1:] {
		x ^= c
	}
	if x != buf[0] {
		return nil, ErrInvalidFilter
	}
	return buf, nil
}

// queueVMFilter parses a RAR3 filter descriptor and queues the corresponding
// filter on the decode window.
func (d *dec3) queueVMFilter(w *decodeWnd, buf []byte) error {
	if len(buf) < 1 {
		return ErrInvalidFilter
	}
	flags := buf[0]
	var br r3bits
	br.reset(bytes.NewReader(buf[1:]))
	if flags&0x80 != 0 {
		n, err := br.readUint32()
		if err != nil {
			return ErrInvalidFilter
		}
		if n == 0 {
			d.fnum = 0
			d.flen = nil
			d.filters = nil
		} else {
			n--
			if n > lz3MaxFilters || int(n) > len(d.filters) {
				return ErrInvalidFilter
			}
			d.fnum = int(n)
		}
	}
	n, err := br.readUint32()
	if err != nil {
		return ErrInvalidFilter
	}
	offset := int(n)
	if flags&0x40 != 0 {
		offset += 258
	}
	newFilter := d.fnum == len(d.filters)
	if newFilter {
		d.filters = append(d.filters, nil)
		d.flen = append(d.flen, 0)
	}
	if flags&0x20 != 0 {
		v, err := br.readUint32()
		if err != nil {
			return ErrInvalidFilter
		}
		d.flen[d.fnum] = int(v)
	}
	length := d.flen[d.fnum]
	regs := make(map[int]uint32)
	if flags&0x10 != 0 {
		bits, err := br.readBits(7)
		if err != nil {
			return ErrInvalidFilter
		}
		for i := 0; i < 7; i++ {
			if bits&1 != 0 {
				v, err := br.readUint32()
				if err != nil {
					return ErrInvalidFilter
				}
				regs[i] = v
			}
			bits >>= 1
		}
	}
	if newFilter {
		code, err := readVMCode(&br)
		if err != nil {
			return ErrInvalidFilter
		}
		fn, err := lookupV3Filter(code)
		if err != nil {
			return err
		}
		d.filters[d.fnum] = fn
	}
	if d.fnum >= len(d.filters) || d.filters[d.fnum] == nil {
		return ErrInvalidFilter
	}
	var global []byte
	if flags&0x08 != 0 {
		v, err := br.readUint32()
		if err != nil || v > 0x2000-0x40 {
			return ErrInvalidFilter
		}
		global = make([]byte, v)
		if _, err := io.ReadFull(&br, global); err != nil {
			return ErrInvalidFilter
		}
	}
	fn := d.filters[d.fnum]
	return w.queueFilter(func(b []byte, off int64) ([]byte, error) {
		return fn(regs, global, b, off)
	}, offset, length)
}

func unsupportedErr(what string) error {
	return fmt.Errorf("%w: %s", ErrUnsupported, what)
}
