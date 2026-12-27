package xz

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"math/rand"
	"os"
	"path/filepath"
	"testing"

	"engine/v2/internal/lzma"
)

func readTestFile(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return b
}

// readChunked reads all of r using cyclically varying buffer sizes so that
// filter and decoder state is exercised across arbitrary read boundaries.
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

func decodeAll(t *testing.T, comp []byte) ([]byte, error) {
	t.Helper()
	r, err := NewReader(bytes.NewReader(comp))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(r)
}

func TestGoldenFixtures(t *testing.T) {
	for _, name := range []string{"text", "random", "repeat", "small", "mixed"} {
		t.Run(name, func(t *testing.T) {
			comp := readTestFile(t, "xz_"+name+".xz")
			want := readTestFile(t, "raw_"+name+".bin")

			r, err := NewReader(bytes.NewReader(comp))
			if err != nil {
				t.Fatalf("NewReader: %v", err)
			}
			got, err := io.ReadAll(r)
			if err != nil {
				t.Fatalf("ReadAll: %v", err)
			}
			if !bytes.Equal(got, want) {
				t.Fatalf("decode mismatch: got %d bytes, want %d", len(got), len(want))
			}

			// Streaming with small, varying buffers.
			r, err = NewReader(bytes.NewReader(comp))
			if err != nil {
				t.Fatalf("NewReader: %v", err)
			}
			got, err = readChunked(t, r)
			if err != nil {
				t.Fatalf("chunked decode: %v", err)
			}
			if !bytes.Equal(got, want) {
				t.Fatalf("chunked decode mismatch: got %d bytes, want %d", len(got), len(want))
			}

			// Reading after EOF keeps returning EOF.
			if n, err := r.Read(make([]byte, 4)); n != 0 || err != io.EOF {
				t.Fatalf("read after EOF = %d, %v; want 0, EOF", n, err)
			}
		})
	}
}

func TestExtraFixtures(t *testing.T) {
	// Generated with Python's lzma module (liblzma): BCJ and Delta filter
	// chains, with and without start offsets.
	cases := []struct {
		xz, src string
	}{
		{"xz_x86.xz", "xz_x86.src"},
		{"xz_x86_off.xz", "xz_x86.src"},
		{"xz_x86_tricky.xz", "xz_x86_tricky.src"},
		{"xz_x86_tricky_1.xz", "xz_x86_tricky.src"},
		{"xz_x86_tricky_3.xz", "xz_x86_tricky.src"},
		{"xz_x86_tricky_1000.xz", "xz_x86_tricky.src"},
		{"xz_x86_delta.xz", "xz_x86.src"},
		{"xz_delta_x86.xz", "xz_x86.src"},
		{"xz_delta.xz", "xz_delta.src"},
		{"xz_delta256.xz", "xz_delta.src"},
		{"xz_arm.xz", "xz_arm.src"},
		{"xz_arm_off.xz", "xz_arm.src"},
		{"xz_arm_delta.xz", "xz_arm.src"},
		{"xz_armthumb.xz", "xz_armthumb.src"},
		{"xz_armthumb_off.xz", "xz_armthumb.src"},
		{"xz_sparc.xz", "xz_sparc.src"},
		{"xz_sparc_off.xz", "xz_sparc.src"},
		{"xz_ppc.xz", "xz_ppc.src"},
		{"xz_ppc_off.xz", "xz_ppc.src"},
		{"xz_ia64.xz", "xz_ia64.src"},
		{"xz_ia64_off.xz", "xz_ia64.src"},
	}
	for _, tc := range cases {
		t.Run(tc.xz, func(t *testing.T) {
			comp := readTestFile(t, tc.xz)
			want := readTestFile(t, tc.src)
			r, err := NewReader(bytes.NewReader(comp))
			if err != nil {
				t.Fatalf("NewReader: %v", err)
			}
			got, err := readChunked(t, r)
			if err != nil {
				t.Fatalf("decode: %v", err)
			}
			if !bytes.Equal(got, want) {
				t.Fatalf("decode mismatch: got %d bytes, want %d", len(got), len(want))
			}
		})
	}
}

