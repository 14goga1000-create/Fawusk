package rar

const (
	minWindowSize    = 0x40000
	maxQueuedFilters = 8192
)

// filterFunc transforms length bytes of decoded data in place (or returns a
// new slice). offset is the total number of bytes output before this block.
type filterFunc func(buf []byte, offset int64) ([]byte, error)

type queuedFilter struct {
	length int
	offset int
	fn     filterFunc
}

// decParams carries everything a decompressor needs to (re)initialise for a
// file entry.
type decParams struct {
	src          byteSource
	ver          int
	winSize      int
	reset        bool
	arcSolid     bool
	packedSize   int64
	unpackedSize int64
}

type decompressor interface {
	init(p *decParams) error
	fill(w *decodeWnd) error
	version() int
}

// invalidDec stands in for compression variants this package does not decode.
type invalidDec struct {
	ver int
	msg string
}

func (d *invalidDec) init(p *decParams) error { return nil }
func (d *invalidDec) fill(w *decodeWnd) error {
	if d.msg != "" {
		return unsupportedErr(d.msg)
	}
	return unsupportedErr("compression variant")
}
func (d *invalidDec) version() int { return d.ver }

// decodeWnd is a sliding window over decompressed data. Decoders write
// forwards into the circular buffer; the reader consumes data sequentially
// from r to w. Filter descriptors queued by decoders are applied when the
// read position reaches them.
type decodeWnd struct {
	dec  decompressor
	win  []byte
	size int
	r, w int

	overflowLen int
	overflowOff int

	tot     int64
	out     []byte
	fbuf    []byte
	filters []queuedFilter
	err     error
}

func (d *decodeWnd) init(p *decParams) error {
	d.out = nil
	d.tot = 0
	d.err = nil
	d.overflowLen = 0
	if p.reset {
		d.filters = nil
	}
	size := p.winSize
	if size < minWindowSize {
		size = minWindowSize
	}
	if size > len(d.win) {
		nb := make([]byte, size)
		if !p.reset && len(d.win) > 0 {
			// Grow the window while retaining the recent history in linear
			// order ending at the old write position.
			n := copy(nb, d.win[d.w:])
			n += copy(nb[n:], d.win[:d.w])
			d.w = n
		} else {
			d.w = 0
		}
		d.win = nb
		d.size = size
	} else if p.reset {
		clear(d.win)
		d.w = 0
	}
	d.r = d.w
	if d.dec == nil {
		switch p.ver {
		case dec20:
			d.dec = &dec2{}
		case dec29:
			d.dec = &dec3{}
		case dec50, dec70:
			d.dec = &dec5{}
		case dec15:
			d.dec = &invalidDec{ver: dec15, msg: "RAR 1.5 compression"}
		default:
			d.dec = &invalidDec{ver: p.ver, msg: "unknown compression method"}
		}
	} else if d.dec.version() != p.ver {
		return unsupportedErr("archive mixes compression versions")
	}
	return d.dec.init(p)
}

func (d *decodeWnd) notFull() bool { return d.w < d.size }

func (d *decodeWnd) writeByte(c byte) {
	d.win[d.w] = c
	d.w++
}

// emitCopy copies length bytes from offset bytes behind the write position,
// handling overlapping runs and window wrap-around. Any part that does not fit
// before the end of the buffer is completed after the window wraps.
func (d *decodeWnd) emitCopy(length, offset int) {
	if length <= 0 || d.size <= 0 {
		return
	}
	length %= d.size
	if length == 0 {
		return
	}
	wend := d.w + length
	overflow := 0
	if wend > d.size {
		overflow = wend - d.size
		wend = d.size
	}
	src := ((d.w-offset)%d.size + d.size) % d.size
	if src == d.w {
		// Degenerate offset (a multiple of the window size): nothing sensible
		// can be copied; leave the (zero) window bytes and advance.
		d.w = wend
	} else {
		for d.w < wend {
			step := wend - d.w
			if s := d.size - src; step > s {
				step = s
			}
			if src < d.w {
				// Do not let the source cross into the destination region in
				// one copy; the loop then repeats the pattern correctly.
				if s := d.w - src; step > s {
					step = s
				}
			}
			copy(d.win[d.w:d.w+step], d.win[src:src+step])
			d.w += step
			src += step
			if src == d.size {
				src = 0
			}
		}
	}
	d.overflowLen = overflow
	d.overflowOff = offset
}

