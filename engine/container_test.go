package engine

import (
	"bytes"
	"errors"
	"io"
	"os"
	"testing"
)

type chunkReader struct {
	data []byte
	pos  int
	step int
}

func (c *chunkReader) Read(p []byte) (int, error) {
	if c.pos >= len(c.data) {
		return 0, io.EOF
	}
	n := c.step
	if n > len(p) {
		n = len(p)
	}
	if c.pos+n > len(c.data) {
		n = len(c.data) - c.pos
	}
	copy(p, c.data[c.pos:c.pos+n])
	c.pos += n
	return n, nil
}

func compressToBytes(t *testing.T, data []byte, opts Options) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := Compress(&out, bytes.NewReader(data), opts); err != nil {
		t.Fatalf("compress: %v", err)
	}
	return out.Bytes()
}

func decompressBytes(t *testing.T, arc []byte) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := Decompress(&out, bytes.NewReader(arc)); err != nil {
		t.Fatalf("decompress: %v", err)
	}
	return out.Bytes()
}

func TestContainerRoundTripBoundaries(t *testing.T) {
	for _, size := range []int{0, 1, 10, 4095, 4096, 4097, 8192, 8193, 25000} {
		data := detBytes(size, uint64(size*31+7))
		if size > 100 {
			data = append([]byte("repeated text repeated text repeated text "), data...)[:size]
		}
		for _, workers := range []int{1, 4} {
			arc := compressToBytes(t, data, Options{BlockSize: 4096, Workers: workers, Level: LevelBalanced})
			got := decompressBytes(t, arc)
			if !bytes.Equal(got, data) {
				t.Fatalf("size=%d workers=%d roundtrip mismatch", size, workers)
			}
			x, err := OpenIndexed(bytes.NewReader(arc), int64(len(arc)))
			if err != nil {
				t.Fatalf("open indexed size=%d: %v", size, err)
			}
			if err := x.Verify(); err != nil {
				t.Fatalf("verify size=%d: %v", size, err)
			}
			wantBlocks := 0
			if size > 0 {
				wantBlocks = (size + 4095) / 4096
			}
			if len(x.Blocks()) != wantBlocks {
				t.Fatalf("size=%d blocks=%d want %d", size, len(x.Blocks()), wantBlocks)
			}
			if x.TotalRaw() != uint64(size) {
				t.Fatalf("size=%d totalRaw=%d", size, x.TotalRaw())
			}
			var all bytes.Buffer
			n, err := x.ReadAll(&all)
			if err != nil || n != uint64(size) || !bytes.Equal(all.Bytes(), data) {
				t.Fatalf("readall size=%d n=%d err=%v", size, n, err)
			}
		}
	}
}

func TestContainerParallelDeterminismAndLevels(t *testing.T) {
	data := codecSamples()["mixed"]
	for _, lv := range []Level{LevelFast, LevelBalanced, LevelBest} {
		a := compressToBytes(t, data, Options{BlockSize: 32768, Workers: 1, Level: lv})
		b := compressToBytes(t, data, Options{BlockSize: 32768, Workers: 4, Level: lv})
		if !bytes.Equal(a, b) {
			t.Fatalf("level %s: workers=1 and workers=4 produced different bytes", lv)
		}
		if !bytes.Equal(decompressBytes(t, a), data) {
			t.Fatalf("level %s: roundtrip mismatch", lv)
		}
	}
	// Small block setting and chunked inputs/outputs.
	arc := compressToBytes(t, data, Options{BlockSize: 16384, Workers: 2, Level: LevelFast})
	r, err := NewReader(&chunkReader{data: arc, step: 7})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	var out bytes.Buffer
	buf := make([]byte, 13)
	for {
		n, err := r.Read(buf)
		if n > 0 {
			out.Write(buf[:n])
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("chunked reader: %v", err)
		}
	}
	if !bytes.Equal(out.Bytes(), data) {
		t.Fatal("chunked reader mismatch")
	}
}