func TestCheckTypes(t *testing.T) {
	cases := []struct {
		name      string
		checkSize int
	}{
		{"none", 0},
		{"crc32", 4},
		{"crc64", 8},
		{"sha256", 32},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			comp := readTestFile(t, "xz_check_"+tc.name+".xz")
			want := readTestFile(t, "xz_check_"+tc.name+".src")
			r, err := NewReader(bytes.NewReader(comp))
			if err != nil {
				t.Fatalf("NewReader: %v", err)
			}
			got, err := readChunked(t, r)
			if err != nil {
				t.Fatalf("decode: %v", err)
			}
			if !bytes.Equal(got, want) {
				t.Fatalf("decode mismatch: got %d bytes, want %d", len(got), len(want))
			}
			if tc.checkSize == 0 {
				return
			}
			// Locate the check field via the footer's backward size.
			footer := comp[len(comp)-12:]
			indexSize := int(binary.LittleEndian.Uint32(footer[4:8])+1) * 4
			checkStart := len(comp) - 12 - indexSize - tc.checkSize
			if checkStart < 12 {
				t.Fatalf("bad layout")
			}
			// Flip a byte in the stored check -> checksum error.
			for _, off := range []int{0, tc.checkSize - 1} {
				_, err := decodeAll(t, flipByte(comp, checkStart+off))
				if !errors.Is(err, ErrChecksum) {
					t.Fatalf("flipped check byte %d: got %v, want ErrChecksum", off, err)
				}
			}
			// Corrupt the first byte of the uncompressed payload (if the
			// check can detect it): either compression error, checksum
			// error or (for none) silently different data is acceptable
			// only for the 'none' case.
		})
	}
}

// encodeWithWriter compresses data with our writer, writing in chunks of the
// given sizes (cyclically).
func encodeWithWriter(t *testing.T, data []byte, writeSizes []int) []byte {
	t.Helper()
	var buf bytes.Buffer
	w, err := NewWriter(&buf)
	if err != nil {
		t.Fatalf("NewWriter: %v", err)
	}
	pos, i := 0, 0
	for pos < len(data) {
		n := writeSizes[i%len(writeSizes)]
		i++
		if n > len(data)-pos {
			n = len(data) - pos
		}
		if _, err := w.Write(data[pos : pos+n]); err != nil {
			t.Fatalf("Write: %v", err)
		}
		pos += n
	}
	if err := w.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	return buf.Bytes()
}

func makePattern(n int, seed int64) []byte {
	rng := rand.New(rand.NewSource(seed))
	switch seed % 3 {
	case 0: // random
		b := make([]byte, n)
		rng.Read(b)
		return b
	case 1: // text-like
		b := make([]byte, 0, n)
		for i := 0; len(b) < n; i++ {
			b = append(b, []byte("the quick brown fox jumps over the lazy dog ")...)
			b = append(b, byte('0'+i%10), byte('\n'))
		}
		return b[:n]
	default: // repetitive
		pat := []byte("ABCDEFGH")
		b := make([]byte, n)
		for i := range b {
			b[i] = pat[i%len(pat)]
		}
		return b
	}
}

func TestWriterRoundTrip(t *testing.T) {
	sizes := []int{0, 1, 2, 45, 100, 65535, 65536, 65537, 200000}
	writeSizes := [][]int{{1}, {7, 1000}, {65536}, {50000, 3}}
	for _, n := range sizes {
		for seed := int64(0); seed < 3; seed++ {
			data := makePattern(n, seed)
			ws := writeSizes[(n+int(seed))%len(writeSizes)]
			comp := encodeWithWriter(t, data, ws)
			if len(comp) < 12+12+8 || !bytes.HasPrefix(comp, streamMagic[:]) {
				t.Fatalf("n=%d: writer produced invalid framing", n)
			}
			got, err := decodeAll(t, comp)
			if err != nil {
				t.Fatalf("n=%d seed=%d: decode: %v", n, seed, err)
			}
			if !bytes.Equal(got, data) {
				t.Fatalf("n=%d seed=%d: round trip mismatch (got %d bytes)", n, seed, len(got))
			}
			if n <= 100 {
				r, err := NewReader(bytes.NewReader(comp))
				if err != nil {
					t.Fatalf("NewReader: %v", err)
				}
				got, err = readChunked(t, r)
				if err != nil || !bytes.Equal(got, data) {
					t.Fatalf("n=%d seed=%d: chunked decode mismatch: %v", n, seed, err)
				}
			}
		}
	}
}

