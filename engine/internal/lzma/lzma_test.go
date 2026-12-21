package lzma

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func readTestFile(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return b
}

// readChunked reads all of r using varying buffer sizes to exercise
// streaming state across Read calls.
func readChunked(t *testing.T, r io.Reader) ([]byte, error) {
	t.Helper()
	sizes := []int{1, 2, 3, 5, 7, 11, 16, 31, 64, 127, 1024, 4096}
	var out []byte
	buf := make([]byte, 4096)
	i := 0
	for {
		n := sizes[i%len(sizes)]
		i++
		if n > len(buf) {
			n = len(buf)
		}
		k, err := r.Read(buf[:n])
		out = append(out, buf[:k]...)
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return out, err
		}
	}
}

func TestLZMA1Raw(t *testing.T) {
	cases := []struct {
		name string
		prop byte
		dict uint32
	}{
		{"lzma1_text", 0x5D, 1 << 20},
		{"lzma1_alt", 0x3F, 4096},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			comp := readTestFile(t, tc.name+".lzma")
			want := readTestFile(t, tc.name+".src")

			// Known output size.
			r, err := NewLZMA1Decoder(bytes.NewReader(comp), tc.prop, tc.dict, int64(len(want)), DecodeOptions{})
			if err != nil {
				t.Fatalf("NewLZMA1Decoder: %v", err)
			}
			got, err := readChunked(t, r)
			if err != nil {
				t.Fatalf("decode (known size): %v", err)
			}
			if !bytes.Equal(got, want) {
				t.Fatalf("known-size decode mismatch: got %d bytes, want %d", len(got), len(want))
			}

			// Unknown size (until end marker / EOF).
			r, err = NewLZMA1Decoder(bytes.NewReader(comp), tc.prop, tc.dict, -1, DecodeOptions{})
			if err != nil {
				t.Fatalf("NewLZMA1Decoder: %v", err)
			}
			got, err = readChunked(t, r)
			if err != nil {
				t.Fatalf("decode (unknown size): %v", err)
			}
			if !bytes.Equal(got, want) {
				t.Fatalf("unknown-size decode mismatch: got %d bytes, want %d", len(got), len(want))
			}

			// A larger expected size must fail rather than return silently.
			r, err = NewLZMA1Decoder(bytes.NewReader(comp), tc.prop, tc.dict, int64(len(want))+10, DecodeOptions{})
			if err != nil {
				t.Fatalf("NewLZMA1Decoder: %v", err)
			}
			if _, err := io.ReadAll(r); err == nil {
				t.Fatalf("expected error for oversized outSize")
			}

			// A smaller expected size stops early.
			r, err = NewLZMA1Decoder(bytes.NewReader(comp), tc.prop, tc.dict, 100, DecodeOptions{})
			if err != nil {
				t.Fatalf("NewLZMA1Decoder: %v", err)
			}
			got, err = io.ReadAll(r)
			if err != nil {
				t.Fatalf("short decode: %v", err)
			}
			if !bytes.Equal(got, want[:100]) {
				t.Fatalf("short decode mismatch")
			}

			// Truncated stream must fail.
			if len(comp) > 10 {
				r, err = NewLZMA1Decoder(bytes.NewReader(comp[:len(comp)/2]), tc.prop, tc.dict, int64(len(want)), DecodeOptions{})
				if err != nil {
					t.Fatalf("NewLZMA1Decoder: %v", err)
				}
				if _, err := io.ReadAll(r); err == nil {
					t.Fatalf("expected error for truncated LZMA1 stream")
				}
			}
		})
	}
}

