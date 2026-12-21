package rar

import "io"

// RAR 2.x decoder sizes.
const (
	lz2MainSyms    = 298
	lz2OffSyms     = 48
	lz2LenSyms     = 28
	lz2TableSize   = lz2MainSyms + lz2OffSyms + lz2LenSyms
	audio2Syms     = 257
	audio2MaxChans = 4
)

type dec2 struct {
	br      r3bits
	size    int64 // unpacked bytes left
	hdrRead bool
	isAudio bool
	codeLen [audio2Syms * audio2MaxChans]byte
	lz      lz2State
	audio   audio2State
}

func (d *dec2) version() int { return dec20 }

func (d *dec2) init(p *decParams) error {
	if p.unpackedSize < 0 {
		return unsupportedErr("RAR2 entry with unknown unpacked size")
	}
	d.br.reset(p.src)
	d.size = p.unpackedSize
	if p.reset {
		d.hdrRead = false
		d.isAudio = false
		d.audio.reset()
		clear(d.codeLen[:])
	}
	return nil
}

// readCodeLengthTable20 reads the delta-coded Huffman length table used by
// RAR 1.5-2.x stream blocks.
func readCodeLengthTable20(br *r3bits, table []byte) error {
	var bitlen [19]byte
	for i := range bitlen {
		n, err := br.readBits(4)
		if err != nil {
			return err
		}
		bitlen[i] = byte(n)
	}
	var bl huffDecoder
	if err := bl.init(bitlen[:]); err != nil {
		return err
	}
	for i := 0; i < len(table); {
		l, err := bl.decode(br)
		if err != nil {
			return err
		}
		if l < 16 {
			table[i] = (table[i] + byte(l)) & 0xf
			i++
			continue
		}
		if l == 16 {
			if i == 0 {
				return ErrCorruptData
			}
			n, err := br.readBits(2)
			if err != nil {
				return err
			}
			n += 3
			if n > len(table)-i {
				n = len(table) - i
			}
			v := table[i-1]
			for k := 0; k < n; k++ {
				table[i] = v
				i++
			}
			continue
		}
		var n int
		if l == 17 {
			n, err = br.readBits(3)
			if err != nil {
				return err
			}
			n += 3
		} else {
			n, err = br.readBits(7)
			if err != nil {
				return err
			}
			n += 11
		}
		if n > len(table)-i {
			n = len(table) - i
		}
		clear(table[i : i+n])
		i += n
	}
	return nil
}

func (d *dec2) readBlockHeader() error {
	n, err := d.br.readBits(1)
	if err != nil {
		return err
	}
	d.isAudio = n > 0
	n, err = d.br.readBits(1)
	if err != nil {
		return err
	}
	if n == 0 {
		clear(d.codeLen[:])
	}
	if d.isAudio {
		err = d.audio.init(&d.br, d.codeLen[:])
	} else {
		err = d.lz.init(&d.br, d.codeLen[:])
	}
	d.hdrRead = true
	if err == io.EOF {
		return ErrCorruptData
	}
	return err
}

func (d *dec2) fill(w *decodeWnd) error {
	for d.size > 0 && w.notFull() {
		if !d.hdrRead {
			if err := d.readBlockHeader(); err != nil {
				return err
			}
		}
		var n int64
		var err error
		if d.isAudio {
			n, err = d.audio.fill(w, d.size, &d.br)
		} else {
			n, err = d.lz.fill(w, d.size, &d.br)
		}
		d.size -= n
		switch err {
		case nil:
			continue
		case errEndBlock:
			d.hdrRead = false
			continue
		case io.EOF:
			return ErrCorruptData
		default:
			return err
		}
	}
	if d.size == 0 {
		return io.EOF
	}
	return nil
}

type lz2State struct {
	length  int
	offset  [4]int
	mainDec huffDecoder
	offDec  huffDecoder
	lenDec  huffDecoder
}

func (d *lz2State) init(br *r3bits, table []byte) error {
	t := table[:lz2TableSize]
	if err := readCodeLengthTable20(br, t); err != nil {
		return err
	}
	if err := d.mainDec.init(t[:lz2MainSyms]); err != nil {
		return err
	}
	t = t[lz2MainSyms:]
	if err := d.offDec.init(t[:lz2OffSyms]); err != nil {
		return err
	}
	t = t[lz2OffSyms:]
	return d.lenDec.init(t[:lz2LenSyms])
}

func (d *lz2State) decodeOffset(br *r3bits, i int) error {
	if i < 0 || i >= lz3LenSyms {
		return ErrCorruptData
	}
	d.length = lz3LengthBase[i] + 3
	if bits := lz3LengthExtra[i]; bits > 0 {
		n, err := br.readBits(bits)
		if err != nil {
			return err
		}
		d.length += n
	}
	slot, err := d.offDec.decode(br)
	if err != nil {
		return err
	}
	if slot < 0 || slot >= lz2OffSyms {
		return ErrCorruptData
	}
	offset := lz3OffBase[slot] + 1
	if bits := lz3OffExtra[slot]; bits > 0 {
		n, err := br.readBits(bits)
		if err != nil {
			return err
		}
		offset += n
	}
	if offset >= 0x2000 {
		d.length++
		if offset >= 0x40000 {
			d.length++
		}
	}
	copy(d.offset[1:], d.offset[:])
	d.offset[0] = offset
	return nil
}