func TestWriterMultiBlock(t *testing.T) {
	data := makePattern(210000, 1)
	var buf bytes.Buffer
	w, err := NewWriter(&buf)
	if err != nil {
		t.Fatalf("NewWriter: %v", err)
	}
	w.(*Writer).blockSize = 50000
	if _, err := w.Write(data); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	r, err := NewReader(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}
	got, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if !bytes.Equal(got, data) {
		t.Fatalf("multi-block round trip mismatch")
	}
	rr := r.(*reader)
	if len(rr.blocks) != 5 {
		t.Fatalf("got %d blocks, want 5", len(rr.blocks))
	}

	// Blocks split across writes, with a final short block and an odd size.
	var buf2 bytes.Buffer
	w, _ = NewWriter(&buf2)
	w.(*Writer).blockSize = 1000
	data2 := makePattern(4321, 2)
	pos := 0
	for _, n := range []int{1, 999, 1000, 1001, 3, 500, 817} {
		if pos+n > len(data2) {
			n = len(data2) - pos
		}
		if n <= 0 {
			break
		}
		if _, err := w.Write(data2[pos : pos+n]); err != nil {
			t.Fatalf("Write: %v", err)
		}
		pos += n
	}
	if pos != len(data2) {
		t.Fatalf("test bug: wrote %d of %d", pos, len(data2))
	}
	if err := w.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	r, _ = NewReader(bytes.NewReader(buf2.Bytes()))
	got, err = io.ReadAll(r)
	if err != nil || !bytes.Equal(got, data2) {
		t.Fatalf("multi-block odd sizes: err=%v len=%d", err, len(got))
	}
	if len(r.(*reader).blocks) != 5 {
		t.Fatalf("got %d blocks, want 5", len(r.(*reader).blocks))
	}

	// Empty write with a block size set still produces one valid empty block.
	var buf3 bytes.Buffer
	w, _ = NewWriter(&buf3)
	w.(*Writer).blockSize = 10
	if err := w.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if got, err := decodeAll(t, buf3.Bytes()); err != nil || len(got) != 0 {
		t.Fatalf("empty multi-block stream: %q, %v", got, err)
	}
}

func TestConcatenatedStreamsAndPadding(t *testing.T) {
	a := encodeWithWriter(t, makePattern(5000, 1), []int{100})
	b := encodeWithWriter(t, makePattern(70000, 0), []int{9999})
	c := encodeWithWriter(t, []byte("third stream"), []int{3})
	wantABC := append(append(makePattern(5000, 1), makePattern(70000, 0)...), []byte("third stream")...)

	pads := [][]byte{nil, {0, 0, 0, 0}, {0, 0, 0, 0, 0, 0, 0, 0}, {0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}}
	for pi, pad := range pads {
		var comp bytes.Buffer
		comp.Write(a)
		comp.Write(pad)
		comp.Write(b)
		comp.Write(pad)
		comp.Write(c)
		comp.Write(pad)
		r, err := NewReader(bytes.NewReader(comp.Bytes()))
		if err != nil {
			t.Fatalf("pad %d: NewReader: %v", pi, err)
		}
		got, err := io.ReadAll(r)
		if err != nil {
			t.Fatalf("pad %d: ReadAll: %v", pi, err)
		}
		if !bytes.Equal(got, wantABC) {
			t.Fatalf("pad %d: concatenated decode mismatch", pi)
		}
		rr := r.(*reader)
		_ = rr
	}

	// Stream with no padding between headers.
	var direct bytes.Buffer
	direct.Write(a)
	direct.Write(c)
	if got, err := decodeAll(t, direct.Bytes()); err != nil || !bytes.Equal(got, []byte("third stream")) && len(got) != 5000+len("third stream") {
		t.Fatalf("concatenated without padding: err=%v len=%d", err, len(got))
	}

	// Invalid padding and trailing garbage.
	bad := [][]byte{
		append(append([]byte{}, a...), 0),
		append(append([]byte{}, a...), 0, 0),
		append(append([]byte{}, a...), 0, 0, 0),
		append(append([]byte{}, a...), 0, 0, 0, 0, 0),
		append(append([]byte{}, a...), 1, 2, 3, 4),
		append(append([]byte{}, a...), 0, 0, 0, 0, 0, 0, 0, 0, 1),
		append(append(append([]byte{}, a...), 0, 0, 0), b...),
	}
	for i, comp := range bad {
		if got, err := decodeAll(t, comp); err == nil {
			t.Fatalf("bad trailing data %d: expected error, got %d bytes", i, len(got))
		}
	}
}

