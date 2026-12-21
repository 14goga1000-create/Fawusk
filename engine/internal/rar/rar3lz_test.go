package rar

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// bitWriter packs bits MSB-first for building synthetic compressed streams.
type bitWriter struct {
	buf []byte
	cur byte
	n   uint8
}

func (w *bitWriter) writeBits(v uint64, n uint8) {
	for i := int(n) - 1; i >= 0; i-- {
		w.cur = w.cur<<1 | byte((v>>uint(i))&1)
		w.n++
		if w.n == 8 {
			w.buf = append(w.buf, w.cur)
			w.cur, w.n = 0, 0
		}
	}
}

func (w *bitWriter) align() {
	if w.n > 0 {
		w.buf = append(w.buf, w.cur<<(8-w.n))
		w.cur, w.n = 0, 0
	}
}

func (w *bitWriter) bytes() []byte {
	out := append([]byte(nil), w.buf...)
	if w.n > 0 {
		out = append(out, w.cur<<(8-w.n))
	}
	return out
}

func r3Header(htype byte, flags uint16, body []byte) []byte {
	size := 7 + len(body)
	raw := make([]byte, 0, 5+len(body))
	raw = append(raw, htype, byte(flags), byte(flags>>8), byte(size), byte(size>>8))
	raw = append(raw, body...)
	crc := uint16(crc32.ChecksumIEEE(raw))
	out := make([]byte, 0, 2+len(raw))
	out = append(out, byte(crc), byte(crc>>8))
	return append(out, raw...)
}

// buildRAR3Archive wraps compressed data in a minimal RAR 3.x container with
// one file entry.
func buildRAR3Archive(name string, packed, unpacked []byte, unpSize uint32, unpVer, method byte) []byte {
	var arc []byte
	arc = append(arc, "Rar!\x1a\x07\x00"...)
	arc = append(arc, r3Header(0x73, 0, make([]byte, 6))...)

	body := make([]byte, 0, 25+len(name))
	body = binary.LittleEndian.AppendUint32(body, uint32(len(packed)))
	body = binary.LittleEndian.AppendUint32(body, unpSize)
	body = append(body, 0) // MS-DOS host
	body = binary.LittleEndian.AppendUint32(body, crc32.ChecksumIEEE(unpacked))
	body = binary.LittleEndian.AppendUint32(body, 0x50000000) // DOS timestamp
	body = append(body, unpVer, method)
	body = binary.LittleEndian.AppendUint16(body, uint16(len(name)))
	body = binary.LittleEndian.AppendUint32(body, 0x20)
	body = append(body, name...)
	arc = append(arc, r3Header(0x74, 0x8000|0x0040, body)...) // window = 256 KiB
	arc = append(arc, packed...)
	arc = append(arc, r3Header(0x7b, 0x4000, nil)...)
	return arc
}

// buildRAR3LZStream creates a RAR3 LZ block whose code tables are:
//
//	main: 299 symbols of length 9   (codes 0..298)
//	offset: 60 symbols of length 6  (codes 0..59)
//	low offset: 17 symbols of length 5 (codes 0..16)
//	length: 28 symbols of length 5  (codes 0..27)
//
// The code length alphabet gives symbols 5, 6 and 9 a length of 5.
func buildRAR3LZStream(ppm bool, body func(w *bitWriter)) []byte {
	var w bitWriter
	if ppm {
		w.writeBits(1, 1)
		w.align()
		return w.bytes()
	}
	w.writeBits(0, 1) // LZ block
	w.writeBits(0, 1) // replace code table
	for i := 0; i < 20; i++ {
		if i == 5 || i == 6 || i == 9 {
			w.writeBits(5, 4)
		} else {
			w.writeBits(0, 4)
		}
	}
	// Code-length alphabet canonical codes: 5 -> 00000, 6 -> 00001, 9 -> 00010.
	for i := 0; i < 299; i++ {
		w.writeBits(2, 5) // main table: length 9
	}
	for i := 0; i < 60; i++ {
		w.writeBits(1, 5) // offset table: length 6
	}
	for i := 0; i < 17; i++ {
		w.writeBits(0, 5) // low offset table: length 5
	}
	for i := 0; i < 28; i++ {
		w.writeBits(0, 5) // length table: length 5
	}
	if body != nil {
		body(&w)
	}
	w.align()
	return w.bytes()
}