func TestLZMA1Parameters(t *testing.T) {
	data := make([]byte, 64)
	if _, err := NewLZMA1Decoder(bytes.NewReader(data), 225, 4096, 10, DecodeOptions{}); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("prop 225: got %v, want ErrCorrupt", err)
	}
	// lc=4, lp=1 -> prop = (0*5+1)*9+4 = 13; lc+lp > 4.
	if _, err := NewLZMA1Decoder(bytes.NewReader(data), 13, 4096, 10, DecodeOptions{}); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("lc+lp>4: got %v, want ErrUnsupported", err)
	}
	if _, err := NewLZMA1Decoder(bytes.NewReader(data), 0x5D, 1<<20, 10, DecodeOptions{MaxMemory: 1 << 19}); !errors.Is(err, ErrMemoryLimit) {
		t.Fatalf("memory limit: got %v, want ErrMemoryLimit", err)
	}
	// outSize 0 returns EOF without consuming input.
	r, err := NewLZMA1Decoder(bytes.NewReader(nil), 0x5D, 4096, 0, DecodeOptions{})
	if err != nil {
		t.Fatalf("outSize 0: %v", err)
	}
	if n, err := r.Read(make([]byte, 8)); n != 0 || err != io.EOF {
		t.Fatalf("outSize 0 Read = %d, %v; want 0, EOF", n, err)
	}

	// Range decoder init byte must be zero.
	r, err = NewLZMA1Decoder(bytes.NewReader([]byte{1, 0, 0, 0, 0, 0, 0, 0}), 0x5D, 4096, 10, DecodeOptions{})
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if _, err := io.ReadAll(r); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("init byte: got %v, want ErrCorrupt", err)
	}

	// Valid init followed by no data must fail cleanly.
	r, err = NewLZMA1Decoder(bytes.NewReader([]byte{0, 0, 0, 0x01, 0}), 0x5D, 4096, 10, DecodeOptions{})
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if _, err := io.ReadAll(r); err == nil {
		t.Fatalf("expected error for empty range stream")
	}
}

func TestLZMA2RawFixtures(t *testing.T) {
	comp := readTestFile(t, "lzma2_comp.lzma2")
	want := readTestFile(t, "lzma2_comp.src")

	// Unknown output size: decode until the 0x00 end marker.
	r, err := NewLZMA2Decoder(bytes.NewReader(comp), 1<<16, -1, DecodeOptions{})
	if err != nil {
		t.Fatalf("NewLZMA2Decoder: %v", err)
	}
	got, err := readChunked(t, r)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("LZMA2 decode mismatch: got %d bytes, want %d", len(got), len(want))
	}

	// Exact output size.
	r, err = NewLZMA2Decoder(bytes.NewReader(comp), 1<<16, int64(len(want)), DecodeOptions{})
	if err != nil {
		t.Fatalf("NewLZMA2Decoder: %v", err)
	}
	got, err = io.ReadAll(r)
	if err != nil {
		t.Fatalf("decode (known size): %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("LZMA2 known-size decode mismatch")
	}

	// Exceeding the expected size inside a chunk is an error.
	r, err = NewLZMA2Decoder(bytes.NewReader(comp), 1<<16, 10, DecodeOptions{})
	if err != nil {
		t.Fatalf("NewLZMA2Decoder: %v", err)
	}
	if _, err := io.ReadAll(r); err == nil {
		t.Fatalf("expected error for too-small outSize")
	}

	// Stream ending before the expected size is an error.
	r, err = NewLZMA2Decoder(bytes.NewReader(comp), 1<<16, int64(len(want))+5, DecodeOptions{})
	if err != nil {
		t.Fatalf("NewLZMA2Decoder: %v", err)
	}
	if _, err := io.ReadAll(r); err == nil {
		t.Fatalf("expected error for truncated output")
	}

	// Truncated input with a known output size must fail.
	for _, cut := range []int{1, 5, len(comp) / 2, len(comp) - 1} {
		r, err = NewLZMA2Decoder(bytes.NewReader(comp[:cut]), 1<<16, int64(len(want)), DecodeOptions{})
		if err != nil {
			t.Fatalf("NewLZMA2Decoder: %v", err)
		}
		if _, err := io.ReadAll(r); err == nil {
			t.Fatalf("expected error for truncated input at %d", cut)
		}
	}
	// Without a known size, cutting only the final 0x00 end marker leaves
	// all chunks intact; a clean EOF at a chunk boundary is accepted.
	r, err = NewLZMA2Decoder(bytes.NewReader(comp[:len(comp)-1]), 1<<16, -1, DecodeOptions{})
	if err != nil {
		t.Fatalf("NewLZMA2Decoder: %v", err)
	}
	if got, err := io.ReadAll(r); err != nil || !bytes.Equal(got, want) {
		t.Fatalf("missing end marker with unknown size: err=%v len=%d", err, len(got))
	}
	// But a known size verifies that the 0x00 end marker is present.
	r, err = NewLZMA2Decoder(bytes.NewReader(comp[:len(comp)-1]), 1<<16, int64(len(want)), DecodeOptions{})
	if err != nil {
		t.Fatalf("NewLZMA2Decoder: %v", err)
	}
	if _, err := io.ReadAll(r); err == nil {
		t.Fatalf("expected error for missing end marker with known size")
	}
}