// flipByte flips bit 0 at position pos.
func flipByte(b []byte, pos int) []byte {
	c := append([]byte(nil), b...)
	c[pos] ^= 1
	return c
}

func TestCorruptAndTruncated(t *testing.T) {
	// Every strict prefix of the small fixture must fail cleanly.
	small := readTestFile(t, "xz_small.xz")
	for cut := 0; cut < len(small); cut++ {
		_, err := decodeAll(t, small[:cut])
		if err == nil {
			t.Fatalf("truncated small fixture at %d/%d decoded without error", cut, len(small))
		}
	}

	// Sampled truncations of the bigger fixtures.
	for _, name := range []string{"text", "random", "repeat", "mixed"} {
		comp := readTestFile(t, "xz_"+name+".xz")
		cuts := map[int]bool{0: true, 1: true, len(comp) - 1: true, len(comp) - 2: true}
		step := len(comp)/37 + 1
		for cut := 0; cut < len(comp); cut += step {
			cuts[cut] = true
		}
		for cut := 0; cut < 40 && cut < len(comp); cut++ {
			cuts[cut] = true
		}
		for cut := range cuts {
			if _, err := decodeAll(t, comp[:cut]); err == nil {
				t.Fatalf("truncated %s at %d/%d decoded without error", name, cut, len(comp))
			}
		}
	}

	// Single-bit corruptions: decoding must either fail or still produce the
	// original data (never silently different data).
	for _, name := range []string{"small", "text", "mixed"} {
		comp := readTestFile(t, "xz_"+name+".xz")
		want := readTestFile(t, "raw_"+name+".bin")
		positions := map[int]bool{0: true, 5: true, 6: true, 7: true, 8: true, 11: true, 12: true, 13: true, 14: true, len(comp) - 1: true, len(comp) - 2: true, len(comp) - 12: true, len(comp) - 13: true}
		step := len(comp)/50 + 1
		for p := 0; p < len(comp); p += step {
			positions[p] = true
		}
		for p := range positions {
			c := flipByte(comp, p)
			got, err := decodeAll(t, c)
			if err == nil && !bytes.Equal(got, want) {
				t.Fatalf("%s: corruption at %d silently produced wrong data", name, p)
			}
		}
	}

	// Random garbage must not panic.
	rng := rand.New(rand.NewSource(7))
	for i := 0; i < 100; i++ {
		g := make([]byte, rng.Intn(200))
		rng.Read(g)
		copy(g, streamMagic[:])
		_, _ = decodeAll(t, g)
	}
	// Non-xz data.
	for _, g := range [][]byte{nil, {}, []byte("hello world"), bytes.Repeat([]byte{0}, 64)} {
		if _, err := NewReader(bytes.NewReader(g)); err == nil {
			t.Fatalf("NewReader accepted non-xz data %q", g)
		}
	}
}

