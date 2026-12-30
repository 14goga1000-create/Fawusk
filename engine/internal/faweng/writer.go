package faweng

import (
	"engine/v2/internal/checksum"
	"errors"
	"hash"
	"hash/crc32"
	"io"
	"sync"
)

func writeAll(w io.Writer, p []byte) error {
	n, err := w.Write(p)
	if err != nil {
		return err
	}
	if n != len(p) {
		return io.ErrShortWrite
	}
	return nil
}

type encodeJob struct {
	raw  []byte
	done chan encodeResult
}

type encodeResult struct {
	rawLen  uint32
	compLen uint32
	payload []byte
	rawBuf  []byte
	codec   uint8
	crc     uint32
}

// Writer is a streaming, deterministic encoder for the FAWENG01 container.
// Blocks are compressed concurrently by Options.Workers but emitted in input
// order; each block is independently decodable and checksummed.
type Writer struct {
	w         io.Writer
	opts      Options
	blockSize int
	workers   int
	level     Level

	jobs    chan encodeJob
	wg      sync.WaitGroup
	pending []chan encodeResult
	freeBuf chan []byte

	raw     []byte
	rawHash hash.Hash
	total   uint64
	pos     uint64
	index   []BlockInfo
	err     error
	closed  bool
	stopped bool
}

// NewWriter writes the container header and starts the block workers.
func NewWriter(w io.Writer, opts Options) (*Writer, error) {
	if w == nil {
		return nil, errors.New("lawo: nil writer")
	}
	o, err := opts.normalized()
	if err != nil {
		return nil, err
	}
	wr := &Writer{
		w:         w,
		opts:      o,
		blockSize: o.BlockSize,
		workers:   o.Workers,
		level:     o.Level,
		jobs:      make(chan encodeJob),
		freeBuf:   make(chan []byte, o.Workers+2),
		rawHash:   checksum.NewSHA256(),
	}
	hdr := encodeHeader(wr.blockSize, wr.level)
	if err := writeAll(w, hdr[:]); err != nil {
		return nil, err
	}
	wr.pos = HeaderSize
	for i := 0; i < wr.workers; i++ {
		wr.wg.Add(1)
		go func() {
			defer wr.wg.Done()
			for job := range wr.jobs {
				raw := job.raw
				crc := crc32.ChecksumIEEE(raw)
				payload := raw
				codec := CodecRaw
				if !looksIncompressible(raw) {
					if comp := EncodeBlock(raw, wr.level); len(comp) < len(raw) {
						payload = comp
						codec = CodecFE1
					}
				}
				job.done <- encodeResult{
					rawLen:  uint32(len(raw)),
					compLen: uint32(len(payload)),
					payload: payload,
					rawBuf:  raw,
					codec:   codec,
					crc:     crc,
				}
			}
		}()
	}
	return wr, nil
}

// Write buffers input into independent blocks and encodes them concurrently.
func (w *Writer) Write(p []byte) (int, error) {
	if w.err != nil {
		return 0, w.err
	}
	if w.closed {
		return 0, errors.New("lawo: write after close")
	}
	written := 0
	for len(p) > 0 {
		if w.raw == nil {
			select {
			case b := <-w.freeBuf:
				w.raw = b[:0]
			default:
				w.raw = make([]byte, 0, w.blockSize)
			}
		}
		space := w.blockSize - len(w.raw)
		n := len(p)
		if n > space {
			n = space
		}
		w.raw = append(w.raw, p[:n]...)
		_, _ = w.rawHash.Write(p[:n])
		w.total += uint64(n)
		written += n
		p = p[n:]
		if len(w.raw) == w.blockSize {
			raw := w.raw
			w.raw = nil
			if err := w.submit(raw); err != nil {
				w.err = err
				return written, err
			}
		}
	}
	return written, nil
}

func (w *Writer) submit(raw []byte) error {
	if len(w.pending) >= w.workers {
		if err := w.emitOne(); err != nil {
			return err
		}
	}
	done := make(chan encodeResult, 1)
	w.pending = append(w.pending, done)
	w.jobs <- encodeJob{raw: raw, done: done}
	return nil
}

func (w *Writer) emitOne() error {
	done := w.pending[0]
	w.pending = w.pending[1:]
	res := <-done
	off := w.pos
	var hdr [FrameHeaderSize]byte
	encodeFrameHeader(hdr[:], res.rawLen, res.compLen, res.codec, res.crc)
	if err := writeAll(w.w, hdr[:]); err != nil {
		return err
	}
	if len(res.payload) > 0 {
		if err := writeAll(w.w, res.payload); err != nil {
			return err
		}
	}
	if cap(res.rawBuf) >= w.blockSize {
		select {
		case w.freeBuf <- res.rawBuf[:0]:
		default:
		}
	}
	w.index = append(w.index, BlockInfo{
		Offset:  off,
		RawLen:  res.rawLen,
		CompLen: res.compLen,
		CRC32:   res.crc,
		Codec:   res.codec,
	})
	w.pos += uint64(FrameHeaderSize) + uint64(res.compLen)
	return nil
}

func (w *Writer) stopWorkers() {
	if w.stopped {
		return
	}
	w.stopped = true
	if w.jobs != nil {
		close(w.jobs)
		w.wg.Wait()
	}
}

// Abort stops workers without finishing the container (used on source errors).
func (w *Writer) Abort() error {
	if !w.closed {
		w.closed = true
	}
	w.stopWorkers()
	return nil
}

// Close flushes the final partial block, appends the sentinel, index and
// footer (including whole-stream SHA-256) and stops the workers.
func (w *Writer) Close() error {
	if w.closed {
		return w.err
	}
	w.closed = true
	if w.err == nil && len(w.raw) > 0 {
		raw := w.raw
		w.raw = nil
		if err := w.submit(raw); err != nil {
			w.err = err
		}
	}
	if w.err == nil {
		for len(w.pending) > 0 {
			if err := w.emitOne(); err != nil {
				w.err = err
				break
			}
		}
	}
	if w.err == nil {
		var sent [sentinelSize]byte
		sent[8] = 0xFF
		if err := writeAll(w.w, sent[:]); err != nil {
			w.err = err
		} else {
			w.pos += sentinelSize
		}
	}
	if w.err == nil {
		indexOffset := w.pos
		index := make([]byte, len(w.index)*IndexEntrySize)
		for i, b := range w.index {
			encodeIndexEntry(index[i*IndexEntrySize:], b)
		}
		if len(index) > 0 {
			if err := writeAll(w.w, index); err != nil {
				w.err = err
			}
		}
		if w.err == nil {
			var sum [32]byte
			copy(sum[:], w.rawHash.Sum(nil))
			f := encodeFooter(footerInfo{
				DataOffset:  HeaderSize,
				IndexOffset: indexOffset,
				BlockCount:  uint64(len(w.index)),
				TotalRaw:    w.total,
				RawSHA:      sum,
			}, index)
			if err := writeAll(w.w, f[:]); err != nil {
				w.err = err
			} else {
				w.pos += FooterSize
			}
		}
	}
	w.stopWorkers()
	return w.err
}

// Stats returns the number of raw bytes written and blocks produced so far.
func (w *Writer) Stats() (totalRaw uint64, blocks int) {
	return w.total, len(w.index)
}