func copyBack(b []byte, length, offset int) []byte {
	for i := 0; i < length; i++ {
		b = append(b, b[len(b)-offset])
	}
	return b
}

func lzBody(w *bitWriter) {
	for _, c := range []byte("abcde") {
		w.writeBits(uint64(c), 9)
	}
	// Short offset 263: i=0, base 0, 2 extra bits = 2 -> offset 3, length 2.
	w.writeBits(263, 9)
	w.writeBits(2, 2)
	// Symbol 258 repeats the previous length (2) and offset (3).
	w.writeBits(258, 9)
	// Long match: symbol 271 -> length slot 0 (length 3, no extra bits);
	// offset slot 4 -> base 4 + 1 extra bit (0) -> offset 5.
	w.writeBits(271, 9)
	w.writeBits(4, 6)
	w.writeBits(0, 1)
	// Reuse offset 5 with length slot 10: base 12 + 2 + 1 extra bit (1) = 15.
	w.writeBits(259, 9)
	w.writeBits(10, 5)
	w.writeBits(1, 1)
	// End of block and file.
	w.writeBits(256, 9)
	w.writeBits(0, 1)
	w.writeBits(1, 1)
}

func expectedLZ(t *testing.T) []byte {
	t.Helper()
	exp := []byte("abcde")
	exp = copyBack(exp, 2, 3)
	exp = copyBack(exp, 2, 3)
	exp = copyBack(exp, 3, 5)
	exp = copyBack(exp, 15, 5)
	if len(exp) != 27 {
		t.Fatalf("bad expected length %d", len(exp))
	}
	return exp
}

func TestSyntheticRAR3LZ(t *testing.T) {
	exp := expectedLZ(t)
	packed := buildRAR3LZStream(false, lzBody)
	arc := buildRAR3Archive("t.txt", packed, exp, uint32(len(exp)), 29, 0x33)
	rd, err := NewReader(bytes.NewReader(arc), Options{})
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}
	defer rd.Close()
	h, err := rd.Next()
	if err != nil {
		t.Fatalf("Next: %v", err)
	}
	if h.Name != "t.txt" || h.UnPackedSize != 27 || h.IsDir || h.UnKnownSize || h.Encrypted || h.LinkType != LinkNone {
		t.Errorf("header = %+v", h)
	}
	got, err := io.ReadAll(rd)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if !bytes.Equal(got, exp) {
		t.Errorf("decoded %q, want %q", got, exp)
	}
	if _, err := rd.Next(); err != io.EOF {
		t.Errorf("Next after entry = %v, want io.EOF", err)
	}
}

func TestSyntheticRAR3LZUnknownSize(t *testing.T) {
	exp := expectedLZ(t)
	packed := buildRAR3LZStream(false, lzBody)
	arc := buildRAR3Archive("unknown.bin", packed, exp, 0xFFFFFFFF, 29, 0x33)
	rd, err := NewReader(bytes.NewReader(arc), Options{})
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}
	defer rd.Close()
	h, err := rd.Next()
	if err != nil {
		t.Fatalf("Next: %v", err)
	}
	if !h.UnKnownSize {
		t.Errorf("UnKnownSize = false, want true")
	}
	if h.UnPackedSize != 0 {
		t.Errorf("UnPackedSize = %d, want 0 for unknown size", h.UnPackedSize)
	}
	got, err := io.ReadAll(rd)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if !bytes.Equal(got, exp) {
		t.Errorf("decoded %q, want %q", got, exp)
	}
}