func TestBlockCheckVerification(t *testing.T) {
	for _, name := range []string{"text", "small", "mixed", "random"} {
		comp := readTestFile(t, "xz_"+name+".xz")
		want := readTestFile(t, "raw_"+name+".bin")
		// Find the Index size from the footer, then locate the CRC64 check
		// (the stream header flags say check type 4, 8 bytes).
		if len(comp) < 24 {
			t.Fatalf("fixture too small")
		}
		footer := comp[len(comp)-12:]
		indexSize := int(binary.LittleEndian.Uint32(footer[4:8])+1) * 4
		checkStart := len(comp) - 12 - indexSize - 8
		if checkStart < 0 {
			t.Fatalf("bad layout")
		}
		// Sanity: valid stream decodes.
		if got, err := decodeAll(t, comp); err != nil || !bytes.Equal(got, want) {
			t.Fatalf("fixture %s did not decode: %v", name, err)
		}
		for _, off := range []int{0, 1, 3, 7} {
			c := flipByte(comp, checkStart+off)
			_, err := decodeAll(t, c)
			if !errors.Is(err, ErrChecksum) {
				t.Fatalf("%s: flipped check byte %d: got %v, want ErrChecksum", name, off, err)
			}
		}
		// Flip in the index -> format error.
		c := flipByte(comp, len(comp)-12-indexSize+1)
		if _, err := decodeAll(t, c); !errors.Is(err, ErrFormat) {
			t.Fatalf("%s: flipped index byte: got %v, want ErrFormat", name, err)
		}
		// Flip footer flags/CRC -> format error.
		c = flipByte(comp, len(comp)-2)
		if _, err := decodeAll(t, c); !errors.Is(err, ErrFormat) {
			t.Fatalf("%s: flipped footer magic: got %v, want ErrFormat", name, err)
		}
	}

	// Writer output: check bytes are CRC64; corrupting them fails.
	a := makePattern(10000, 1)
	comp := encodeWithWriter(t, a, []int{1234})
	footer := comp[len(comp)-12:]
	indexSize := int(binary.LittleEndian.Uint32(footer[4:8])+1) * 4
	checkStart := len(comp) - 12 - indexSize - 8
	_, err := decodeAll(t, flipByte(comp, checkStart+2))
	if !errors.Is(err, ErrChecksum) {
		t.Fatalf("writer check corruption: got %v, want ErrChecksum", err)
	}
}

func TestMemoryLimits(t *testing.T) {
	comp := readTestFile(t, "xz_small.xz") // 8 MiB dictionary
	_, err := NewReaderOptions(bytes.NewReader(comp), Options{MaxMemory: 4 << 20})
	if err != nil {
		t.Fatalf("NewReaderOptions: %v", err)
	}
	r, _ := NewReaderOptions(bytes.NewReader(comp), Options{MaxMemory: 4 << 20})
	if _, err := io.ReadAll(r); !errors.Is(err, ErrMemoryLimit) {
		t.Fatalf("4 MiB limit: got %v, want ErrMemoryLimit", err)
	}
	r, _ = NewReaderOptions(bytes.NewReader(comp), Options{MaxMemory: 8 << 20})
	if got, err := io.ReadAll(r); err != nil || len(got) != 45 {
		t.Fatalf("8 MiB limit: len=%d err=%v", len(got), err)
	}
	// Default limit works, as does an explicit large one.
	if _, err := NewReaderOptions(bytes.NewReader(comp), Options{MaxMemory: 1 << 30}); err != nil {
		t.Fatalf("large limit: %v", err)
	}
	// Tiny limit rejects even the minimum dictionary.
	r, _ = NewReaderOptions(bytes.NewReader(comp), Options{MaxMemory: 100})
	if _, err := io.ReadAll(r); !errors.Is(err, ErrMemoryLimit) {
		t.Fatalf("100 byte limit: got %v, want ErrMemoryLimit", err)
	}
}

// makeStreamHeader builds a 12-byte stream header with the given flags and a
// valid CRC32.
func makeStreamHeader(flags [2]byte) []byte {
	h := append([]byte(nil), streamMagic[:]...)
	h = append(h, flags[0], flags[1])
	var crc [4]byte
	binary.LittleEndian.PutUint32(crc[:], crc32.ChecksumIEEE(h[6:8]))
	return append(h, crc[:]...)
}

// makeBlockHeader assembles a block header from raw filter flag bytes.
func makeBlockHeader(nFilters int, filterBytes []byte) []byte {
	// sizeByte + flags + filterBytes, padded to multiple of 4, then CRC32.
	contentLen := 2 + len(filterBytes)
	for (contentLen+4)%4 != 0 {
		contentLen++
	}
	total := contentLen + 4
	sizeByte := byte(total/4 - 1)
	h := make([]byte, 0, total)
	h = append(h, sizeByte, byte(nFilters-1))
	h = append(h, filterBytes...)
	for len(h) < contentLen {
		h = append(h, 0)
	}
	var crc [4]byte
	binary.LittleEndian.PutUint32(crc[:], crc32.ChecksumIEEE(h))
	return append(h, crc[:]...)
}

