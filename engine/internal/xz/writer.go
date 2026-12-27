package xz

import (
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"

	"engine/v2/internal/lzma"
)

// CRC64 (ECMA-182, reflected) as used by the .xz format: polynomial
// 0xC96C5795D7870F42, initial value and final XOR 0xFFFFFFFFFFFFFFFF.
var crc64Table = func() [256]uint64 {
	var t [256]uint64
	const poly = uint64(0xC96C5795D7870F42)
	for i := 0; i < 256; i++ {
		c := uint64(i)
		for j := 0; j < 8; j++ {
			if c&1 != 0 {
				c = c>>1 ^ poly
			} else {
				c >>= 1
			}
		}
		t[i] = c
	}
	return t
}()

func crc64Update(crc uint64, p []byte) uint64 {
	crc = ^crc
	for _, b := range p {
		crc = crc64Table[byte(crc)^b] ^ (crc >> 8)
	}
	return ^crc
}

func crc64Checksum(p []byte) uint64 {
	return crc64Update(0, p)
}

const xzChunkMax = 65536 // maximum uncompressed LZMA2 chunk size

// blockHeaderBytes is a constant 12-byte Block Header describing a single
// LZMA2 filter with 64 KiB dictionary and no size fields.
// Layout: size byte (0x02 => 12 bytes), flags (0x00), filter id 0x21,
// properties size (0x01), LZMA2 dict property (0x08), padding, CRC32.
var blockHeaderBytes = func() []byte {
	h := []byte{0x02, 0x00, 0x21, 0x01, 0x08, 0x00, 0x00, 0x00}
	var crc [4]byte
	binary.LittleEndian.PutUint32(crc[:], crc32.ChecksumIEEE(h))
	return append(h, crc[:]...)
}()

// streamHeaderBytes: magic, Stream Flags 0x00 0x04 (CRC64), CRC32(flags).
var streamHeaderBytes = func() []byte {
	h := []byte{0xFD, '7', 'z', 'X', 'Z', 0x00, 0x00, 0x04}
	var crc [4]byte
	binary.LittleEndian.PutUint32(crc[:], crc32.ChecksumIEEE(h[6:8]))
	return append(h, crc[:]...)
}()

func appendVarint(dst []byte, v uint64) []byte {
	for v >= 0x80 {
		dst = append(dst, byte(v)|0x80)
		v >>= 7
	}
	return append(dst, byte(v))
}

// Writer emits a compliant single-stream .xz file using uncompressed LZMA2
// chunks (no compression). By default all data is placed in a single block;
// multiple blocks are also supported internally (used by tests).
type Writer struct {
	w   io.Writer
	err error

	headerWritten bool
	closed        bool
	blockSize     int // 0 = one block until Close; >0 = split blocks at this size

	blockActive bool
	buf         []byte
	chunkCount  int
	compWritten uint64
	uncompWrite uint64
	crc64       uint64
	records     []blockRecord
}

// NewWriter returns a writer that produces a valid .xz stream on w. The
// stream header is written on the first Write or on Close.
func NewWriter(w io.Writer) (io.WriteCloser, error) {
	if w == nil {
		return nil, errors.New("xz: nil writer")
	}
	return &Writer{w: w, buf: make([]byte, 0, xzChunkMax)}, nil
}

func (w *Writer) writeAll(p []byte) error {
	if w.err != nil {
		return w.err
	}
	for len(p) > 0 {
		n, err := w.w.Write(p)
		if n > 0 {
			p = p[n:]
		}
		if err != nil {
			w.err = err
			return err
		}
		if n == 0 {
			w.err = io.ErrShortWrite
			return w.err
		}
	}
	return nil
}

func (w *Writer) ensureHeader() error {
	if w.headerWritten {
		return nil
	}
	if err := w.writeAll(streamHeaderBytes); err != nil {
		return err
	}
	w.headerWritten = true
	return nil
}

func (w *Writer) startBlock() error {
	if err := w.writeAll(blockHeaderBytes); err != nil {
		return err
	}
	w.blockActive = true
	w.buf = w.buf[:0]
	w.chunkCount = 0
	w.compWritten = 0
	w.uncompWrite = 0
	w.crc64 = 0
	return nil
}

