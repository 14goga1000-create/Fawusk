package zstd

import (
	"bytes"
	"io"
	"math/rand"
	"testing"
)

func encodeAllWith(t *testing.T, src []byte, opts EncodeOptions) []byte {
	t.Helper()
	enc, err := NewWriter(io.Discard, opts)
	if err != nil {
		t.Fatalf("NewWriter: %v", err)
	}
	out := enc.EncodeAll(src, nil)
	if err := enc.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	return out
}

func decodeAllChecked(t *testing.T, comp, want []byte) []byte {
	t.Helper()
	got, err := DecodeAll(comp, nil, DecodeOptions{})
	if err != nil {
		t.Fatalf("DecodeAll: %v (compressed %d bytes)", err, len(comp))
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("round-trip mismatch: got %d bytes, want %d bytes", len(got), len(want))
	}
	// streaming decoder too
	dec, err := NewReader(bytes.NewReader(comp), DecodeOptions{})
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}
	streamed, err := io.ReadAll(dec)
	if err != nil {
		t.Fatalf("streaming decode: %v", err)
	}
	dec.Close()
	if !bytes.Equal(streamed, want) {
		t.Fatalf("streaming round-trip mismatch: got %d bytes, want %d bytes", len(streamed), len(want))
	}
	return got
}

func TestRoundTripFixtures(t *testing.T) {
	levels := []EncoderLevel{SpeedFastest, SpeedDefault, SpeedBestCompression}
	for _, name := range fixtureNames {
		raw := readTestFile(t, "raw_"+name+".bin")
		for _, lvl := range levels {
			comp := encodeAllWith(t, raw, EncodeOptions{Level: lvl})
			decodeAllChecked(t, comp, raw)
			ratio := float64(len(comp)) / float64(len(raw))
			t.Logf("%s level=%d: %d -> %d bytes (%.3f)", name, lvl, len(raw), len(comp), ratio)
			if name == "text" && lvl == SpeedDefault && len(comp) > len(raw)*55/100 {
				t.Errorf("text default ratio too large: %d/%d", len(comp), len(raw))
			}
			if name == "repeat" && len(comp) > len(raw)/10 {
				t.Errorf("repeat ratio too large: %d/%d", len(comp), len(raw))
			}
		}
	}
}

func TestRoundTripWindowSizes(t *testing.T) {
	raw := readTestFile(t, "raw_text.bin")
	for _, ws := range []uint64{0, 1 << 10, 4096, 1 << 16, 1 << 20, 8 << 20, 64 << 20} {
		for _, lvl := range []EncoderLevel{SpeedFastest, SpeedDefault, SpeedBestCompression} {
			comp := encodeAllWith(t, raw, EncodeOptions{Level: lvl, WindowSize: ws})
			decodeAllChecked(t, comp, raw)
			if ws != 0 {
				// frame must not request more than the requested window (or the 8 MiB cap)
				want := ws
				if want > 8<<20 {
					want = 8 << 20
				}
				_, fh, err := parseTestFrameHeader(comp)
				if err != nil {
					t.Fatalf("parse header: %v", err)
				}
				if fh.windowSize > want {
					t.Errorf("window %d exceeds requested %d (ws=%d level=%d)", fh.windowSize, want, ws, lvl)
				}
			}
		}
	}
}

func parseTestFrameHeader(comp []byte) (fcs uint64, fh frameHeader, err error) {
	src := &byteSource{mem: comp[4:]}
	fh, err = readFrameHeader(src, 1<<40)
	return fh.fcs, fh, err
}