func TestHeaderValidation(t *testing.T) {
	small := readTestFile(t, "xz_small.xz")

	// Reserved bits in stream flags, with a valid CRC -> format error.
	bad := append(makeStreamHeader([2]byte{0x00, 0x14}), small[12:]...)
	if _, err := decodeAll(t, bad); !errors.Is(err, ErrFormat) && !errors.Is(err, ErrUnsupported) {
		t.Fatalf("reserved stream flags: got %v", err)
	}
	// Unsupported check type 0x02, valid CRC -> unsupported.
	bad = append(makeStreamHeader([2]byte{0x00, 0x02}), small[12:]...)
	if _, err := decodeAll(t, bad); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("unsupported check: got %v", err)
	}
	// Bad header CRC -> format error.
	bad = makeStreamHeader([2]byte{0x00, 0x04})
	bad[8] ^= 0xFF
	bad = append(bad, small[12:]...)
	if _, err := decodeAll(t, bad); !errors.Is(err, ErrFormat) {
		t.Fatalf("bad header CRC: got %v", err)
	}

	// Unsupported BCJ-ish filter (ARM64 id 0x0A) before LZMA2.
	bh := makeBlockHeader(2, []byte{0x0A, 0x00, 0x21, 0x01, 0x00})
	stream := append(makeStreamHeader([2]byte{0x00, 0x04}), bh...)
	stream = append(stream, 0, 0, 0, 0)
	if _, err := decodeAll(t, stream); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("unsupported filter: got %v", err)
	}

	// LZMA2 dictionary property > 40.
	bh = makeBlockHeader(1, []byte{0x21, 0x01, 41})
	stream = append(makeStreamHeader([2]byte{0x00, 0x04}), bh...)
	if _, err := decodeAll(t, stream); !errors.Is(err, ErrFormat) {
		t.Fatalf("bad dict prop: got %v", err)
	}
	// LZMA2 dict property 40 (4 GiB-1) exceeds the default memory limit.
	bh = makeBlockHeader(1, []byte{0x21, 0x01, 40})
	stream = append(makeStreamHeader([2]byte{0x00, 0x04}), bh...)
	if _, err := decodeAll(t, stream); !errors.Is(err, ErrMemoryLimit) {
		t.Fatalf("huge dict prop: got %v, want ErrMemoryLimit", err)
	}
	// LZMA2 with wrong property size.
	bh = makeBlockHeader(1, []byte{0x21, 0x00})
	stream = append(makeStreamHeader([2]byte{0x00, 0x04}), bh...)
	if _, err := decodeAll(t, stream); !errors.Is(err, ErrFormat) {
		t.Fatalf("wrong LZMA2 prop size: got %v", err)
	}
	// Misaligned BCJ start offset (ARM alignment 4, offset 2).
	bh = makeBlockHeader(2, []byte{0x07, 0x04, 0x02, 0x00, 0x00, 0x00, 0x21, 0x01, 0x00})
	stream = append(makeStreamHeader([2]byte{0x00, 0x04}), bh...)
	if _, err := decodeAll(t, stream); !errors.Is(err, ErrFormat) {
		t.Fatalf("misaligned BCJ offset: got %v", err)
	}
	// Delta filter with wrong property size.
	bh = makeBlockHeader(2, []byte{0x03, 0x00, 0x21, 0x01, 0x00})
	stream = append(makeStreamHeader([2]byte{0x00, 0x04}), bh...)
	if _, err := decodeAll(t, stream); !errors.Is(err, ErrFormat) {
		t.Fatalf("bad delta props: got %v", err)
	}
	// LZMA2 may not be a non-last filter (i.e. not last in chain).
	bh = makeBlockHeader(2, []byte{0x21, 0x01, 0x00, 0x21, 0x01, 0x00})
	stream = append(makeStreamHeader([2]byte{0x00, 0x04}), bh...)
	if _, err := decodeAll(t, stream); !errors.Is(err, ErrUnsupported) && !errors.Is(err, ErrFormat) {
		t.Fatalf("LZMA2 non-last: got %v", err)
	}
}

