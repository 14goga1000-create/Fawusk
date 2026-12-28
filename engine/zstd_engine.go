package engine

// Own Zstandard engine facade. All codec implementation lives in the private
// lawo/internal/zstd package; consumers use this root lawo API only.

import (
	"errors"
	"io"
	"sync"

	lazstd "engine/v2/internal/zstd"
)

// ZstdDecodeOptions bounds decoder window and output memory.
type ZstdDecodeOptions struct {
	MaxWindow uint64 // max allowed window size in bytes; 0 = default
	MaxMemory uint64 // if >0: max decoded output bytes for DecodeAll
	LowMem    bool
}

// ZstdEncodeOptions configures the own Zstandard encoder.
type ZstdEncodeOptions struct {
	Level           ZstdLevel
	WindowSize      uint64
	Concurrency     int
	LowerEncoderMem bool
}

// ZstdLevel selects encoder effort.
type ZstdLevel = lazstd.EncoderLevel

const (
	ZstdFastest = lazstd.SpeedFastest
	ZstdDefault = lazstd.SpeedDefault
	ZstdBest    = lazstd.SpeedBestCompression
)

var (
	// ErrZstdSizeExceeded reports that decoded output exceeded the configured cap.
	ErrZstdSizeExceeded = lazstd.ErrSizeExceeded
	// ErrZstdWindowTooLarge reports a frame window larger than MaxWindow.
	ErrZstdWindowTooLarge = lazstd.ErrWindowTooLarge
)

// ZstdDecoder is a streaming, context-free Zstandard decoder implementing io.ReadCloser.
type ZstdDecoder struct{ d *lazstd.Decoder }

// NewZstdReader creates a decoder reading one or more concatenated frames from r.
func NewZstdReader(r io.Reader, opts ZstdDecodeOptions) (*ZstdDecoder, error) {
	d, err := lazstd.NewReader(r, lazstd.DecodeOptions{MaxWindow: opts.MaxWindow, MaxMemory: opts.MaxMemory, LowMem: opts.LowMem})
	if err != nil {
		return nil, err
	}
	return &ZstdDecoder{d: d}, nil
}

// NewZstdDecoder creates a reusable decoder for DecodeAll calls.
func NewZstdDecoder(opts ZstdDecodeOptions) (*ZstdDecoder, error) {
	d, err := lazstd.NewDecoder(lazstd.DecodeOptions{MaxWindow: opts.MaxWindow, MaxMemory: opts.MaxMemory, LowMem: opts.LowMem})
	if err != nil {
		return nil, err
	}
	return &ZstdDecoder{d: d}, nil
}

// ZstdDecodeAll decodes all frames in src appending to dst.
type zstdDecodePoolKey struct {
	MaxWindow uint64
	MaxMemory uint64
	LowMem    bool
}

type zstdDecodePoolEntry struct {
	pool *sync.Pool
	err  error
}

var zstdDecodeDecoderPools sync.Map

func zstdDecodePoolFor(opts ZstdDecodeOptions) (*sync.Pool, error) {
	key := zstdDecodePoolKey{MaxWindow: opts.MaxWindow, MaxMemory: opts.MaxMemory, LowMem: opts.LowMem}
	if v, ok := zstdDecodeDecoderPools.Load(key); ok {
		e := v.(*zstdDecodePoolEntry)
		return e.pool, e.err
	}
	decOpts := lazstd.DecodeOptions{MaxWindow: opts.MaxWindow, MaxMemory: opts.MaxMemory, LowMem: opts.LowMem}
	first, err := lazstd.NewDecoder(decOpts)
	e := &zstdDecodePoolEntry{err: err}
	if err == nil {
		e.pool = &sync.Pool{New: func() any {
			d, e2 := lazstd.NewDecoder(decOpts)
			if e2 != nil {
				return e2
			}
			return d
		}}
		e.pool.Put(first)
	}
	actual, _ := zstdDecodeDecoderPools.LoadOrStore(key, e)
	a := actual.(*zstdDecodePoolEntry)
	return a.pool, a.err
}

