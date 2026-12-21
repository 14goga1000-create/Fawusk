package zstd

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newTestRand(seed int64) *rand.Rand {
	return rand.New(rand.NewSource(seed))
}

func encodeTestFrame(t *testing.T, src []byte, opts EncodeOptions) []byte {
	t.Helper()
	enc, err := NewWriter(io.Discard, opts)
	if err != nil {
		t.Fatal(err)
	}
	return enc.EncodeAll(src, nil)
}

func cat(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func rawBlockHeader(size int, last bool) []byte {
	v := uint32(size) << 3
	if last {
		v |= 1
	}
	return []byte{byte(v), byte(v >> 8), byte(v >> 16)}
}

func TestMaxWindow(t *testing.T) {
	raw := readTestFile(t, "raw_text.bin")
	comp := readTestFile(t, "zstd_text_stream.zst") // declares a 1 MiB window
	if _, err := DecodeAll(comp, nil, DecodeOptions{MaxWindow: 512 << 10}); !errors.Is(err, ErrWindowTooLarge) {
		t.Fatalf("DecodeAll small MaxWindow: got %v, want ErrWindowTooLarge", err)
	}
	dec, _ := NewReader(bytes.NewReader(comp), DecodeOptions{MaxWindow: 512 << 10})
	if _, err := io.ReadAll(dec); !errors.Is(err, ErrWindowTooLarge) {
		t.Fatalf("stream small MaxWindow: got %v, want ErrWindowTooLarge", err)
	}
	got, err := DecodeAll(comp, nil, DecodeOptions{MaxWindow: 1 << 20})
	if err != nil || !bytes.Equal(got, raw) {
		t.Fatalf("MaxWindow=1MiB: err=%v len=%d", err, len(got))
	}

	// EncodeAll shrinks the window to the next power of two >= len(src).
	frame := encodeTestFrame(t, raw, EncodeOptions{})
	if _, err := DecodeAll(frame, nil, DecodeOptions{MaxWindow: 262143}); !errors.Is(err, ErrWindowTooLarge) {
		t.Fatalf("frame window: got %v, want ErrWindowTooLarge", err)
	}
	if got, err := DecodeAll(frame, nil, DecodeOptions{MaxWindow: 262144}); err != nil || !bytes.Equal(got, raw) {
		t.Fatalf("frame at exact window: err=%v", err)
	}

	// Default MaxWindow (128 MiB) rejects a frame declaring a 2^41 window.
	huge := []byte{0x28, 0xb5, 0x2f, 0xfd, 0x00, 0xf8, 0x01, 0x00, 0x00}
	if _, err := DecodeAll(huge, nil, DecodeOptions{}); !errors.Is(err, ErrWindowTooLarge) {
		t.Fatalf("huge window: got %v, want ErrWindowTooLarge", err)
	}
	// Single-segment frame whose 8-byte FCS implies a 4 GiB window.
	ss := []byte{0x28, 0xb5, 0x2f, 0xfd, 0xE0, 0, 0, 0, 0, 1, 0, 0, 0}
	if _, err := DecodeAll(ss, nil, DecodeOptions{}); !errors.Is(err, ErrWindowTooLarge) {
		t.Fatalf("huge single-segment: got %v, want ErrWindowTooLarge", err)
	}
	// With a big enough MaxWindow the same frame fails on the memory limit.
	if _, err := DecodeAll(ss, nil, DecodeOptions{MaxWindow: 1 << 40, MaxMemory: 1 << 20}); !errors.Is(err, ErrSizeExceeded) {
		t.Fatalf("huge single-segment with MaxMemory: got %v, want ErrSizeExceeded", err)
	}
}

func TestMaxMemoryAndSizeLimit(t *testing.T) {
	raw := readTestFile(t, "raw_text.bin")
	comp := readTestFile(t, "zstd_text_default.zst") // single segment with content size
	if _, err := DecodeAll(comp, nil, DecodeOptions{MaxMemory: uint64(len(raw) - 1)}); !errors.Is(err, ErrSizeExceeded) {
		t.Fatalf("DecodeAll below content size: got %v, want ErrSizeExceeded", err)
	}
	got, err := DecodeAll(comp, nil, DecodeOptions{MaxMemory: uint64(len(raw))})
	if err != nil || !bytes.Equal(got, raw) {
		t.Fatalf("DecodeAll exact MaxMemory: err=%v", err)
	}

	// Frames without Frame_Content_Size must be capped while decoding.
	noFCS := encodeTestFrame(t, raw, EncodeOptions{})
	if _, err := DecodeAll(noFCS, nil, DecodeOptions{MaxMemory: 1000}); !errors.Is(err, ErrSizeExceeded) {
		t.Fatalf("no-FCS frame over limit: got %v, want ErrSizeExceeded", err)
	}
	if got, err := DecodeAll(noFCS, nil, DecodeOptions{MaxMemory: uint64(len(raw))}); err != nil || !bytes.Equal(got, raw) {
		t.Fatalf("no-FCS frame exact limit: err=%v", err)
	}

	// Two concatenated frames: the second one exceeds the remaining budget.
	two := append(append([]byte{}, noFCS...), noFCS...)
	if _, err := DecodeAll(two, nil, DecodeOptions{MaxMemory: uint64(len(raw) + 10)}); !errors.Is(err, ErrSizeExceeded) {
		t.Fatalf("two frames over limit: got %v, want ErrSizeExceeded", err)
	}
	if got, err := DecodeAll(two, nil, DecodeOptions{MaxMemory: uint64(2 * len(raw))}); err != nil || !bytes.Equal(got, append(append([]byte{}, raw...), raw...)) {
		t.Fatalf("two frames exact limit: err=%v", err)
	}

	// LowMem decoder behaves identically.
	got, err = DecodeAll(comp, nil, DecodeOptions{LowMem: true, MaxMemory: uint64(len(raw))})
	if err != nil || !bytes.Equal(got, raw) {
		t.Fatalf("LowMem decode failed: %v", err)
	}
}

func TestStreamingMaxMemoryBoundsWindow(t *testing.T) {
	// prefix (100 KiB) + filler (28 KiB) + prefix again.  The second block
	// references data from the first block at a distance of 128 KiB.
	rng := newTestRand(11)
	prefix := make([]byte, 100<<10)
	rng.Read(prefix)
	filler := make([]byte, 28<<10)
	rng.Read(filler)
	data := append(append(append([]byte{}, prefix...), filler...), prefix...)
	frame := encodeTestFrame(t, data, EncodeOptions{WindowSize: 1 << 20})

	// With MaxMemory=8 KiB the streaming decoder cannot retain 128 KiB of
	// history, so the back-reference fails without unbounded allocation.
	dec, _ := NewReader(bytes.NewReader(frame), DecodeOptions{MaxMemory: 8 << 10})
	if _, err := io.ReadAll(dec); !errors.Is(err, ErrWindowTooLarge) {
		t.Fatalf("stream with tiny MaxMemory: got %v, want ErrWindowTooLarge", err)
	}
	// DecodeAll enforces MaxMemory as an output limit.
	if _, err := DecodeAll(frame, nil, DecodeOptions{MaxMemory: 8 << 10}); !errors.Is(err, ErrSizeExceeded) {
		t.Fatalf("DecodeAll with tiny MaxMemory: got %v, want ErrSizeExceeded", err)
	}
	// Enough memory: both paths decode correctly.
	dec2, _ := NewReader(bytes.NewReader(frame), DecodeOptions{MaxMemory: 512 << 10})
	got, err := io.ReadAll(dec2)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("stream with sufficient MaxMemory: err=%v len=%d", err, len(got))
	}
	got, err = DecodeAll(frame, nil, DecodeOptions{})
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("DecodeAll: err=%v len=%d", err, len(got))
	}
}