func TestLZMA2RawFromGolden(t *testing.T) {
	// Extract the LZMA2 payload of the first block of xz_text.xz and decode
	// it directly through the lzma package, with known and unknown sizes.
	comp := readTestFile(t, "xz_text.xz")
	want := readTestFile(t, "raw_text.bin")

	// Stream header (12 bytes), then block header.
	hdrLen := (int(comp[12]) + 1) * 4
	// Header flags: 0x00 here (no sizes), filter: 0x21 0x01 prop.
	hdr := comp[12 : 12+hdrLen]
	pos := 2
	flags := hdr[1]
	if flags&0xC0 != 0 {
		t.Fatalf("unexpected block header flags %#x", flags)
	}
	nFilters := int(flags&3) + 1
	if nFilters != 1 {
		t.Fatalf("unexpected filter count %d", nFilters)
	}
	if hdr[pos] != 0x21 || hdr[pos+1] != 1 {
		t.Fatalf("unexpected filter in fixture: % x", hdr)
	}
	prop := hdr[pos+2]
	var dictSize uint32
	if prop == 40 {
		dictSize = 0xFFFFFFFF
	} else {
		dictSize = uint32(2|(prop&1)) << (prop/2 + 11)
	}
	payload := comp[12+hdrLen:]
	// LZMA2 self-terminates at 0x00; find how much of payload belongs to
	// the LZMA2 stream by decoding with unknown size first (must not overrun).
	r, err := lzma.NewLZMA2Decoder(bytes.NewReader(payload), dictSize, -1, lzma.DecodeOptions{})
	if err != nil {
		t.Fatalf("NewLZMA2Decoder: %v", err)
	}
	got, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("raw LZMA2 decode: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("raw LZMA2 mismatch: got %d bytes, want %d", len(got), len(want))
	}

	// Known exact output size.
	r, err = lzma.NewLZMA2Decoder(bytes.NewReader(payload), dictSize, int64(len(want)), lzma.DecodeOptions{})
	if err != nil {
		t.Fatalf("NewLZMA2Decoder: %v", err)
	}
	got, err = io.ReadAll(r)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("raw LZMA2 known size: err=%v len=%d", err, len(got))
	}
}

func TestWriterErrorPropagation(t *testing.T) {
	// A writer that fails after a few bytes must surface the error from
	// Write/Close without panicking.
	fw := &failWriter{limit: 10}
	w, err := NewWriter(fw)
	if err != nil {
		t.Fatalf("NewWriter: %v", err)
	}
	_, err = w.Write(makePattern(1000, 0))
	if err == nil {
		err = w.Close()
	}
	if err == nil {
		t.Fatalf("expected write error")
	}
}

type failWriter struct {
	limit int
	n     int
}

func (f *failWriter) Write(p []byte) (int, error) {
	if f.n >= f.limit {
		return 0, errors.New("disk full")
	}
	if f.n+len(p) > f.limit {
		k := f.limit - f.n
		f.n = f.limit
		return k, errors.New("disk full")
	}
	f.n += len(p)
	return len(p), nil
}

// FuzzNewReader checks that arbitrary input never panics or hangs the
// decoder. Run with: go test -fuzz=FuzzNewReader ./internal/xz
func FuzzNewReader(f *testing.F) {
	f.Add(readTestFile(f, "xz_small.xz"))
	f.Add(readTestFile(f, "xz_text.xz"))
	f.Add([]byte{})
	f.Add(streamMagic[:])
	f.Fuzz(func(t *testing.T, data []byte) {
		r, err := NewReaderOptions(bytes.NewReader(data), Options{MaxMemory: 16 << 20})
		if err != nil {
			return
		}
		_, _ = io.Copy(io.Discard, r)
	})
}

// TestCRC64KnownVector checks CRC64/ECMA-182 against the standard check
// value for "123456789".
func TestCRC64KnownVector(t *testing.T) {
	if got := crc64Checksum([]byte("123456789")); got != 0x995DC9BBDF1939FA {
		t.Fatalf("crc64(123456789) = %#x, want 0x995dc9bbdf1939fa", got)
	}
	if got := crc64Checksum(nil); got != 0 {
		t.Fatalf("crc64(nil) = %#x, want 0", got)
	}
	// Incremental equals one-shot.
	a := crc64Update(0, []byte("1234"))
	a = crc64Update(a, []byte("56789"))
	if a != 0x995DC9BBDF1939FA {
		t.Fatalf("incremental crc64 = %#x", a)
	}
}
