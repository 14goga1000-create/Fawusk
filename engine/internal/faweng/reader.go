package faweng

import (
	"bytes"
	"encoding/binary"
	"engine/v2/internal/checksum"
	"errors"
	"hash"
	"hash/crc32"
	"io"
)

// Reader streams raw data out of a FAWENG01 container and verifies each block
// CRC plus the footer/index and whole-stream SHA-256 when the trailer is reached.
type Reader struct {
	r         io.Reader
	blockSize int
	level     Level
	rawHash   hash.Hash
	total     uint64
	streamPos uint64
	blocks    int
	payload   []byte
	work      []byte
	models    fe1Models
	buf       []byte
	off       int
	eof       bool
	err       error
	closed    bool
}

// NewReader parses the container header.
func NewReader(r io.Reader) (*Reader, error) {
	if r == nil {
		return nil, errors.New("lawo: nil reader")
	}
	var hdr [HeaderSize]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return nil, ErrCorrupt
		}
		return nil, err
	}
	bs, lv, err := parseHeader(hdr[:])
	if err != nil {
		return nil, err
	}
	return &Reader{
		r:         r,
		blockSize: bs,
		level:     lv,
		rawHash:   checksum.NewSHA256(),
		streamPos: HeaderSize,
	}, nil
}

// Read implements io.Reader over the decoded raw stream.
func (r *Reader) Read(p []byte) (int, error) {
	if r.err != nil {
		return 0, r.err
	}
	if r.closed {
		return 0, errors.New("lawo: read after close")
	}
	if len(p) == 0 {
		return 0, nil
	}
	for {
		if r.off < len(r.buf) {
			n := copy(p, r.buf[r.off:])
			r.off += n
			return n, nil
		}
		if r.eof {
			return 0, io.EOF
		}
		if err := r.nextBlock(); err != nil {
			r.err = err
			return 0, err
		}
	}
}

func (r *Reader) nextBlock() error {
	var hdr [FrameHeaderSize]byte
	if _, err := io.ReadFull(r.r, hdr[:]); err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return ErrCorrupt
		}
		return err
	}
	rawLen := binary.LittleEndian.Uint32(hdr[0:4])
	compLen := binary.LittleEndian.Uint32(hdr[4:8])
	codec := hdr[8]
	crc := binary.LittleEndian.Uint32(hdr[9:13])
	if rawLen == 0 && compLen == 0 && codec == 0xFF && crc == 0 {
		r.streamPos += FrameHeaderSize
		return r.finishTrailer()
	}
	if !validBlockShape(rawLen, compLen, codec, r.blockSize) {
		return ErrCorrupt
	}
	if cap(r.payload) < int(compLen) {
		r.payload = make([]byte, int(compLen))
	}
	payload := r.payload[:int(compLen)]
	if _, err := io.ReadFull(r.r, payload); err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return ErrCorrupt
		}
		return err
	}
	r.streamPos += uint64(FrameHeaderSize) + uint64(compLen)
	var decoded []byte
	switch codec {
	case CodecRaw:
		if cap(r.work) < int(rawLen) {
			r.work = make([]byte, int(rawLen))
		}
		r.work = append(r.work[:0], payload...)
		if crc32.ChecksumIEEE(r.work) != crc {
			return ErrCorrupt
		}
		decoded = r.work
	case CodecFE1:
		r.models.reset()
		dec, err := decodeFE1Into(r.work[:0], int(rawLen), payload, &r.models)
		if err != nil || len(dec) != int(rawLen) || crc32.ChecksumIEEE(dec) != crc {
			return ErrCorrupt
		}
		r.work = dec
		decoded = dec
	default:
		return ErrCorrupt
	}
	r.buf = decoded
	r.off = 0
	r.total += uint64(len(decoded))
	r.blocks++
	_, _ = r.rawHash.Write(decoded)
	return nil
}

func (r *Reader) finishTrailer() error {
	trailer, err := io.ReadAll(io.LimitReader(r.r, maxTrailerBytes+1))
	if err != nil {
		return err
	}
	if len(trailer) > maxTrailerBytes || len(trailer) < FooterSize {
		return ErrCorrupt
	}
	footerBytes := trailer[len(trailer)-FooterSize:]
	f, err := parseFooter(footerBytes)
	if err != nil {
		return ErrCorrupt
	}
	if f.DataOffset != HeaderSize || f.IndexOffset != r.streamPos {
		return ErrCorrupt
	}
	if f.BlockCount != uint64(r.blocks) || f.TotalRaw != r.total {
		return ErrCorrupt
	}
	if f.BlockCount > uint64(maxIndexBytes)/IndexEntrySize {
		return ErrCorrupt
	}
	indexLen := len(trailer) - FooterSize
	if uint64(indexLen) != f.BlockCount*IndexEntrySize {
		return ErrCorrupt
	}
	index := trailer[:indexLen]
	if crc32.ChecksumIEEE(index) != f.IndexCRC {
		return ErrCorrupt
	}
	// Validate index entries are contiguous, bounded and consistent with the
	// sentinel directly before the index.
	sentinelOff := f.IndexOffset - sentinelSize
	if f.IndexOffset < uint64(HeaderSize+sentinelSize) {
		return ErrCorrupt
	}
	prevEnd := uint64(HeaderSize)
	var total uint64
	for i := uint64(0); i < f.BlockCount; i++ {
		b, err := decodeIndexEntry(index[i*IndexEntrySize:])
		if err != nil {
			return ErrCorrupt
		}
		if b.Offset != prevEnd || !validBlockShape(b.RawLen, b.CompLen, b.Codec, r.blockSize) {
			return ErrCorrupt
		}
		end := b.Offset + uint64(FrameHeaderSize) + uint64(b.CompLen)
		if end < b.Offset || end > sentinelOff {
			return ErrCorrupt
		}
		if total > ^uint64(0)-uint64(b.RawLen) {
			return ErrCorrupt
		}
		total += uint64(b.RawLen)
		prevEnd = end
	}
	if prevEnd != sentinelOff || total != f.TotalRaw {
		return ErrCorrupt
	}
	sum := r.rawHash.Sum(nil)
	if len(sum) != 32 || !bytes.Equal(sum, f.RawSHA[:]) {
		return ErrCorrupt
	}
	r.eof = true
	return nil
}

// Close releases the current block buffer. It does not close the underlying reader.
func (r *Reader) Close() error {
	r.closed = true
	r.buf = nil
	r.off = 0
	return nil
}