func (d *lz2State) decodeLength(br *r3bits, i int) error {
	if i < 0 || i >= len(d.offset) {
		return ErrCorruptData
	}
	offset := d.offset[i]
	copy(d.offset[1:], d.offset[:])
	d.offset[0] = offset
	slot, err := d.lenDec.decode(br)
	if err != nil {
		return err
	}
	if slot < 0 || slot >= lz2LenSyms {
		return ErrCorruptData
	}
	d.length = lz3LengthBase[slot] + 2
	if bits := lz3LengthExtra[slot]; bits > 0 {
		n, err := br.readBits(bits)
		if err != nil {
			return err
		}
		d.length += n
	}
	if offset >= 0x101 {
		d.length++
		if offset >= 0x2000 {
			d.length++
			if offset >= 0x40000 {
				d.length++
			}
		}
	}
	return nil
}

func (d *lz2State) decodeShortOffset(br *r3bits, i int) error {
	if i < 0 || i >= len(lz3ShortBase) {
		return ErrCorruptData
	}
	copy(d.offset[1:], d.offset[:])
	offset := lz3ShortBase[i] + 1
	if bits := lz3ShortExtra[i]; bits > 0 {
		n, err := br.readBits(bits)
		if err != nil {
			return err
		}
		offset += n
	}
	d.offset[0] = offset
	d.length = 2
	return nil
}

func (d *lz2State) fill(w *decodeWnd, size int64, br *r3bits) (int64, error) {
	var n int64
	for n < size && w.notFull() {
		sym, err := d.mainDec.decode(br)
		if err != nil {
			return n, err
		}
		switch {
		case sym < 256:
			w.writeByte(byte(sym))
			n++
			continue
		case sym > 269:
			err = d.decodeOffset(br, sym-270)
		case sym == 269:
			return n, errEndBlock
		case sym == 256:
			copy(d.offset[1:], d.offset[:])
		case sym < 261:
			err = d.decodeLength(br, sym-257)
		default:
			err = d.decodeShortOffset(br, sym-261)
		}
		if err != nil {
			return n, err
		}
		w.emitCopy(d.length, d.offset[0])
		n += int64(d.length)
	}
	return n, nil
}

type audio2Var struct {
	k         [5]int
	d         [4]int
	lastDelta int
	dif       [11]int
	byteCount int
	lastChar  int
}

type audio2State struct {
	chans     int
	curChan   int
	chanDelta int
	decoders  [audio2MaxChans]huffDecoder
	vars      [audio2MaxChans]audio2Var
}

func (d *audio2State) reset() {
	d.chans = 1
	d.curChan = 0
	d.chanDelta = 0
	for i := range d.vars {
		d.vars[i] = audio2Var{}
	}
}

func (d *audio2State) init(br *r3bits, table []byte) error {
	n, err := br.readBits(2)
	if err != nil {
		return err
	}
	d.chans = n + 1
	if d.chans > audio2MaxChans {
		d.chans = audio2MaxChans
	}
	if d.curChan >= d.chans {
		d.curChan = 0
	}
	t := table[:audio2Syms*d.chans]
	if err := readCodeLengthTable20(br, t); err != nil {
		return err
	}
	for i := 0; i < d.chans; i++ {
		if err := d.decoders[i].init(t[:audio2Syms]); err != nil {
			return err
		}
		t = t[audio2Syms:]
	}
	return nil
}

func (d *audio2State) decode(delta int) byte {
	v := &d.vars[d.curChan]
	v.byteCount++
	v.d[3] = v.d[2]
	v.d[2] = v.d[1]
	v.d[1] = v.lastDelta - v.d[0]
	v.d[0] = v.lastDelta
	pch := 8*v.lastChar + v.k[0]*v.d[0] + v.k[1]*v.d[1] + v.k[2]*v.d[2] + v.k[3]*v.d[3] + v.k[4]*d.chanDelta
	pch = (pch >> 3) & 0xFF
	ch := pch - delta
	delta = int(int8(delta)) << 3

	v.dif[0] += absInt(delta)
	v.dif[1] += absInt(delta - v.d[0])
	v.dif[2] += absInt(delta + v.d[0])
	v.dif[3] += absInt(delta - v.d[1])
	v.dif[4] += absInt(delta + v.d[1])
	v.dif[5] += absInt(delta - v.d[2])
	v.dif[6] += absInt(delta + v.d[2])
	v.dif[7] += absInt(delta - v.d[3])
	v.dif[8] += absInt(delta + v.d[3])
	v.dif[9] += absInt(delta - d.chanDelta)
	v.dif[10] += absInt(delta + d.chanDelta)

	d.chanDelta = int(int8(ch - v.lastChar))
	v.lastDelta = d.chanDelta
	v.lastChar = ch

	if v.byteCount&0x1F != 0 {
		return byte(ch)
	}
	var numMin int
	minDif := v.dif[0]
	v.dif[0] = 0
	for i := 1; i < len(v.dif); i++ {
		if v.dif[i] < minDif {
			minDif = v.dif[i]
			numMin = i
		}
		v.dif[i] = 0
	}
	if numMin > 0 {
		numMin--
		i := numMin / 2
		if numMin%2 == 0 {
			if v.k[i] >= -16 {
				v.k[i]--
			}
		} else if v.k[i] < 16 {
			v.k[i]++
		}
	}
	return byte(ch)
}

func (d *audio2State) fill(w *decodeWnd, size int64, br *r3bits) (int64, error) {
	var n int64
	for n < size && w.notFull() {
		sym, err := d.decoders[d.curChan].decode(br)
		if err != nil {
			return n, err
		}
		if sym == 256 {
			return n, errEndBlock
		}
		w.writeByte(d.decode(sym))
		n++
		d.curChan++
		if d.curChan >= d.chans {
			d.curChan = 0
		}
	}
	return n, nil
}
