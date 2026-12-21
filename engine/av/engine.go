package av

import (
	"bytes"
	"context"
	"io"
	"path/filepath"
	"strings"
)

type Options struct {
	Signatures  *SignatureDB
	MaxBytes    uint64
	SampleLimit int
	MaxFindings int
}

type Input struct {
	Name string
	Data []byte
}

type InputReader struct {
	Name   string
	Reader io.Reader
	Size   int64
}

type Engine struct {
	opts Options
	db   *SignatureDB
}

func NewEngine(opts Options) *Engine {
	if opts.Signatures == nil {
		opts.Signatures = BuiltinSignatureDB()
	}
	if opts.MaxBytes == 0 {
		opts.MaxBytes = 1 << 30
	}
	if opts.SampleLimit <= 0 {
		opts.SampleLimit = MaxSampleBytes
	}
	if opts.SampleLimit > MaxSampleBytes {
		opts.SampleLimit = MaxSampleBytes
	}
	if opts.MaxFindings <= 0 {
		opts.MaxFindings = 1024
	}
	return &Engine{opts: opts, db: opts.Signatures}
}

func Scan(ctx context.Context, in Input, opts Options) (Report, error) {
	return ScanReader(ctx, InputReader{Name: in.Name, Reader: bytes.NewReader(in.Data), Size: int64(len(in.Data))}, opts)
}

func ScanReader(ctx context.Context, in InputReader, opts Options) (Report, error) {
	return NewEngine(opts).ScanReader(ctx, in)
}

func detectKind(name string, b []byte) (string, string) {
	ext := strings.ToLower(filepath.Ext(name))
	trim := bytes.TrimLeft(b[:minInt(len(b), 16)], " \t\r\n")
	switch {
	case bytes.HasPrefix(trim, []byte("MZ")):
		return "pe", "PE"
	case bytes.HasPrefix(trim, []byte("\x7fELF")):
		return "elf", "ELF"
	case bytes.HasPrefix(trim, []byte("%PDF-")):
		return "pdf", "PDF"
	case ext == ".pdf":
		return "pdf", "PDF"
	}
	probe := b
	if len(probe) > 8192 {
		probe = probe[:8192]
	}
	if bytes.IndexByte(probe, 0) >= 0 {
		return "data", "binary"
	}
	return "text", "text"
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