func TestLZMA2UncompressedChunks(t *testing.T) {
	var stream bytes.Buffer
	stream.Write([]byte{0x01, 0x00, 0x04}) // reset dict, 5 bytes
	stream.WriteString("hello")
	stream.Write([]byte{0x02, 0x00, 0x05}) // no reset, 6 bytes
	stream.WriteString(" world")
	stream.Write([]byte{0x00})
	want := []byte("hello world")

	for _, outSize := range []int64{-1, int64(len(want))} {
		r, err := NewLZMA2Decoder(bytes.NewReader(stream.Bytes()), 4096, outSize, DecodeOptions{})
		if err != nil {
			t.Fatalf("NewLZMA2Decoder: %v", err)
		}
		got, err := readChunked(t, r)
		if err != nil {
			t.Fatalf("outSize %d: %v", outSize, err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("outSize %d: got %q, want %q", outSize, got, want)
		}
	}

	// Empty stream: just the end marker.
	r, err := NewLZMA2Decoder(bytes.NewReader([]byte{0x00}), 4096, -1, DecodeOptions{})
	if err != nil {
		t.Fatalf("NewLZMA2Decoder: %v", err)
	}
	if got, err := io.ReadAll(r); err != nil || len(got) != 0 {
		t.Fatalf("empty stream: got %q, %v", got, err)
	}

	// Missing dictionary reset on the first chunk.
	bad := []byte{0x02, 0x00, 0x00, 'x', 0x00}
	r, err = NewLZMA2Decoder(bytes.NewReader(bad), 4096, -1, DecodeOptions{})
	if err != nil {
		t.Fatalf("NewLZMA2Decoder: %v", err)
	}
	if _, err := io.ReadAll(r); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("missing reset: got %v, want ErrCorrupt", err)
	}

	// Invalid control byte.
	bad = []byte{0x03, 0x00, 0x00}
	r, err = NewLZMA2Decoder(bytes.NewReader(bad), 4096, -1, DecodeOptions{})
	if err != nil {
		t.Fatalf("NewLZMA2Decoder: %v", err)
	}
	if _, err := io.ReadAll(r); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("bad control: got %v, want ErrCorrupt", err)
	}

	// Truncated uncompressed chunk.
	bad = []byte{0x01, 0x00, 0x09, 'a', 'b'}
	r, err = NewLZMA2Decoder(bytes.NewReader(bad), 4096, -1, DecodeOptions{})
	if err != nil {
		t.Fatalf("NewLZMA2Decoder: %v", err)
	}
	if _, err := io.ReadAll(r); err == nil {
		t.Fatalf("expected error for truncated uncompressed chunk")
	}

	// outSize exceeded / truncated.
	r, err = NewLZMA2Decoder(bytes.NewReader(stream.Bytes()), 4096, 5, DecodeOptions{})
	if err != nil {
		t.Fatalf("NewLZMA2Decoder: %v", err)
	}
	if _, err := io.ReadAll(r); err == nil {
		t.Fatalf("expected error for outSize exceeded")
	}
	r, err = NewLZMA2Decoder(bytes.NewReader(stream.Bytes()), 4096, 50, DecodeOptions{})
	if err != nil {
		t.Fatalf("NewLZMA2Decoder: %v", err)
	}
	if _, err := io.ReadAll(r); err == nil {
		t.Fatalf("expected error for outSize not reached")
	}

	// Compressed chunk after a dictionary reset must carry properties.
	bad = []byte{0x01, 0x00, 0x00, 0x00, 0x80, 0x00, 0x00, 0x00, 0x04, 0x00, 0x00, 0x00, 0x00}
	r, err = NewLZMA2Decoder(bytes.NewReader(bad), 4096, -1, DecodeOptions{})
	if err != nil {
		t.Fatalf("NewLZMA2Decoder: %v", err)
	}
	if _, err := io.ReadAll(r); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("compressed without props: got %v, want ErrCorrupt", err)
	}

	// Invalid properties byte in a compressed chunk.
	bad = []byte{0x01, 0x00, 0x00, 0x00, 0xE0, 0x00, 0x00, 0x00, 0x04, 225, 0x00, 0x00, 0x00, 0x00}
	r, err = NewLZMA2Decoder(bytes.NewReader(bad), 4096, -1, DecodeOptions{})
	if err != nil {
		t.Fatalf("NewLZMA2Decoder: %v", err)
	}
	if _, err := io.ReadAll(r); err == nil {
		t.Fatalf("expected error for invalid props byte")
	}
}