func ZstdDecodeAll(src, dst []byte, opts ZstdDecodeOptions) ([]byte, error) {
	pool, err := zstdDecodePoolFor(opts)
	if err != nil {
		return nil, err
	}
	v := pool.Get()
	if e, ok := v.(error); ok {
		return nil, e
	}
	d := v.(*lazstd.Decoder)
	out, decErr := d.DecodeAll(src, dst)
	pool.Put(d)
	return out, decErr
}

func (d *ZstdDecoder) Read(p []byte) (int, error) { return d.d.Read(p) }

// DecodeAll decodes all frames in src appending to dst.
func (d *ZstdDecoder) DecodeAll(src, dst []byte) ([]byte, error) { return d.d.DecodeAll(src, dst) }

func (d *ZstdDecoder) Close() error { return d.d.Close() }

// ZstdEncoder wraps the own Zstandard encoder: Write/Close for streaming and
// concurrency-safe EncodeAll for independent blocks. The underlying writer is
// never closed by Close.
var errZstdClosed = errors.New("lawo: zstd writer closed")

// ZstdEncoder wraps the own Zstandard encoder: Write/Close for streaming and
// concurrency-safe EncodeAll for independent blocks. The underlying writer is
// never closed by Close.
type ZstdEncoder struct {
	opts     lazstd.EncodeOptions
	w        io.Writer
	mu       sync.Mutex
	stream   *lazstd.Encoder
	pool     sync.Pool
	closed   bool
	closeErr error
}

// NewZstdWriter creates an encoder writing standard frames to w. A nil w is
// allowed for EncodeAll-only use.
func NewZstdWriter(w io.Writer, opts ZstdEncodeOptions) (*ZstdEncoder, error) {
	eo := lazstd.EncodeOptions{Level: opts.Level, WindowSize: opts.WindowSize, Concurrency: opts.Concurrency, LowerEncoderMem: opts.LowerEncoderMem}
	// Validate options without requiring a destination; EncodeAll-only use passes nil w.
	probe := w
	if probe == nil {
		probe = io.Discard
	}
	enc, err := lazstd.NewWriter(probe, eo)
	if err != nil {
		return nil, err
	}
	e := &ZstdEncoder{opts: eo, w: w}
	if w != nil {
		e.stream = enc
	} else {
		e.pool.Put(enc)
	}
	return e, nil
}

func (e *ZstdEncoder) newBlockEncoder() (*lazstd.Encoder, error) {
	return lazstd.NewWriter(io.Discard, e.opts)
}

// EncodeAll compresses src into a complete standard zstd frame appended to
// dst. It is safe for concurrent use by multiple goroutines.
func (e *ZstdEncoder) EncodeAll(src, dst []byte) []byte {
	var enc *lazstd.Encoder
	if v := e.pool.Get(); v != nil {
		enc = v.(*lazstd.Encoder)
	} else {
		var err error
		enc, err = e.newBlockEncoder()
		if err != nil {
			return dst
		}
	}
	out := enc.EncodeAll(src, dst)
	e.pool.Put(enc)
	return out
}

// Write streams p into a standard frame sent to the writer.
func (e *ZstdEncoder) Write(p []byte) (int, error) {
	if e.w == nil {
		return 0, errors.New("lawo: zstd writer has nil destination")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return 0, errZstdClosed
	}
	if e.stream == nil {
		enc, err := lazstd.NewWriter(e.w, e.opts)
		if err != nil {
			return 0, err
		}
		e.stream = enc
	}
	return e.stream.Write(p)
}

// Close finishes the stream frame. It does not close the underlying writer.
func (e *ZstdEncoder) Close() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return e.closeErr
	}
	e.closed = true
	if e.stream == nil {
		return nil
	}
	err := e.stream.Close()
	e.stream = nil
	e.closeErr = err
	return err
}