// flushChunk emits the buffered bytes (1..xzChunkMax) as one LZMA2
// uncompressed chunk. The first chunk of a block uses control byte 0x01
// (dictionary reset), subsequent chunks use 0x02 (no reset).
func (w *Writer) flushChunk() error {
	n := len(w.buf)
	if n == 0 {
		return nil
	}
	if payload, props := lzma.CompressLZMA2Chunk(w.buf, xzChunkMax); payload != nil && len(payload) <= xzChunkMax && props != 0 {
		u, c := uint32(n-1), uint32(len(payload)-1)
		var hdr [6]byte
		hdr[0] = 0xE0 | byte(u>>16)
		hdr[1], hdr[2] = byte(u>>8), byte(u)
		hdr[3], hdr[4], hdr[5] = byte(c>>8), byte(c), props
		if err := w.writeAll(hdr[:]); err != nil {
			return err
		}
		if err := w.writeAll(payload); err != nil {
			return err
		}
		w.compWritten += uint64(6 + len(payload))
	} else {
		ctl := byte(0x02)
		if w.chunkCount == 0 {
			ctl = 0x01
		}
		hdr := [3]byte{ctl, byte((n - 1) >> 8), byte(n - 1)}
		if err := w.writeAll(hdr[:]); err != nil {
			return err
		}
		if err := w.writeAll(w.buf); err != nil {
			return err
		}
		w.compWritten += uint64(3 + n)
	}
	w.crc64 = crc64Update(w.crc64, w.buf)
	w.uncompWrite += uint64(n)
	w.chunkCount++
	w.buf = w.buf[:0]
	return nil
}

func (w *Writer) finishBlock() error {
	if !w.blockActive {
		if err := w.startBlock(); err != nil {
			return err
		}
	}
	if err := w.flushChunk(); err != nil {
		return err
	}
	// LZMA2 end marker.
	if err := w.writeAll([]byte{0x00}); err != nil {
		return err
	}
	w.compWritten++

	// Block padding: zeros to a multiple of four bytes.
	pad := (4 - int(w.compWritten%4)) % 4
	if pad > 0 {
		if err := w.writeAll(make([]byte, pad)); err != nil {
			return err
		}
	}
	// CRC64 check of the uncompressed block data, little-endian.
	var chk [8]byte
	binary.LittleEndian.PutUint64(chk[:], w.crc64)
	if err := w.writeAll(chk[:]); err != nil {
		return err
	}
	unpadded := uint64(len(blockHeaderBytes)) + w.compWritten + 8
	w.records = append(w.records, blockRecord{unpadded: unpadded, uncompressed: w.uncompWrite})
	w.blockActive = false
	w.buf = w.buf[:0]
	return nil
}

// Write buffers p and encodes it as uncompressed LZMA2 chunks.
func (w *Writer) Write(p []byte) (int, error) {
	if w.err != nil {
		return 0, w.err
	}
	if w.closed {
		return 0, errors.New("xz: write after Close")
	}
	if err := w.ensureHeader(); err != nil {
		return 0, err
	}
	total := 0
	for len(p) > 0 {
		if !w.blockActive {
			if err := w.startBlock(); err != nil {
				return total, err
			}
		}
		space := xzChunkMax - len(w.buf)
		if w.blockSize > 0 {
			rem := w.blockSize - int(w.uncompWrite) - len(w.buf)
			if rem < space {
				space = rem
			}
		}
		n := len(p)
		if n > space {
			n = space
		}
		w.buf = append(w.buf, p[:n]...)
		p = p[n:]
		total += n
		boundary := len(w.buf) == xzChunkMax
		if w.blockSize > 0 && w.uncompWrite+uint64(len(w.buf)) >= uint64(w.blockSize) {
			boundary = true
		}
		if boundary {
			if err := w.flushChunk(); err != nil {
				return total, err
			}
		}
		if w.blockSize > 0 && w.uncompWrite >= uint64(w.blockSize) {
			if err := w.finishBlock(); err != nil {
				return total, err
			}
		}
	}
	return total, nil
}

// Close finishes the current block, writes the Index and Stream Footer and
// marks the stream complete. It does not close the underlying writer.
func (w *Writer) Close() error {
	if w.closed {
		return w.err
	}
	if w.err != nil {
		w.closed = true
		return w.err
	}
	w.closed = true
	if err := w.ensureHeader(); err != nil {
		return err
	}
	if w.blockActive || len(w.records) == 0 {
		if err := w.finishBlock(); err != nil {
			return err
		}
	}

	// Index: indicator, record count, records, padding, CRC32.
	index := make([]byte, 0, 16+len(w.records)*16)
	index = append(index, 0x00)
	index = appendVarint(index, uint64(len(w.records)))
	for _, r := range w.records {
		index = appendVarint(index, r.unpadded)
		index = appendVarint(index, r.uncompressed)
	}
	for len(index)%4 != 0 {
		index = append(index, 0x00)
	}
	var crc [4]byte
	binary.LittleEndian.PutUint32(crc[:], crc32.ChecksumIEEE(index))
	index = append(index, crc[:]...)
	if err := w.writeAll(index); err != nil {
		return err
	}

	// Stream Footer: CRC32, Backward Size, Stream Flags, "YZ".
	var footer [12]byte
	backward := uint32(len(index)/4 - 1)
	binary.LittleEndian.PutUint32(footer[4:8], backward)
	footer[8] = 0x00
	footer[9] = 0x04 // CRC64, matching the stream header
	footer[10] = 'Y'
	footer[11] = 'Z'
	binary.LittleEndian.PutUint32(footer[0:4], crc32.ChecksumIEEE(footer[4:10]))
	return w.writeAll(footer[:])
}