func TestSkippableAndConcatenated(t *testing.T) {
	text := readTestFile(t, "raw_text.bin")
	small := readTestFile(t, "raw_small.bin")
	f1 := readTestFile(t, "zstd_text_default.zst")
	f2 := readTestFile(t, "zstd_small_fast.zst")
	f3 := encodeTestFrame(t, []byte("third frame, made by our encoder"), EncodeOptions{})
	skippable := func(payload []byte) []byte {
		out := []byte{0x50, 0x2a, 0x4d, 0x18}
		var sz [4]byte
		binary.LittleEndian.PutUint32(sz[:], uint32(len(payload)))
		out = append(out, sz[:]...)
		return append(out, payload...)
	}
	var stream []byte
	stream = append(stream, skippable([]byte("meta"))...)
	stream = append(stream, f1...)
	stream = append(stream, skippable(nil)...)
	stream = append(stream, f2...)
	stream = append(stream, f3...)
	stream = append(stream, skippable(bytes.Repeat([]byte{1, 2, 3, 4}, 100))...)
	want := append(append(append([]byte{}, text...), small...), []byte("third frame, made by our encoder")...)

	got, err := DecodeAll(stream, nil, DecodeOptions{})
	if err != nil {
		t.Fatalf("DecodeAll: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("DecodeAll mismatch (got %d want %d)", len(got), len(want))
	}
	dec, _ := NewReader(bytes.NewReader(stream), DecodeOptions{})
	got, err = io.ReadAll(dec)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("streaming: err=%v len=%d", err, len(got))
	}
	// Truncated skippable payload must be rejected.
	bad := skippable([]byte("abcdef"))
	bad = append(bad, f2...)
	if _, err := DecodeAll(bad[:10], nil, DecodeOptions{}); err == nil {
		t.Fatalf("truncated skippable frame accepted")
	}
}