func TestSyntheticRAR3PPMUnsupported(t *testing.T) {
	packed := buildRAR3LZStream(true, nil)
	arc := buildRAR3Archive("ppm.bin", packed, []byte("whatever"), 8, 29, 0x33)
	rd, err := NewReader(bytes.NewReader(arc), Options{})
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}
	defer rd.Close()
	if _, err := rd.Next(); err != nil {
		t.Fatalf("Next: %v", err)
	}
	if _, err := io.ReadAll(rd); !errors.Is(err, ErrUnsupported) {
		t.Errorf("ReadAll error = %v, want ErrUnsupported", err)
	}
}

func TestSyntheticRAR3UnsupportedVersion(t *testing.T) {
	exp := expectedLZ(t)
	packed := buildRAR3LZStream(false, lzBody)
	for _, unpVer := range []byte{15, 50} {
		arc := buildRAR3Archive("old.bin", packed, exp, uint32(len(exp)), unpVer, 0x33)
		rd, err := NewReader(bytes.NewReader(arc), Options{})
		if err != nil {
			t.Fatalf("NewReader(unpVer=%d): %v", unpVer, err)
		}
		if _, err := rd.Next(); err != nil {
			rd.Close()
			t.Fatalf("Next(unpVer=%d): %v", unpVer, err)
		}
		if _, err := io.ReadAll(rd); !errors.Is(err, ErrUnsupported) {
			t.Errorf("unpVer=%d: ReadAll error = %v, want ErrUnsupported", unpVer, err)
		}
		rd.Close()
	}
}

func TestSyntheticRAR3DictionaryLimit(t *testing.T) {
	exp := expectedLZ(t)
	packed := buildRAR3LZStream(false, lzBody)
	arc := buildRAR3Archive("limited.bin", packed, exp, 0xFFFFFFFF, 29, 0x33)
	rd, err := NewReader(bytes.NewReader(arc), Options{MaxDictionarySize: 1024})
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}
	defer rd.Close()
	if _, err := rd.Next(); !errors.Is(err, ErrDictionaryTooLarge) {
		t.Errorf("Next error = %v, want ErrDictionaryTooLarge", err)
	}
}

func TestSyntheticRAR3BadCRC(t *testing.T) {
	exp := expectedLZ(t)
	bad := append([]byte(nil), exp...)
	bad[0] ^= 0xff
	// Store the checksum of the wrong data so decoding finishes but the
	// checksum computed over the decoded bytes does not match.
	packed := buildRAR3LZStream(false, lzBody)
	arc := buildRAR3Archive("bad.bin", packed, bad, uint32(len(exp)), 29, 0x33)
	rd, err := NewReader(bytes.NewReader(arc), Options{})
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}
	defer rd.Close()
	if _, err := rd.Next(); err != nil {
		t.Fatalf("Next: %v", err)
	}
	if _, err := io.ReadAll(rd); !errors.Is(err, ErrBadChecksum) {
		t.Errorf("ReadAll error = %v, want ErrBadChecksum", err)
	}
}