func TestLZMA2Parameters(t *testing.T) {
	data := []byte{0x00}
	if _, err := NewLZMA2Decoder(bytes.NewReader(data), 1<<20, -1, DecodeOptions{MaxMemory: 1 << 19}); !errors.Is(err, ErrMemoryLimit) {
		t.Fatalf("memory limit: got %v, want ErrMemoryLimit", err)
	}
	r, err := NewLZMA2Decoder(bytes.NewReader(data), 0, -1, DecodeOptions{})
	if err != nil {
		t.Fatalf("dictSize 0: %v", err)
	}
	if got, err := io.ReadAll(r); err != nil || len(got) != 0 {
		t.Fatalf("dictSize 0 empty stream: got %q, %v", got, err)
	}
}

// FuzzLZMA2 checks that arbitrary LZMA2 input never panics or hangs.
func FuzzLZMA2(f *testing.F) {
	f.Add(readTestFile(f, "lzma2_comp.lzma2"))
	f.Add([]byte{0x00})
	f.Add([]byte{0x01, 0x00, 0x00, 'a', 0x00})
	f.Fuzz(func(t *testing.T, data []byte) {
		r, err := NewLZMA2Decoder(bytes.NewReader(data), 1<<16, -1, DecodeOptions{MaxMemory: 1 << 20})
		if err != nil {
			return
		}
		_, _ = io.Copy(io.Discard, r)
	})
}

// FuzzLZMA1 checks that arbitrary LZMA1 input never panics or hangs.
func FuzzLZMA1(f *testing.F) {
	f.Add(readTestFile(f, "lzma1_alt.lzma"))
	f.Add([]byte{})
	f.Add([]byte{0, 0, 0, 0, 0})
	f.Fuzz(func(t *testing.T, data []byte) {
		r, err := NewLZMA1Decoder(bytes.NewReader(data), 0x3F, 4096, -1, DecodeOptions{MaxMemory: 1 << 20})
		if err != nil {
			return
		}
		_, _ = io.Copy(io.Discard, r)
	})
}

func TestBCJFiltersSmoke(t *testing.T) {
	data := make([]byte, 1000)
	for i := range data {
		data[i] = byte(i*37 + 11)
	}
	filters := []func(io.Reader, uint32) io.Reader{
		NewX86Filter, NewARMFilter, NewARMThumbFilter, NewSPARCFilter, NewPPCFilter, NewIA64Filter,
	}
	for i, f := range filters {
		// Completely short input passes through unchanged.
		want := []byte{1, 2, 3, 4}
		got, err := io.ReadAll(f(bytes.NewReader(want), 0))
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("filter %d short input: %v, %x", i, err, got)
		}
		// Random-ish data decodes deterministically and same result for
		// arbitrary read sizes.
		got1, err := io.ReadAll(f(bytes.NewReader(data), 0x1234))
		if err != nil {
			t.Fatalf("filter %d: %v", i, err)
		}
		got2, err := readChunked(t, f(io.MultiReader(bytes.NewReader(data)), 0x1234))
		if err != nil {
			t.Fatalf("filter %d chunked: %v", i, err)
		}
		if !bytes.Equal(got1, got2) || len(got1) != len(data) {
			t.Fatalf("filter %d chunking changed output", i)
		}
	}
}