func TestIndexedRandomAccessAndExtract(t *testing.T) {
	data := codecSamples()["mixed"]
	arc := compressToBytes(t, data, Options{BlockSize: 8192, Workers: 3, Level: LevelBest})
	x, err := OpenIndexed(bytes.NewReader(arc), int64(len(arc)))
	if err != nil {
		t.Fatal(err)
	}
	// ReadBlock matches raw offsets.
	off := uint64(0)
	for i, b := range x.Blocks() {
		blk, err := x.ReadBlock(i)
		if err != nil {
			t.Fatalf("block %d: %v", i, err)
		}
		if uint64(len(blk)) != uint64(b.RawLen) || off+uint64(len(blk)) > uint64(len(data)) {
			t.Fatalf("block %d bad size/offset", i)
		}
		if !bytes.Equal(blk, data[off:off+uint64(len(blk))]) {
			t.Fatalf("block %d content mismatch", i)
		}
		off += uint64(len(blk))
	}
	if off != uint64(len(data)) {
		t.Fatalf("block sum %d != %d", off, len(data))
	}
	if _, err := x.ReadBlock(-1); err == nil {
		t.Fatal("expected error for negative block index")
	}
	if _, err := x.ReadBlock(len(x.Blocks())); err == nil {
		t.Fatal("expected error for out-of-range block index")
	}
	// Extract ranges including block boundaries.
	for _, rg := range []struct{ off, n uint64 }{{0, 0}, {0, 1}, {0, 9000}, {8191, 3}, {8192, 8192}, {12345, 54321}, {uint64(len(data) - 17), 17}, {uint64(len(data)), 0}} {
		var buf bytes.Buffer
		n, err := x.Extract(&buf, rg.off, rg.n)
		if err != nil || n != rg.n || !bytes.Equal(buf.Bytes(), data[rg.off:rg.off+rg.n]) {
			t.Fatalf("extract off=%d n=%d got=%d err=%v", rg.off, rg.n, n, err)
		}
	}
	if _, err := x.Extract(io.Discard, uint64(len(data)), 1); err == nil {
		t.Fatal("expected out-of-range error")
	}
	// File-backed Opening too.
	f, err := os.CreateTemp(t.TempDir(), "faweng-*.bin")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write(arc); err != nil {
		t.Fatal(err)
	}
	st, _ := f.Stat()
	fx, err := OpenIndexed(f, st.Size())
	if err != nil {
		t.Fatalf("file OpenIndexed: %v", err)
	}
	if err := fx.Verify(); err != nil {
		t.Fatalf("file Verify: %v", err)
	}
	f.Close()
}

func TestContainerCorruptionDetection(t *testing.T) {
	data := detBytes(30000, 42)
	arc := compressToBytes(t, data, Options{BlockSize: 8192, Workers: 2, Level: LevelBalanced})
	// Truncations must fail for every prefix.
	for cut := 0; cut < len(arc); cut += 1 + len(arc)/40 {
		var out bytes.Buffer
		err := Decompress(&out, bytes.NewReader(arc[:cut]))
		if err == nil {
			t.Fatalf("truncated archive len=%d decoded without error", cut)
		}
		if _, err2 := OpenIndexed(bytes.NewReader(arc[:cut]), int64(cut)); err2 == nil {
			t.Fatalf("truncated archive len=%d opened indexed", cut)
		}
	}
	// Mutations across header, blocks, sentinel, index and footer.
	for i := 0; i < len(arc); i += 1 + len(arc)/90 {
		mut := append([]byte{}, arc...)
		mut[i] ^= 0xa5
		var out bytes.Buffer
		err := Decompress(&out, bytes.NewReader(mut))
		if err == nil {
			t.Fatalf("flipped byte %d/%d decoded without error", i, len(arc))
		}
		// Indexed open or verify must reject or CRC/SHA verification must fail.
		if x, err := OpenIndexed(bytes.NewReader(mut), int64(len(mut))); err == nil {
			if err := x.Verify(); err == nil {
				t.Fatalf("flipped byte %d/%d: OpenIndexed+Verify accepted", i, len(arc))
			}
		}
	}
	for _, n := range []int{0, 1, 8, 32, 64, 129, 300, 1000} {
		bad := detBytes(n, uint64(9000+n))
		if err := Decompress(io.Discard, bytes.NewReader(bad)); err == nil {
			t.Fatalf("random garbage len=%d decoded without error", n)
		}
		if _, err := OpenIndexed(bytes.NewReader(bad), int64(len(bad))); err == nil {
			t.Fatalf("random garbage len=%d opened indexed", n)
		}
	}
	// Options validation.
	if err := Compress(io.Discard, bytes.NewReader(nil), Options{BlockSize: -1}); err == nil {
		t.Fatal("expected invalid block size error")
	}
	if err := Compress(io.Discard, bytes.NewReader(nil), Options{BlockSize: MaxBlockSize + 1}); err == nil {
		t.Fatal("expected oversized block error")
	}
	if err := Compress(io.Discard, bytes.NewReader(nil), Options{Level: Level(99)}); err == nil {
		t.Fatal("expected invalid level error")
	}
	if !errors.Is(ErrCorrupt, ErrCorrupt) {
		t.Fatal("sanity")
	}
}