func TestFilterE8(t *testing.T) {
	// Positive address (relative call target) is converted to absolute.
	buf := []byte{0x90, 0xe8, 0x10, 0x00, 0x00, 0x00, 0x90}
	got, err := filterE8(0xe8, false, append([]byte(nil), buf...), 0)
	if err != nil {
		t.Fatal(err)
	}
	// At index 1 the running offset becomes 2, so addr 0x10 -> 0x0e.
	if v := binary.LittleEndian.Uint32(got[2:6]); v != 0x0e {
		t.Errorf("E8 converted addr = %#x, want 0x0e", v)
	}
	// 0xE9 is only converted when requested.
	buf9 := []byte{0xe9, 0x10, 0x00, 0x00, 0x00}
	got, _ = filterE8(0xe8, false, append([]byte(nil), buf9...), 0)
	if binary.LittleEndian.Uint32(got[1:5]) != 0x10 {
		t.Errorf("0xE9 was converted by E8-only filter")
	}
	got, _ = filterE8(0xe9, false, append([]byte(nil), buf9...), 0)
	if v := binary.LittleEndian.Uint32(got[1:5]); v != 0x0f {
		t.Errorf("E8E9 converted addr = %#x, want 0x0f", v)
	}
	// Negative relative address: unchanged when it stays negative, adjusted
	// when the offset pushes it past zero.
	neg := []byte{0xe8, 0xf0, 0xff, 0xff, 0xff}
	got, _ = filterE8(0xe8, false, append([]byte(nil), neg...), 0)
	if v := binary.LittleEndian.Uint32(got[1:5]); v != 0xfffffff0 {
		t.Errorf("negative addr changed to %#x", v)
	}
	got, _ = filterE8(0xe8, false, append([]byte(nil), neg...), 32)
	if v := binary.LittleEndian.Uint32(got[1:5]); v != 0x00fffff0 {
		t.Errorf("negative addr adjusted to %#x, want 0x00fffff0", v)
	}
	// RAR5 mode wraps the offset at 16 MiB.
	big := []byte{0xe8, 0x10, 0x00, 0x00, 0x00}
	got, _ = filterE8(0xe8, true, append([]byte(nil), big...), 0x1000001)
	if v := binary.LittleEndian.Uint32(got[1:5]); v != 0x0e {
		t.Errorf("v5 wrapped addr = %#x, want 0x0e", v)
	}
}

func TestFilterDelta(t *testing.T) {
	// Delta data is stored channel-major: the first half feeds even
	// positions, the second half feeds odd positions.
	got, err := filterDelta(2, []byte{1, 2, 3, 10})
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{255, 253, 253, 243}
	if !bytes.Equal(got, want) {
		t.Errorf("filterDelta = %v, want %v", got, want)
	}
	got, err = filterDelta(1, []byte{1, 1, 1})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, []byte{255, 254, 253}) {
		t.Errorf("filterDelta(1) = %v", got)
	}
}

func TestFilterARM(t *testing.T) {
	buf := []byte{0x10, 0x20, 0x30, 0xeb, 0x10, 0x00, 0x00, 0xeb}
	got, err := filterARM(append([]byte(nil), buf...), 8)
	if err != nil {
		t.Fatal(err)
	}
	// First instruction: value 0x302010 - (8+0)/4 = 0x30200e.
	if !bytes.Equal(got[:4], []byte{0x0e, 0x20, 0x30, 0xeb}) {
		t.Errorf("first ARM branch = % x, want 0e 20 30 eb", got[:4])
	}
	// Second instruction: value 0x10 - (8+4)/4 = 0x0d.
	if !bytes.Equal(got[4:8], []byte{0x0d, 0x00, 0x00, 0xeb}) {
		t.Errorf("second ARM branch = % x, want 0d 00 00 eb", got[4:8])
	}
}

func TestV3Filters(t *testing.T) {
	// Identity-ish smoke tests for the RAR3 built-in filters.
	it, err := itaniumFilterV3(nil, nil, make([]byte, 64), 0)
	if err != nil || len(it) != 64 {
		t.Errorf("itaniumFilterV3: %v", err)
	}
	rgb, err := rgbFilterV3(map[int]uint32{0: 3, 1: 0}, nil, make([]byte, 30), 0)
	if err != nil || len(rgb) != 30 {
		t.Errorf("rgbFilterV3: %v", err)
	}
	aud, err := audioFilterV3(map[int]uint32{0: 1}, nil, make([]byte, 24), 0)
	if err != nil || len(aud) != 24 {
		t.Errorf("audioFilterV3: %v", err)
	}
	for i, b := range aud {
		if b != 0 {
			t.Fatalf("silence audio filter byte %d = %d", i, b)
		}
	}
	if _, err := audioFilterV3(map[int]uint32{0: 0}, nil, make([]byte, 8), 0); !errors.Is(err, ErrInvalidFilter) {
		t.Errorf("audioFilterV3 with zero channels: %v", err)
	}
	if _, err := deltaFilterV3(map[int]uint32{0: 1 << 30}, nil, make([]byte, 8), 0); !errors.Is(err, ErrInvalidFilter) {
		t.Errorf("deltaFilterV3 with huge channel count: %v", err)
	}
	if _, err := lookupV3Filter([]byte{1, 2, 3}); !errors.Is(err, ErrUnsupported) {
		t.Errorf("lookupV3Filter(unknown) = %v, want ErrUnsupported", err)
	}
	if _, err := lookupV3Filter(nil); !errors.Is(err, ErrInvalidFilter) {
		t.Errorf("lookupV3Filter(empty) = %v, want ErrInvalidFilter", err)
	}
}

