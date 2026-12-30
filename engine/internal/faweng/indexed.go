package faweng

import (
	"bytes"
	"context"
	"encoding/binary"
	"engine/v2/internal/checksum"
	"errors"
	"hash/crc32"
	"io"
	"runtime"
	"sync"
)

// ErrOutOfRange reports a block index or raw byte range outside the archive.
var ErrOutOfRange = errors.New("lawo: range out of bounds")

// Indexed provides random-access reads over a FAWENG01 container through
// io.ReaderAt (e.g. *os.File or bytes.Reader).
type Indexed struct {
	ra          io.ReaderAt
	size        int64
	blockSize   int
	level       Level
	index       []BlockInfo
	totalRaw    uint64
	rawSHA      [32]byte
	indexOffset uint64
}

func readAtFull(ra io.ReaderAt, p []byte, off int64) error {
	if off < 0 {
		return ErrCorrupt
	}
	n, err := ra.ReadAt(p, off)
	if n == len(p) && (err == nil || errors.Is(err, io.EOF)) {
		return nil
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return ErrCorrupt
	}
	if err != nil {
		return err
	}
	return ErrCorrupt
}

// OpenIndexed validates header, footer, index, sentinel and contiguous block
// layout, then returns an indexed reader. One block is decoded per ReadBlock.
func OpenIndexed(ra io.ReaderAt, size int64) (*Indexed, error) {
	return openIndexedContext(context.Background(), ra, size)
}

// OpenIndexedContext is the context-aware form of OpenIndexed. Cancellation is
// checked before and between validation phases and periodically while parsing
// a large block index; existing callers can keep using OpenIndexed unchanged.
func OpenIndexedContext(ctx context.Context, ra io.ReaderAt, size int64) (*Indexed, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	return openIndexedContext(ctx, ra, size)
}