func TestHandCraftedFrames(t *testing.T) {
	magic := []byte{0x28, 0xb5, 0x2f, 0xfd}
	cat := func(parts ...[]byte) []byte {
		var out []byte
		for _, p := range parts {
			out = append(out, p...)
		}
		return out
	}
	checksum := func(b []byte) []byte {
		var c [4]byte
		binary.LittleEndian.PutUint32(c[:], uint32(xxh64Sum(b)))
		return c[:]
	}
	hello := []byte("hello")

	// Raw block, no checksum, no FCS.
	rawNoCS := cat(magic, []byte{0x00, 0x50}, rawBlockHeader(5, true), hello)
	// Raw block with checksum.
	rawCS := cat(magic, []byte{0x04, 0x50}, rawBlockHeader(5, true), hello, checksum(hello))
	// Raw block with wrong checksum.
	rawBadCS := append(append([]byte{}, rawCS[:len(rawCS)-1]...), rawCS[len(rawCS)-1]^1)
	// RLE block: 300 repetitions of 'x' with a 1 KiB window.
	rle := cat(magic, []byte{0x00, 0x00, byte(((300 << 3) | 3) & 0xff), byte((300 << 3) >> 8), 0, 'x'})
	// Unused bit set (must be ignored, not rejected).
	unused := cat(magic, []byte{0x10, 0x50}, rawBlockHeader(5, true), hello)
	// Single segment with 1-byte FCS.
	ssOK := cat(magic, []byte{0x20, 0x05}, rawBlockHeader(5, true), hello)
	ssMismatch := cat(magic, []byte{0x20, 0x06}, rawBlockHeader(5, true), hello)
	ssEmpty := cat(magic, []byte{0x20, 0x00}, rawBlockHeader(0, true))
	// Single segment with 8-byte FCS.
	ss8OK := cat(magic, []byte{0xE0, 5, 0, 0, 0, 0, 0, 0, 0}, rawBlockHeader(5, true), hello)
	ss8Mismatch := cat(magic, []byte{0xE0, 6, 0, 0, 0, 0, 0, 0, 0}, rawBlockHeader(5, true), hello)
	// Dictionary ID field present with value zero (flag 3 => 4 bytes).
	dictZero := cat(magic, []byte{0x03, 0x50, 0, 0, 0, 0}, rawBlockHeader(5, true), hello)
	// Dictionary ID non-zero: must be rejected with a clear error.
	dictNonZero := cat(magic, []byte{0x01, 0x50, 0x07}, rawBlockHeader(5, true), hello)
	// Reserved FHD bit set.
	reservedFHD := cat(magic, []byte{0x08, 0x50}, rawBlockHeader(5, true), hello)
	// Reserved block type 3.
	badBlockType := cat(magic, []byte{0x00, 0x50}, []byte{0x07, 0x00, 0x00})
	// Raw block larger than the 1 KiB window (1025 > 1024).
	tooBig := cat(magic, []byte{0x00, 0x00}, rawBlockHeader(1025, true), make([]byte, 1025))
	// Raw block exactly equal to the 1 KiB window.
	exactWin := cat(magic, []byte{0x00, 0x00}, rawBlockHeader(1024, true), make([]byte, 1024))
	// 2-byte FCS field encodes size-256.  FHD 0x40: fcsFlag=1, no single segment.
	fcs2OK := cat(magic, []byte{0x40, 0x50, 0x00, 0x00}, rawBlockHeader(256, true), make([]byte, 256))
	fcs2Bad := cat(magic, []byte{0x40, 0x50, 0x00, 0x00}, rawBlockHeader(5, true), hello)
	// Empty non-last block followed by a last raw block.
	twoBlocks := cat(magic, []byte{0x00, 0x50}, rawBlockHeader(0, false), rawBlockHeader(2, true), []byte("hi"))
	// Truncated block content.
	truncatedBlock := cat(magic, []byte{0x00, 0x50}, rawBlockHeader(5, true), []byte("hel"))
	// Trailing garbage after a complete frame.
	trailing := cat(rawNoCS, []byte{0xde, 0xad, 0xbe, 0xef})

	cases := []struct {
		name    string
		in      []byte
		want    []byte
		wantErr bool
		isErr   error
	}{
		{"raw no checksum", rawNoCS, hello, false, nil},
		{"raw checksum", rawCS, hello, false, nil},
		{"raw bad checksum", rawBadCS, nil, true, nil},
		{"rle block", rle, bytes.Repeat([]byte{'x'}, 300), false, nil},
		{"unused bit ignored", unused, hello, false, nil},
		{"single segment ok", ssOK, hello, false, nil},
		{"single segment mismatch", ssMismatch, nil, true, nil},
		{"single segment empty", ssEmpty, nil, false, nil},
		{"single segment 8-byte fcs ok", ss8OK, hello, false, nil},
		{"single segment 8-byte fcs mismatch", ss8Mismatch, nil, true, nil},
		{"dict id zero", dictZero, hello, false, nil},
		{"dict id nonzero", dictNonZero, nil, true, nil},
		{"reserved fhd bit", reservedFHD, nil, true, nil},
		{"reserved block type", badBlockType, nil, true, nil},
		{"raw block too big", tooBig, nil, true, nil},
		{"raw block exact window", exactWin, make([]byte, 1024), false, nil},
		{"two-byte fcs ok", fcs2OK, make([]byte, 256), false, nil},
		{"two-byte fcs mismatch", fcs2Bad, nil, true, nil},
		{"empty non-last block", twoBlocks, []byte("hi"), false, nil},
		{"truncated block content", truncatedBlock, nil, true, nil},
		{"trailing garbage", trailing, nil, true, nil},
	}
	for _, c := range cases {
		got, err := DecodeAll(c.in, nil, DecodeOptions{})
		if c.wantErr {
			if err == nil {
				t.Errorf("%s: expected error, got %d bytes", c.name, len(got))
			}
			if c.isErr != nil && !errors.Is(err, c.isErr) {
				t.Errorf("%s: got error %v, want %v", c.name, err, c.isErr)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: unexpected error: %v", c.name, err)
			continue
		}
		if !bytes.Equal(got, c.want) {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
		// Streaming path must agree.
		dec, err := NewReader(bytes.NewReader(c.in), DecodeOptions{})
		if err != nil {
			t.Errorf("%s: NewReader: %v", c.name, err)
			continue
		}
		sgot, serr := io.ReadAll(dec)
		dec.Close()
		if serr != nil || !bytes.Equal(sgot, c.want) {
			t.Errorf("%s: streaming got %q err %v, want %q", c.name, sgot, serr, c.want)
		}
	}
}

func TestCorruptTruncated(t *testing.T) {
	compressible := make([]byte, 2500)
	for i := range compressible {
		compressible[i] = byte("abcdefgh"[(i*7+i/13)%8])
	}
	hand := append([]byte{0x28, 0xb5, 0x2f, 0xfd, 0x00, 0x50}, append(rawBlockHeader(5, true), []byte("hello")...)...)
	frames := [][]byte{
		readTestFile(t, "zstd_small_default.zst"),
		hand,
		encodeTestFrame(t, compressible, EncodeOptions{}),
	}
	for fi, frame := range frames {
		for i := 1; i < len(frame); i++ {
			got, err := DecodeAll(frame[:i], nil, DecodeOptions{})
			if err == nil {
				t.Fatalf("frame %d truncated at %d/%d decoded without error (%d bytes)", fi, i, len(frame), len(got))
			}
		}
	}
	big := readTestFile(t, "zstd_text_default.zst")
	for _, n := range []int{1, 3, 4, 5, 8, 12, 100, len(big) / 2, len(big) - 5, len(big) - 4, len(big) - 1} {
		if _, err := DecodeAll(big[:n], nil, DecodeOptions{}); err == nil {
			t.Fatalf("golden text truncated at %d accepted", n)
		}
		dec, _ := NewReader(bytes.NewReader(big[:n]), DecodeOptions{})
		if _, err := io.ReadAll(dec); err == nil {
			t.Fatalf("golden text truncated at %d accepted by streaming decoder", n)
		}
	}
}

func TestCorruptBitFlips(t *testing.T) {
	small := readTestFile(t, "zstd_small_default.zst")
	pattern := make([]byte, 6000)
	for i := range pattern {
		pattern[i] = byte('a' + (i/50+i*3)%23)
	}
	compressed := encodeTestFrame(t, pattern, EncodeOptions{})
	frames := [][]byte{small, compressed, readTestFile(t, "zstd_multiframe.bin")}
	masks := []byte{0x01, 0x80, 0xff}
	for _, frame := range frames {
		for pos := 0; pos < len(frame); pos++ {
			if len(frame) > 200 && pos%3 == 1 {
				continue
			}
			for _, m := range masks {
				cor := append([]byte(nil), frame...)
				cor[pos] ^= m
				_, _ = DecodeAll(cor, nil, DecodeOptions{})
			}
		}
	}
	// For every corruption of the smallest frame, the streaming decoder must
	// agree with DecodeAll and never panic.
	for pos := 0; pos < len(small); pos++ {
		for _, m := range masks {
			cor := append([]byte(nil), small...)
			cor[pos] ^= m
			dgot, derr := DecodeAll(cor, nil, DecodeOptions{})
			dec, _ := NewReader(bytes.NewReader(cor), DecodeOptions{})
			sgot, serr := io.ReadAll(dec)
			dec.Close()
			if (derr == nil) != (serr == nil) || (derr == nil && !bytes.Equal(dgot, sgot)) {
				t.Fatalf("bitflip pos=%d mask=%#x: DecodeAll err=%v, streaming err=%v", pos, m, derr, serr)
			}
		}
	}
}

func TestCorruptRandom(t *testing.T) {
	rng := newTestRand(99)
	magic := []byte{0x28, 0xb5, 0x2f, 0xfd}
	for iter := 0; iter < 400; iter++ {
		n := rng.Intn(400) + 1
		buf := make([]byte, n)
		rng.Read(buf)
		switch iter % 4 {
		case 1:
			copy(buf, magic)
		case 2:
			if n >= 4 {
				copy(buf, magic)
			}
			if n >= 5 {
				buf[4] = byte(rng.Intn(64))
			}
			if n >= 6 {
				buf[5] = byte(rng.Intn(256))
			}
		}
		_, _ = DecodeAll(buf, nil, DecodeOptions{})
		_, _ = DecodeAll(buf, nil, DecodeOptions{MaxMemory: 4096, LowMem: true})
		dec, _ := NewReader(bytes.NewReader(buf), DecodeOptions{MaxMemory: 1 << 20})
		_, _ = io.ReadAll(dec)
		dec.Close()
	}
	valid := readTestFile(t, "zstd_mixed_best.zst")
	for iter := 0; iter < 200; iter++ {
		cor := append([]byte(nil), valid...)
		for k := 0; k < 1+rng.Intn(4); k++ {
			cor[rng.Intn(len(cor))] ^= byte(1 + rng.Intn(255))
		}
		if rng.Intn(4) == 0 {
			cor = cor[:rng.Intn(len(cor))]
		}
		_, _ = DecodeAll(cor, nil, DecodeOptions{})
		dec, _ := NewReader(bytes.NewReader(cor), DecodeOptions{})
		_, _ = io.ReadAll(dec)
		dec.Close()
	}
}

type countingReader struct {
	r io.Reader
	n int
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += n
	return n, err
}

func TestReaderIsLazy(t *testing.T) {
	var sb []byte
	for i := 0; i < 12000; i++ {
		sb = append(sb, []byte(fmt.Sprintf("line %06d: the quick brown fox jumps over the lazy dog %d\n", i, i%97))...)
	}
	frame := encodeTestFrame(t, sb, EncodeOptions{})
	if len(frame) < 40<<10 {
		t.Fatalf("unexpectedly small test frame: %d", len(frame))
	}
	cr := &countingReader{r: bytes.NewReader(frame)}
	dec, err := NewReader(cr, DecodeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if cr.n != 0 {
		t.Fatalf("NewReader consumed %d bytes", cr.n)
	}
	buf := make([]byte, 32)
	n, err := dec.Read(buf)
	if err != nil || n != 32 {
		t.Fatalf("first Read: n=%d err=%v", n, err)
	}
	if cr.n >= len(frame)/2 {
		t.Fatalf("first Read consumed %d of %d bytes; decoder is not lazy", cr.n, len(frame))
	}
	rest, err := io.ReadAll(dec)
	if err != nil {
		t.Fatal(err)
	}
	got := append(append([]byte{}, buf[:n]...), rest...)
	if !bytes.Equal(got, sb) {
		t.Fatalf("output mismatch (got %d want %d)", len(got), len(sb))
	}
	dec.Close()
}

func TestDecoderLifecycle(t *testing.T) {
	if _, err := NewReader(nil, DecodeOptions{}); err == nil {
		t.Fatal("nil reader accepted")
	}
	if _, err := NewWriter(nil, EncodeOptions{}); err == nil {
		t.Fatal("nil writer accepted")
	}
	d, err := NewDecoder(DecodeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	raw := readTestFile(t, "raw_mixed.bin")
	frame := readTestFile(t, "zstd_mixed_default.zst")
	if _, err := d.DecodeAll([]byte("not a zstd frame"), nil); err == nil {
		t.Fatal("garbage accepted")
	}
	for i := 0; i < 3; i++ {
		got, err := d.DecodeAll(frame, nil)
		if err != nil || !bytes.Equal(got, raw) {
			t.Fatalf("reuse %d: err=%v", i, err)
		}
	}
	// DecodeAll with an existing dst prefix.
	out, err := d.DecodeAll(nil, []byte("keep"))
	if err != nil || !bytes.Equal(out, []byte("keep")) {
		t.Fatalf("empty DecodeAll: %q %v", out, err)
	}

	sd, err := NewReader(bytes.NewReader(frame), DecodeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	got, err := sd.DecodeAll(frame, nil)
	if err != nil || !bytes.Equal(got, raw) {
		t.Fatalf("NewReader DecodeAll: err=%v", err)
	}
	sd.Close()
	if _, err := sd.DecodeAll(frame, nil); err == nil {
		t.Fatal("DecodeAll after Close succeeded")
	}
	if _, err := sd.Read(make([]byte, 4)); err == nil {
		t.Fatal("Read after Close succeeded")
	}

	rd, _ := NewReader(bytes.NewReader([]byte("garbage")), DecodeOptions{})
	if _, err := io.ReadAll(rd); err == nil {
		t.Fatal("garbage stream accepted")
	}
	if _, err := rd.Read(make([]byte, 4)); err == nil {
		t.Fatal("expected sticky error")
	}
	if err := rd.Close(); err != nil {
		t.Fatal(err)
	}
	if err := rd.Close(); err != nil {
		t.Fatal(err)
	}

	ed, _ := NewReader(bytes.NewReader(nil), DecodeOptions{})
	out, err = io.ReadAll(ed)
	if err != nil || len(out) != 0 {
		t.Fatalf("empty stream: %v %d", err, len(out))
	}
	ed.Close()

	// Decoder created by NewDecoder has no input stream: Read reports EOF.
	nd, _ := NewDecoder(DecodeOptions{})
	if n, err := nd.Read(make([]byte, 4)); n != 0 || err != io.EOF {
		t.Fatalf("Read on NewDecoder: n=%d err=%v", n, err)
	}
	nd.Close()
}

func TestGoldenWithLowMem(t *testing.T) {
	for _, name := range fixtureNames {
		raw := readTestFile(t, "raw_"+name+".bin")
		for _, lvl := range fixtureLevels {
			fn := "zstd_" + name + "_" + lvl + ".zst"
			comp := readTestFile(t, fn)
			got, err := DecodeAll(comp, nil, DecodeOptions{LowMem: true, MaxMemory: uint64(len(raw))})
			if err != nil || !bytes.Equal(got, raw) {
				t.Fatalf("%s: LowMem decode failed: %v", fn, err)
			}
			if _, err := DecodeAll(comp, nil, DecodeOptions{LowMem: true, MaxMemory: uint64(len(raw) - 1)}); !errors.Is(err, ErrSizeExceeded) {
				t.Fatalf("%s: expected ErrSizeExceeded, got %v", fn, err)
			}
		}
	}
}

func TestDecodeSeqCount(t *testing.T) {
	cases := []struct {
		in   []byte
		want int
		pos  int
	}{
		{[]byte{0}, 0, 1},
		{[]byte{1}, 1, 1},
		{[]byte{127}, 127, 1},
		{[]byte{128, 128}, 128, 2},
		{[]byte{128, 255}, 255, 2},
		{[]byte{129, 44}, 300, 2},
		{[]byte{254, 255}, 32511, 2},
		{[]byte{255, 0, 0}, 32512, 3},
		{[]byte{255, 255, 255}, 98047, 3},
	}
	for _, c := range cases {
		got, pos, err := decodeSeqCount(c.in)
		if err != nil || got != c.want || pos != c.pos {
			t.Errorf("decodeSeqCount(%v) = %d,%d,%v; want %d,%d,nil", c.in, got, pos, err, c.want, c.pos)
		}
	}
	for _, bad := range [][]byte{nil, {128}, {255}, {255, 1}} {
		if _, _, err := decodeSeqCount(bad); err == nil {
			t.Errorf("decodeSeqCount(%v) accepted truncated input", bad)
		}
	}
}
func TestHandCraftedHuffmanAndLiterals(t *testing.T) {
	magic := []byte{0x28, 0xb5, 0x2f, 0xfd}
	// Hand-built compressed block with a direct 4-bit Huffman weight table:
	// tree header 0x83, weights [2,2,2,2] (symbol 4 gets deduced weight 4),
	// stream coding literals 0,1,2,3 ("ABCD") with codes 000,001,010,011.
	litBlock := []byte{
		0x42, 0x40, 0x01, // compressed literals, format 0: regen=4, compSize=5
		0x83, 0x22, 0x22, // direct Huffman weights
		0x53, 0x10, // Huffman stream
		0x00, // zero sequences
	}
	blkHdr := func(typ, size int, last bool) []byte {
		v := uint32(size)<<3 | uint32(typ)<<1
		if last {
			v |= 1
		}
		return []byte{byte(v), byte(v >> 8), byte(v >> 16)}
	}
	hdr := []byte{0x00, 0x50} // FHD: no FCS, no checksum; 1 MiB window
	frame1 := cat(magic, hdr, blkHdr(2, len(litBlock), true), litBlock)
	got, err := DecodeAll(frame1, nil, DecodeOptions{})
	if err != nil || string(got) != "\x00\x01\x02\x03" {
		t.Fatalf("direct Huffman weights frame: got %q err %v", got, err)
	}

	// Treeless literals block reusing the previous Huffman table.
	treeLess := []byte{
		0x43, 0x80, 0x00, // treeless literals, format 0: regen=4, compSize=2
		0x53, 0x10, // Huffman stream only
		0x00,
	}
	frame2 := cat(magic, hdr, blkHdr(2, len(litBlock), false), litBlock, blkHdr(2, len(treeLess), true), treeLess)
	dec, _ := NewReader(bytes.NewReader(frame2), DecodeOptions{})
	got, err = io.ReadAll(dec)
	dec.Close()
	if err != nil || string(got) != "\x00\x01\x02\x03\x00\x01\x02\x03" {
		t.Fatalf("treeless literals frame: got %q err %v", got, err)
	}

	// RLE literals: type 1, one-byte header (len 5), content 'x', zero sequences.
	rleLit := cat([]byte{0x29, 'x'}, []byte{0x00})
	frame3 := cat(magic, hdr, blkHdr(2, len(rleLit), true), rleLit)
	got, err = DecodeAll(frame3, nil, DecodeOptions{})
	if err != nil || string(got) != "xxxxx" {
		t.Fatalf("RLE literals frame: got %q err %v", got, err)
	}

	// Treeless literals in the first compressed block must fail.
	bad := cat(magic, hdr, blkHdr(2, len(treeLess), true), treeLess)
	if _, err := DecodeAll(bad, nil, DecodeOptions{}); err == nil {
		t.Fatal("treeless literals without previous table accepted")
	}
	// Compressed literals with a truncated Huffman stream must fail.
	trunc := cat(magic, hdr, blkHdr(2, 6, true), []byte{0x42, 0x40, 0x01, 0x83, 0x22, 0x22})
	if _, err := DecodeAll(trunc, nil, DecodeOptions{}); err == nil {
		t.Fatal("truncated compressed literals accepted")
	}
}

// TestDecodeExtraGolden decodes additional real-encoder frames stored in
// testdata/extra (4-stream Huffman literals, 5-byte literal headers, direct
// and FSE-compressed weights, small streaming windows with flushes, frames
// without checksums, raw-heavy data).
func TestDecodeExtraGolden(t *testing.T) {
	dir := filepath.Join("testdata", "extra")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read extra testdata: %v", err)
	}
	count := 0
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".zst") {
			continue
		}
		count++
		base := strings.TrimSuffix(e.Name(), ".zst")
		comp, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(filepath.Join(dir, base+".raw"))
		if err != nil {
			t.Fatal(err)
		}
		got, err := DecodeAll(comp, nil, DecodeOptions{})
		if err != nil {
			t.Errorf("%s: DecodeAll: %v", base, err)
			continue
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s: DecodeAll mismatch (got %d bytes, want %d)", base, len(got), len(want))
		}
		dec, err := NewReader(bytes.NewReader(comp), DecodeOptions{})
		if err != nil {
			t.Errorf("%s: NewReader: %v", base, err)
			continue
		}
		got2, err := io.ReadAll(dec)
		dec.Close()
		if err != nil {
			t.Errorf("%s: streaming: %v", base, err)
			continue
		}
		if !bytes.Equal(got2, want) {
			t.Errorf("%s: streaming mismatch (got %d bytes, want %d)", base, len(got2), len(want))
		}
	}
	if count < 4 {
		t.Fatalf("expected extra golden fixtures, found %d", count)
	}
}