func TestFilterQueueValidation(t *testing.T) {
	w := &decodeWnd{win: make([]byte, minWindowSize), size: minWindowSize}
	w.w = 1000
	w.r = 1000
	noop := func(b []byte, _ int64) ([]byte, error) { return b, nil }
	if err := w.queueFilter(noop, 100, 10); err != nil {
		t.Fatal(err)
	}
	if err := w.queueFilter(noop, 50, 10); !errors.Is(err, ErrInvalidFilter) {
		t.Errorf("out-of-order filter error = %v, want ErrInvalidFilter", err)
	}
	w2 := &decodeWnd{win: make([]byte, minWindowSize), size: minWindowSize}
	for i := 0; i < maxQueuedFilters; i++ {
		if err := w2.queueFilter(noop, 0, 1); err != nil {
			t.Fatalf("queue %d: %v", i, err)
		}
	}
	if err := w2.queueFilter(noop, 0, 1); !errors.Is(err, ErrTooManyFilters) {
		t.Errorf("overflow filter queue error = %v, want ErrTooManyFilters", err)
	}
}

func TestSyntheticRAR3EncryptedHeaders(t *testing.T) {
	var arc []byte
	arc = append(arc, "Rar!\x1a\x07\x00"...)
	arc = append(arc, r3Header(0x73, r3ArcEncrypted, make([]byte, 6))...)
	arc = append(arc, make([]byte, 32)...) // encrypted block data placeholder
	if _, err := NewReader(bytes.NewReader(arc), Options{}); !errors.Is(err, ErrArchiveEncrypted) {
		t.Errorf("NewReader error = %v, want ErrArchiveEncrypted", err)
	}
}

func TestSyntheticRAR3EncryptedFile(t *testing.T) {
	name := "secret.txt"
	data := []byte("stored-encrypted-bytes")
	var arc []byte
	arc = append(arc, "Rar!\x1a\x07\x00"...)
	arc = append(arc, r3Header(0x73, 0, make([]byte, 6))...)
	body := make([]byte, 0, 25+len(name))
	body = binary.LittleEndian.AppendUint32(body, uint32(len(data)))
	body = binary.LittleEndian.AppendUint32(body, uint32(len(data)))
	body = append(body, 0)
	body = binary.LittleEndian.AppendUint32(body, 0x12345678)
	body = binary.LittleEndian.AppendUint32(body, 0x50000000)
	body = append(body, 29, 0x33)
	body = binary.LittleEndian.AppendUint16(body, uint16(len(name)))
	body = binary.LittleEndian.AppendUint32(body, 0x20)
	body = append(body, name...)
	arc = append(arc, r3Header(0x74, 0x8000|0x0040|r3FlagEncrypted, body)...)
	arc = append(arc, data...)
	arc = append(arc, r3Header(0x7b, 0x4000, nil)...)

	rd, err := NewReader(bytes.NewReader(arc), Options{})
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}
	defer rd.Close()
	h, err := rd.Next()
	if err != nil {
		t.Fatalf("Next: %v", err)
	}
	if !h.Encrypted {
		t.Errorf("Encrypted = false, want true")
	}
	if _, err := io.ReadAll(rd); !errors.Is(err, ErrArchivedFileEncrypted) {
		t.Errorf("ReadAll error = %v, want ErrArchivedFileEncrypted", err)
	}
	if _, err := rd.Next(); err != io.EOF {
		t.Errorf("Next after encrypted entry = %v, want io.EOF", err)
	}
}