func openIndexedContext(ctx context.Context, ra io.ReaderAt, size int64) (*Indexed, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if ra == nil || size < int64(HeaderSize+sentinelSize+FooterSize) {
		return nil, ErrCorrupt
	}
	var hdr [HeaderSize]byte
	if err := readAtFull(ra, hdr[:], 0); err != nil {
		return nil, err
	}
	bs, lv, err := parseHeader(hdr[:])
	if err != nil {
		return nil, err
	}
	var fbuf [FooterSize]byte
	if err := readAtFull(ra, fbuf[:], size-int64(FooterSize)); err != nil {
		return nil, err
	}
	f, err := parseFooter(fbuf[:])
	if err != nil {
		return nil, ErrCorrupt
	}
	if f.DataOffset != HeaderSize || f.IndexOffset < uint64(HeaderSize+sentinelSize) {
		return nil, ErrCorrupt
	}
	if f.BlockCount > uint64(maxIndexBytes)/IndexEntrySize {
		return nil, ErrCorrupt
	}
	indexBytes := f.BlockCount * IndexEntrySize
	fsize := uint64(size)
	if f.IndexOffset > fsize || fsize-f.IndexOffset != indexBytes+FooterSize {
		return nil, ErrCorrupt
	}
	index := make([]byte, indexBytes)
	if indexBytes > 0 {
		if err := readAtFull(ra, index, int64(f.IndexOffset)); err != nil {
			return nil, err
		}
	}
	if crc32.ChecksumIEEE(index) != f.IndexCRC {
		return nil, ErrCorrupt
	}
	sentinelOff := f.IndexOffset - sentinelSize
	var sent [sentinelSize]byte
	if err := readAtFull(ra, sent[:], int64(sentinelOff)); err != nil {
		return nil, err
	}
	if !(sent[0] == 0 && sent[1] == 0 && sent[2] == 0 && sent[3] == 0 &&
		sent[4] == 0 && sent[5] == 0 && sent[6] == 0 && sent[7] == 0 && sent[8] == 0xFF &&
		sent[9] == 0 && sent[10] == 0 && sent[11] == 0 && sent[12] == 0) {
		return nil, ErrCorrupt
	}
	blocks := make([]BlockInfo, f.BlockCount)
	prevEnd := uint64(HeaderSize)
	var total uint64
	for i := uint64(0); i < f.BlockCount; i++ {
		if i&4095 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		b, err := decodeIndexEntry(index[i*IndexEntrySize:])
		if err != nil {
			return nil, ErrCorrupt
		}
		if b.Offset != prevEnd || !validBlockShape(b.RawLen, b.CompLen, b.Codec, bs) {
			return nil, ErrCorrupt
		}
		end := b.Offset + uint64(FrameHeaderSize) + uint64(b.CompLen)
		if end < b.Offset || end > sentinelOff {
			return nil, ErrCorrupt
		}
		if total > ^uint64(0)-uint64(b.RawLen) {
			return nil, ErrCorrupt
		}
		total += uint64(b.RawLen)
		prevEnd = end
		blocks[i] = b
	}
	if prevEnd != sentinelOff || total != f.TotalRaw {
		return nil, ErrCorrupt
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return &Indexed{
		ra:          ra,
		size:        size,
		blockSize:   bs,
		level:       lv,
		index:       blocks,
		totalRaw:    f.TotalRaw,
		rawSHA:      f.RawSHA,
		indexOffset: f.IndexOffset,
	}, nil
}

// Blocks returns a copy of the block index.
func (x *Indexed) Blocks() []BlockInfo {
	out := make([]BlockInfo, len(x.index))
	copy(out, x.index)
	return out
}
func (x *Indexed) BlockCount() int     { return len(x.index) }
func (x *Indexed) TotalRaw() uint64    { return x.totalRaw }
func (x *Indexed) BlockSize() int      { return x.blockSize }
func (x *Indexed) Level() Level        { return x.level }
func (x *Indexed) Size() int64         { return x.size }
func (x *Indexed) SHA256() [32]byte    { return x.rawSHA }
func (x *Indexed) IndexOffset() uint64 { return x.indexOffset }

func (x *Indexed) ReadBlock(i int) ([]byte, error) {
	return x.ReadBlockContext(context.Background(), i)
}

// ReadBlockContext is the context-aware form of ReadBlock. Cancellation is
// checked before the header/payload reads and after decoding the block.
func (x *Indexed) ReadBlockContext(ctx context.Context, i int) ([]byte, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if i < 0 || i >= len(x.index) {
		return nil, ErrOutOfRange
	}
	b := x.index[i]
	var hdr [FrameHeaderSize]byte
	if err := readAtFull(x.ra, hdr[:], int64(b.Offset)); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rawLen := binary.LittleEndian.Uint32(hdr[0:4])
	compLen := binary.LittleEndian.Uint32(hdr[4:8])
	codec := hdr[8]
	crc := binary.LittleEndian.Uint32(hdr[9:13])
	if rawLen != b.RawLen || compLen != b.CompLen || codec != b.Codec || crc != b.CRC32 {
		return nil, ErrCorrupt
	}
	payload := make([]byte, int(compLen))
	if err := readAtFull(x.ra, payload, int64(b.Offset)+FrameHeaderSize); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	data, err := decodeAndCheck(rawLen, compLen, codec, crc, payload, x.blockSize)
	if err != nil {
		return nil, ErrCorrupt
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return data, nil
}

// Verify decodes every block, checks each CRC and compares the whole raw stream SHA-256.
func (x *Indexed) Verify() error {
	return x.VerifyContext(context.Background())
}

// VerifyContext decodes every block, checks each CRC and compares the whole
// raw stream SHA-256, stopping promptly if ctx is cancelled.
func (x *Indexed) VerifyContext(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	h := checksum.NewSHA256()
	var total uint64
	for i := range x.index {
		if err := ctx.Err(); err != nil {
			return err
		}
		data, err := x.ReadBlockContext(ctx, i)
		if err != nil {
			return err
		}
		_, _ = h.Write(data)
		total += uint64(len(data))
	}
	if total != x.totalRaw {
		return ErrCorrupt
	}
	sum := h.Sum(nil)
	if len(sum) != 32 || !bytes.Equal(sum, x.rawSHA[:]) {
		return ErrCorrupt
	}
	return nil
}

// ReadAll writes the full raw stream in order. Unlike Verify it does not
// recompute the whole-stream SHA-256; block CRCs are still checked.
func (x *Indexed) ReadAll(w io.Writer) (uint64, error) {
	return x.ReadAllContext(context.Background(), w)
}

// ReadAllContext is the context-aware form of ReadAll.
func (x *Indexed) ReadAllContext(ctx context.Context, w io.Writer) (uint64, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if w == nil {
		return 0, errors.New("lawo: nil writer")
	}
	var total uint64
	for i := range x.index {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		data, err := x.ReadBlockContext(ctx, i)
		if err != nil {
			return total, err
		}
		n, err := w.Write(data)
		total += uint64(n)
		if err != nil {
			return total, err
		}
		if n != len(data) {
			return total, io.ErrShortWrite
		}
	}
	return total, nil
}

func normalizeDecodeWorkers(workers, blocks int) int {
	if blocks <= 0 {
		return 1
	}
	if workers <= 0 {
		workers = runtime.GOMAXPROCS(0)
		if workers > 8 {
			workers = 8
		}
	}
	if workers < 1 {
		workers = 1
	}
	if workers > blocks {
		workers = blocks
	}
	if workers > 32 {
		workers = 32
	}
	return workers
}

// ReadAllParallel decodes blocks in parallel batches, writes them in exact
// stream order and verifies the whole-stream SHA-256 at the end. At most
// workers decoded blocks are held in memory at once.
func (x *Indexed) ReadAllParallel(w io.Writer, workers int) (uint64, error) {
	if w == nil {
		return 0, errors.New("lawo: nil writer")
	}
	workers = normalizeDecodeWorkers(workers, len(x.index))
	h := checksum.NewSHA256()
	var total uint64
	for start := 0; start < len(x.index); start += workers {
		end := start + workers
		if end > len(x.index) {
			end = len(x.index)
		}
		datas := make([][]byte, end-start)
		errs := make([]error, end-start)
		var wg sync.WaitGroup
		for i := start; i < end; i++ {
			wg.Add(1)
			go func(j int) {
				defer wg.Done()
				datas[j-start], errs[j-start] = x.ReadBlock(j)
			}(i)
		}
		wg.Wait()
		for i := start; i < end; i++ {
			if err := errs[i-start]; err != nil {
				return total, err
			}
			data := datas[i-start]
			if uint64(len(data)) != uint64(x.index[i].RawLen) {
				return total, ErrCorrupt
			}
			n, err := w.Write(data)
			if err != nil {
				return total, err
			}
			if n != len(data) {
				return total, io.ErrShortWrite
			}
			_, _ = h.Write(data)
			total += uint64(len(data))
		}
	}
	if total != x.totalRaw {
		return total, ErrCorrupt
	}
	sum := h.Sum(nil)
	if len(sum) != 32 || !bytes.Equal(sum, x.rawSHA[:]) {
		return total, ErrCorrupt
	}
	return total, nil
}

// VerifyParallel is the parallel counterpart of Verify.
func (x *Indexed) VerifyParallel(workers int) error {
	workers = normalizeDecodeWorkers(workers, len(x.index))
	h := checksum.NewSHA256()
	var total uint64
	for start := 0; start < len(x.index); start += workers {
		end := start + workers
		if end > len(x.index) {
			end = len(x.index)
		}
		datas := make([][]byte, end-start)
		errs := make([]error, end-start)
		var wg sync.WaitGroup
		for i := start; i < end; i++ {
			wg.Add(1)
			go func(j int) {
				defer wg.Done()
				datas[j-start], errs[j-start] = x.ReadBlock(j)
			}(i)
		}
		wg.Wait()
		for i := start; i < end; i++ {
			if err := errs[i-start]; err != nil {
				return err
			}
			data := datas[i-start]
			if uint64(len(data)) != uint64(x.index[i].RawLen) {
				return ErrCorrupt
			}
			_, _ = h.Write(data)
			total += uint64(len(data))
		}
	}
	if total != x.totalRaw {
		return ErrCorrupt
	}
	sum := h.Sum(nil)
	if len(sum) != 32 || !bytes.Equal(sum, x.rawSHA[:]) {
		return ErrCorrupt
	}
	return nil
}

// ReadAllParallelContext is the context-aware parallel full-stream decoder.
// Blocks are decoded in bounded batches, written in stream order, checked
// per-block CRC and against the footer SHA-256; cancellation returns ctx.Err().
func (x *Indexed) ReadAllParallelContext(ctx context.Context, w io.Writer, workers int) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if w == nil {
		return errors.New("lawo: nil writer")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	workers = normalizeDecodeWorkers(workers, len(x.index))
	h := checksum.NewSHA256()
	var total uint64
	for start := 0; start < len(x.index); start += workers {
		if err := ctx.Err(); err != nil {
			return err
		}
		end := start + workers
		if end > len(x.index) {
			end = len(x.index)
		}
		datas := make([][]byte, end-start)
		errs := make([]error, end-start)
		var wg sync.WaitGroup
		for i := start; i < end; i++ {
			wg.Add(1)
			go func(j int) {
				defer wg.Done()
				datas[j-start], errs[j-start] = x.ReadBlockContext(ctx, j)
			}(i)
		}
		wg.Wait()
		if err := ctx.Err(); err != nil {
			return err
		}
		for i := start; i < end; i++ {
			if err := errs[i-start]; err != nil {
				return err
			}
			data := datas[i-start]
			if uint64(len(data)) != uint64(x.index[i].RawLen) {
				return ErrCorrupt
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			n, err := w.Write(data)
			if err != nil {
				return err
			}
			if n != len(data) {
				return io.ErrShortWrite
			}
			_, _ = h.Write(data)
			total += uint64(len(data))
		}
	}
	if total != x.totalRaw {
		return ErrCorrupt
	}
	sum := h.Sum(nil)
	if len(sum) != 32 || !bytes.Equal(sum, x.rawSHA[:]) {
		return ErrCorrupt
	}
	return nil
}

// VerifyParallelContext is the context-aware parallel full verification.
func (x *Indexed) VerifyParallelContext(ctx context.Context, workers int) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	workers = normalizeDecodeWorkers(workers, len(x.index))
	h := checksum.NewSHA256()
	var total uint64
	for start := 0; start < len(x.index); start += workers {
		if err := ctx.Err(); err != nil {
			return err
		}
		end := start + workers
		if end > len(x.index) {
			end = len(x.index)
		}
		datas := make([][]byte, end-start)
		errs := make([]error, end-start)
		var wg sync.WaitGroup
		for i := start; i < end; i++ {
			wg.Add(1)
			go func(j int) {
				defer wg.Done()
				datas[j-start], errs[j-start] = x.ReadBlockContext(ctx, j)
			}(i)
		}
		wg.Wait()
		if err := ctx.Err(); err != nil {
			return err
		}
		for i := start; i < end; i++ {
			if err := errs[i-start]; err != nil {
				return err
			}
			data := datas[i-start]
			if uint64(len(data)) != uint64(x.index[i].RawLen) {
				return ErrCorrupt
			}
			_, _ = h.Write(data)
			total += uint64(len(data))
		}
	}
	if total != x.totalRaw {
		return ErrCorrupt
	}
	sum := h.Sum(nil)
	if len(sum) != 32 || !bytes.Equal(sum, x.rawSHA[:]) {
		return ErrCorrupt
	}
	return nil
}

// Extract writes exactly length raw bytes starting at offset. Only overlapping
// blocks are decoded.
func (x *Indexed) Extract(w io.Writer, offset, length uint64) (uint64, error) {
	return x.ExtractContext(context.Background(), w, offset, length)
}

// ExtractContext is the context-aware form of Extract. Cancellation is checked
// before each overlapping block is decoded.
func (x *Indexed) ExtractContext(ctx context.Context, w io.Writer, offset, length uint64) (uint64, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if w == nil {
		return 0, errors.New("lawo: nil writer")
	}
	if offset > x.totalRaw || length > x.totalRaw-offset {
		return 0, ErrOutOfRange
	}
	if length == 0 {
		return 0, nil
	}
	end := offset + length
	var start uint64
	var written uint64
	for i, b := range x.index {
		if err := ctx.Err(); err != nil {
			return written, err
		}
		blockEnd := start + uint64(b.RawLen)
		if blockEnd <= offset {
			start = blockEnd
			continue
		}
		if start >= end {
			break
		}
		data, err := x.ReadBlockContext(ctx, i)
		if err != nil {
			return written, err
		}
		lo := 0
		if offset > start {
			lo = int(offset - start)
		}
		hi := len(data)
		if end < blockEnd {
			hi = int(end - start)
		}
		if lo < 0 || hi > len(data) || lo > hi {
			return written, ErrCorrupt
		}
		if hi > lo {
			n, err := w.Write(data[lo:hi])
			written += uint64(n)
			if err != nil {
				return written, err
			}
			if n != hi-lo {
				return written, io.ErrShortWrite
			}
		}
		start = blockEnd
	}
	if written != length {
		return written, ErrCorrupt
	}
	return written, nil
}