func TestRoundTripStreamingWrite(t *testing.T) {
	levels := []EncoderLevel{SpeedFastest, SpeedDefault, SpeedBestCompression}
	for _, name := range fixtureNames {
		raw := readTestFile(t, "raw_"+name+".bin")
		for _, lvl := range levels {
			for _, ws := range []uint64{0, 1 << 16} {
				var buf bytes.Buffer
				enc, err := NewWriter(&buf, EncodeOptions{Level: lvl, WindowSize: ws})
				if err != nil {
					t.Fatal(err)
				}
				for i := 0; i < len(raw); i += 7777 {
					e := i + 7777
					if e > len(raw) {
						e = len(raw)
					}
					n, err := enc.Write(raw[i:e])
					if err != nil || n != e-i {
						t.Fatalf("Write: n=%d err=%v", n, err)
					}
				}
				if err := enc.Close(); err != nil {
					t.Fatalf("Close: %v", err)
				}
				if err := enc.Close(); err != nil {
					t.Fatalf("second Close: %v", err)
				}
				decodeAllChecked(t, buf.Bytes(), raw)
				t.Logf("stream %s level=%d ws=%d: %d -> %d bytes", name, lvl, ws, len(raw), buf.Len())
			}
		}
	}
}

func TestStreamingEmptyAndSingleByte(t *testing.T) {
	// Close without writes emits a valid empty frame.
	var buf bytes.Buffer
	enc, err := NewWriter(&buf, EncodeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if err := enc.Close(); err != nil {
		t.Fatal(err)
	}
	decodeAllChecked(t, buf.Bytes(), nil)

	// EncodeAll of empty input.
	comp := encodeAllWith(t, nil, EncodeOptions{})
	decodeAllChecked(t, comp, nil)

	// One-byte and tiny inputs through both paths.
	for _, n := range []int{1, 2, 3, 5, 15, 16, 63, 64, 4096} {
		raw := make([]byte, n)
		for i := range raw {
			raw[i] = byte(i*7 + 1)
		}
		comp := encodeAllWith(t, raw, EncodeOptions{})
		decodeAllChecked(t, comp, raw)

		buf.Reset()
		enc, _ := NewWriter(&buf, EncodeOptions{})
		enc.Write(raw)
		enc.Close()
		decodeAllChecked(t, buf.Bytes(), raw)
	}
}

func TestStreamingSmallWindowAndMultiBlock(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	// 700 KiB of semi-repetitive data across many blocks with a 4 KiB window.
	raw := make([]byte, 700<<10)
	pattern := make([]byte, 3000)
	rng.Read(pattern)
	for i := 0; i < len(raw); i++ {
		if i%5000 < len(pattern) {
			raw[i] = pattern[i%5000]
		} else {
			raw[i] = byte(rng.Intn(256))
		}
	}
	comp := encodeAllWith(t, raw, EncodeOptions{Level: SpeedDefault, WindowSize: 4096})
	decodeAllChecked(t, comp, raw)

	var buf bytes.Buffer
	enc, _ := NewWriter(&buf, EncodeOptions{Level: SpeedBestCompression, WindowSize: 4096})
	for i := 0; i < len(raw); i += 100000 {
		e := i + 100000
		if e > len(raw) {
			e = len(raw)
		}
		enc.Write(raw[i:e])
	}
	if err := enc.Close(); err != nil {
		t.Fatal(err)
	}
	decodeAllChecked(t, buf.Bytes(), raw)
}

func TestLargeOverWindow(t *testing.T) {
	// Data much larger than the window, mixing repeated and random sections.
	rng := rand.New(rand.NewSource(99))
	raw := make([]byte, 3<<20)
	block := make([]byte, 8192)
	rng.Read(block)
	for i := 0; i < len(raw); i++ {
		switch (i / 100000) % 3 {
		case 0:
			raw[i] = block[i%len(block)]
		case 1:
			raw[i] = byte(rng.Intn(256))
		default:
			raw[i] = byte(i % 251)
		}
	}
	for _, ws := range []uint64{64 << 10, 1 << 20} {
		for _, lvl := range []EncoderLevel{SpeedFastest, SpeedDefault} {
			comp := encodeAllWith(t, raw, EncodeOptions{Level: lvl, WindowSize: ws})
			got, err := DecodeAll(comp, nil, DecodeOptions{})
			if err != nil {
				t.Fatalf("DecodeAll ws=%d level=%d: %v", ws, lvl, err)
			}
			if !bytes.Equal(got, raw) {
				t.Fatalf("large round-trip mismatch ws=%d level=%d", ws, lvl)
			}
			t.Logf("large ws=%d level=%d: %d -> %d bytes", ws, lvl, len(raw), len(comp))
		}
		// streaming write path
		var buf bytes.Buffer
		enc, _ := NewWriter(&buf, EncodeOptions{WindowSize: ws})
		for i := 0; i < len(raw); i += 65536 {
			e := i + 65536
			if e > len(raw) {
				e = len(raw)
			}
			if _, err := enc.Write(raw[i:e]); err != nil {
				t.Fatal(err)
			}
		}
		if err := enc.Close(); err != nil {
			t.Fatal(err)
		}
		got, err := DecodeAll(buf.Bytes(), nil, DecodeOptions{})
		if err != nil || !bytes.Equal(got, raw) {
			t.Fatalf("large streaming round-trip mismatch ws=%d: err=%v", ws, err)
		}
	}
}

func TestEncodeAllReuseAndDstAppend(t *testing.T) {
	enc, err := NewWriter(io.Discard, EncodeOptions{Level: SpeedDefault})
	if err != nil {
		t.Fatal(err)
	}
	text := readTestFile(t, "raw_text.bin")
	repeat := readTestFile(t, "raw_repeat.bin")
	randData := readTestFile(t, "raw_random.bin")
	origText := append([]byte(nil), text...)

	for round := 0; round < 3; round++ {
		for _, raw := range [][]byte{text, repeat, randData, nil, text[:17]} {
			prefix := []byte{0xAA, 0xBB}
			comp := enc.EncodeAll(raw, append([]byte(nil), prefix...))
			if !bytes.Equal(comp[:2], prefix) {
				t.Fatalf("dst prefix was overwritten")
			}
			got, err := DecodeAll(comp[2:], nil, DecodeOptions{})
			if err != nil || !bytes.Equal(got, raw) {
				t.Fatalf("reuse round-trip failed round=%d: err=%v", round, err)
			}
		}
	}
	if !bytes.Equal(text, origText) {
		t.Fatalf("EncodeAll mutated src")
	}
}

func TestEncoderDoesNotCloseWriter(t *testing.T) {
	cw := &closeTrackingWriter{}
	enc, _ := NewWriter(cw, EncodeOptions{})
	enc.Write([]byte("hello hello hello hello"))
	if err := enc.Close(); err != nil {
		t.Fatal(err)
	}
	if cw.closed {
		t.Fatalf("Close closed the underlying writer")
	}
}

type closeTrackingWriter struct {
	bytes.Buffer
	closed bool
}

func (w *closeTrackingWriter) Close() error {
	w.closed = true
	return nil
}

func TestMultipleFramesFromEncoder(t *testing.T) {
	var stream bytes.Buffer
	parts := [][]byte{
		[]byte("first part first part first part"),
		{},
		[]byte("second part"),
		readTestFile(t, "raw_repeat.bin")[:1000],
	}
	for _, p := range parts {
		stream.Write(encodeAllWith(t, p, EncodeOptions{}))
	}
	// insert a skippable frame in the middle
	stream.Write([]byte{0x5f, 0x2a, 0x4d, 0x18, 2, 0, 0, 0, 0xaa, 0xbb})
	stream.Write(encodeAllWith(t, []byte("tail"), EncodeOptions{}))
	var want []byte
	for _, p := range parts {
		want = append(want, p...)
	}
	want = append(want, []byte("tail")...)
	got, err := DecodeAll(stream.Bytes(), nil, DecodeOptions{})
	if err != nil {
		t.Fatalf("DecodeAll: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("multi-frame mismatch")
	}
}

func TestRoundTripSpecialPatterns(t *testing.T) {
	rng := newTestRand(2024)
	levels := []EncoderLevel{SpeedFastest, SpeedDefault, SpeedBestCompression}

	// 1. Single-byte data: exercises RLE blocks (including multi-block data).
	for _, n := range []int{1, 2, 3, 4, 7, 100, 131072, 131073, 300000} {
		raw := bytes.Repeat([]byte{'Z'}, n)
		for _, lvl := range levels {
			comp := encodeAllWith(t, raw, EncodeOptions{Level: lvl})
			decodeAllChecked(t, comp, raw)
			if n >= 1000 && len(comp) > 200 {
				t.Errorf("RLE data n=%d not compressed: %d bytes", n, len(comp))
			}
		}
		var buf bytes.Buffer
		enc, _ := NewWriter(&buf, EncodeOptions{})
		for i := 0; i < n; i += 50000 {
			e := i + 50000
			if e > n {
				e = n
			}
			enc.Write(raw[i:e])
		}
		enc.Close()
		decodeAllChecked(t, buf.Bytes(), raw)
	}

	// 2. Template separated by a single character: long runs of identical
	// literals (exercises RLE literals) across several blocks.
	tmpl := make([]byte, 64)
	rng.Read(tmpl)
	sep := append([]byte{}, tmpl...)
	for i := 0; i < 5000; i++ {
		sep = append(sep, 'q')
		sep = append(sep, tmpl...)
	}
	for _, lvl := range levels {
		comp := encodeAllWith(t, sep, EncodeOptions{Level: lvl})
		decodeAllChecked(t, comp, sep)
		if len(comp) > len(sep)/50 {
			t.Errorf("template/separator data poorly compressed: %d/%d", len(comp), len(sep))
		}
	}

	// 3. Pairs of identical 4-byte chunks: many short sequences (>127 per block).
	short := make([]byte, 0, 240000)
	chunk := make([]byte, 4)
	for i := 0; i < 30000; i++ {
		chunk[0] = byte(i)
		chunk[1] = byte(i >> 8)
		chunk[2] = byte(i*37 + 11)
		chunk[3] = byte(i*91 + 3)
		short = append(short, chunk...)
		short = append(short, chunk...)
	}
	for _, lvl := range levels {
		comp := encodeAllWith(t, short, EncodeOptions{Level: lvl})
		decodeAllChecked(t, comp, short)
	}

	// 4. Long overlapping matches (period 3, length close to a full block).
	over := make([]byte, 200000)
	for i := range over {
		over[i] = byte('A' + i%3)
	}
	for _, lvl := range levels {
		comp := encodeAllWith(t, over, EncodeOptions{Level: lvl})
		decodeAllChecked(t, comp, over)
		if len(comp) > 100 {
			t.Errorf("period-3 data not compressed: %d bytes", len(comp))
		}
	}

	// 5. Block-boundary edge cases.
	for _, n := range []int{131071, 131072, 131073, 262144, 262145} {
		raw := make([]byte, n)
		for i := range raw {
			raw[i] = byte(i*31 + (i >> 8))
		}
		comp := encodeAllWith(t, raw, EncodeOptions{WindowSize: 1 << 20})
		decodeAllChecked(t, comp, raw)
	}

	// 6. Tiny window streaming with multi-block RLE and raw blocks.
	raw := append(bytes.Repeat([]byte{7}, 20000), bytes.Repeat([]byte{1, 2, 3, 4}, 5000)...)
	var buf bytes.Buffer
	enc, _ := NewWriter(&buf, EncodeOptions{WindowSize: 1536, Level: SpeedFastest})
	for i := 0; i < len(raw); i += 333 {
		e := i + 333
		if e > len(raw) {
			e = len(raw)
		}
		enc.Write(raw[i:e])
	}
	enc.Close()
	decodeAllChecked(t, buf.Bytes(), raw)
}