// queueFilter registers a filter that starts offset bytes before the current
// write position and spans length bytes.
func (d *decodeWnd) queueFilter(fn filterFunc, offset, length int) error {
	if len(d.filters) >= maxQueuedFilters {
		return ErrTooManyFilters
	}
	off := offset + (d.w - d.r)
	for _, f := range d.filters {
		if off < f.offset {
			return ErrInvalidFilter
		}
		off -= f.offset
	}
	off %= d.size
	if off < 0 {
		off += d.size
	}
	length %= d.size
	if length < 0 {
		length += d.size
	}
	d.filters = append(d.filters, queuedFilter{length: length, offset: off, fn: fn})
	return nil
}

// fill makes room (wrapping the window if needed) and lets the decoder produce
// more bytes.
func (d *decodeWnd) fill() error {
	if d.err != nil {
		err := d.err
		d.err = nil
		return err
	}
	if d.w == d.size {
		d.r, d.w = 0, 0
		if d.overflowLen > 0 {
			n := d.overflowLen
			d.overflowLen = 0
			d.emitCopy(n, d.overflowOff)
		}
	}
	d.err = d.dec.fill(d)
	if d.w == d.r {
		if d.err != nil {
			err := d.err
			d.err = nil
			return err
		}
		return ErrCorruptData
	}
	return nil
}

// bufBytes returns the next n bytes from the window, pulling from the decoder
// as needed.
func (d *decodeWnd) bufBytes(n int) ([]byte, error) {
	if n < 0 {
		return nil, ErrInvalidFilter
	}
	if cap(d.fbuf) < n {
		d.fbuf = make([]byte, n)
	}
	buf := d.fbuf[:n]
	got := 0
	for got < n {
		c := copy(buf[got:], d.win[d.r:d.w])
		d.r += c
		got += c
		if got == n {
			break
		}
		if err := d.fill(); err != nil {
			return nil, err
		}
	}
	return buf, nil
}

func (d *decodeWnd) processFilters() ([]byte, error) {
	for {
		f := d.filters[0]
		flen := f.length
		b, err := d.bufBytes(flen)
		if err != nil {
			return nil, err
		}
		for {
			d.filters = d.filters[1:]
			b, err = f.fn(b, d.tot)
			if err != nil {
				return nil, err
			}
			if len(d.filters) == 0 {
				d.filters = nil
				return b, nil
			}
			nf := &d.filters[0]
			if nf.offset != 0 {
				nf.offset -= flen
				return b, nil
			}
			if nf.length != len(b) {
				return nil, ErrInvalidFilter
			}
			f = *nf
			flen = len(b)
		}
	}
}

// decode prepares the next chunk of output in d.out.
func (d *decodeWnd) decode() error {
	for {
		if d.w == d.r {
			if err := d.fill(); err != nil {
				return err
			}
		}
		if len(d.filters) == 0 {
			d.out = d.win[d.r:d.w]
			d.tot += int64(len(d.out))
			d.r = d.w
			if len(d.out) > 0 {
				return nil
			}
			continue
		}
		f := &d.filters[0]
		if f.offset < 0 {
			return ErrInvalidFilter
		}
		if f.offset > 0 {
			n := d.w - d.r
			if f.offset < n {
				n = f.offset
			}
			if n > 0 {
				d.out = d.win[d.r : d.r+n]
				d.r += n
				f.offset -= n
				d.tot += int64(n)
				return nil
			}
			if err := d.fill(); err != nil {
				return err
			}
			continue
		}
		b, err := d.processFilters()
		if err != nil {
			return err
		}
		if len(b) == 0 {
			continue
		}
		d.out = b
		d.tot += int64(len(b))
		return nil
	}
}

// Read returns decompressed bytes for the current entry.
func (d *decodeWnd) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if len(d.out) == 0 {
		if err := d.decode(); err != nil {
			return 0, err
		}
	}
	n := copy(p, d.out)
	d.out = d.out[n:]
	return n, nil
}