// r3StoredFileHeader builds a RAR3 stored file header body for the given
// packed/unpacked sizes and CRC.
func r3StoredFileHeader(packSize, unpSize uint32, crc uint32, name string) []byte {
	body := make([]byte, 0, 25+len(name))
	body = binary.LittleEndian.AppendUint32(body, packSize)
	body = binary.LittleEndian.AppendUint32(body, unpSize)
	body = append(body, 0) // host OS: MS-DOS
	body = binary.LittleEndian.AppendUint32(body, crc)
	body = binary.LittleEndian.AppendUint32(body, 0x50000000)
	body = append(body, 29, 0x30)
	body = binary.LittleEndian.AppendUint16(body, uint16(len(name)))
	body = binary.LittleEndian.AppendUint32(body, 0x20)
	body = append(body, name...)
	return body
}

// TestSyntheticRAR3OldNamingMultiVolume verifies multi-volume reading with
// the legacy ".rar" -> ".r00" naming scheme and a stored file split across
// two RAR3 volumes.
func TestSyntheticRAR3OldNamingMultiVolume(t *testing.T) {
	const name = "split.txt"
	full := []byte("hello world")
	crc := crc32.ChecksumIEEE(full)

	var vol1 []byte
	vol1 = append(vol1, "Rar!\x1a\x07\x00"...)
	vol1 = append(vol1, r3Header(0x73, r3ArcVolume, make([]byte, 6))...)
	vol1 = append(vol1, r3Header(0x74, 0x8000|0x0040|r3FlagSplitAfter,
		r3StoredFileHeader(5, uint32(len(full)), crc, name))...)
	vol1 = append(vol1, full[:5]...)
	vol1 = append(vol1, r3Header(0x7b, 0x4000|r3EndNotLast, nil)...)

	var vol2 []byte
	vol2 = append(vol2, "Rar!\x1a\x07\x00"...)
	vol2 = append(vol2, r3Header(0x73, r3ArcVolume, make([]byte, 6))...)
	vol2 = append(vol2, r3Header(0x74, 0x8000|0x0040|r3FlagSplitBefore,
		r3StoredFileHeader(6, uint32(len(full)), crc, name))...)
	vol2 = append(vol2, full[5:]...)
	vol2 = append(vol2, r3Header(0x7b, 0x4000, nil)...)

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "old.rar"), vol1, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "old.r00"), vol2, 0o600); err != nil {
		t.Fatal(err)
	}

	rc, err := OpenReader(filepath.Join(dir, "old.rar"), Options{})
	if err != nil {
		t.Fatalf("OpenReader: %v", err)
	}
	entries := readAllEntries(t, rc)
	if err := rc.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("got %d entries, want 1", len(entries))
	}
	e := entries[0]
	if e.err != nil {
		t.Fatalf("read error: %v", e.err)
	}
	if e.hdr.Name != name || e.hdr.UnPackedSize != int64(len(full)) {
		t.Errorf("header = %+v", e.hdr)
	}
	if !bytes.Equal(e.data, full) {
		t.Errorf("data = %q, want %q", e.data, full)
	}

	// Missing second volume must surface as a not-exist error.
	dir2 := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir2, "old.rar"), vol1, 0o600); err != nil {
		t.Fatal(err)
	}
	rc2, err := OpenReader(filepath.Join(dir2, "old.rar"), Options{})
	if err != nil {
		t.Fatalf("OpenReader without second volume: %v", err)
	}
	if _, err := rc2.Next(); err != nil {
		t.Fatalf("Next: %v", err)
	}
	if _, err := io.ReadAll(rc2); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("ReadAll without second volume = %v, want os.ErrNotExist", err)
	}
	rc2.Close()

	// The second volume opened on its own is rejected.
	if _, err := OpenReader(filepath.Join(dir, "old.r00"), Options{}); !errors.Is(err, ErrNotFirstVolume) {
		t.Errorf("OpenReader(old.r00) = %v, want ErrNotFirstVolume", err)
	}
}
