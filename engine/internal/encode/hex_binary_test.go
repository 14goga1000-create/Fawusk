package encode

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"math/rand"
	"testing"
)

func TestHexVectors(t *testing.T) {
	cases := []struct {
		src  []byte
		want string
	}{
		{nil, ""},
		{[]byte{}, ""},
		{[]byte{0x00}, "00"},
		{[]byte{0xff}, "ff"},
		{[]byte{0xde, 0xad, 0xbe, 0xef}, "deadbeef"},
		{[]byte{0x01, 0x23, 0x45, 0x67, 0x89, 0xab, 0xcd, 0xef}, "0123456789abcdef"},
	}
	for _, tc := range cases {
		if got := HexEncode(tc.src); got != tc.want {
			t.Errorf("HexEncode(%x) = %q, want %q", tc.src, got, tc.want)
		}
		dec, err := HexDecode(tc.want)
		if err != nil || !bytes.Equal(dec, tc.src) {
			t.Errorf("HexDecode(%q) = (%x, %v), want %x", tc.want, dec, err, tc.src)
		}
	}
	// Upper-case and mixed-case input is accepted.
	for _, in := range []string{"DEADBEEF", "DeAdBeEf", "0123456789ABCDEF"} {
		dec, err := HexDecode(in)
		if err != nil {
			t.Fatalf("HexDecode(%q) error: %v", in, err)
		}
		if want, _ := hex.DecodeString(in); !bytes.Equal(dec, want) {
			t.Fatalf("HexDecode(%q) = %x, want %x", in, dec, want)
		}
	}
}

func TestHexMalformed(t *testing.T) {
	cases := []struct {
		in      string
		wantPos int
	}{
		{"0", 0},
		{"abc", 2},
		{"0g", 1},
		{"g0", 0},
		{"zz", 0},
		{"00 11", 4},
		{"00\n", 2},
		{"0x12", 1},
		{"00G0", 2},
		{"привет", 0},
	}
	for _, tc := range cases {
		got, err := HexDecode(tc.in)
		if err == nil {
			t.Errorf("HexDecode(%q) = %x, want error", tc.in, got)
			continue
		}
		de, ok := err.(*DecodeError)
		if !ok {
			t.Errorf("HexDecode(%q): error type %T, want *DecodeError", tc.in, err)
			continue
		}
		if de.Pos != tc.wantPos {
			t.Errorf("HexDecode(%q): pos = %d, want %d (%v)", tc.in, de.Pos, tc.wantPos, err)
		}
		if got != nil {
			t.Errorf("HexDecode(%q): non-nil result on error: %x", tc.in, got)
		}
		if got, err := AppendHexDecode([]byte("prefix"), tc.in); err == nil || got != nil {
			t.Errorf("AppendHexDecode(%q) = (%x, %v), want (nil, error)", tc.in, got, err)
		}
	}
}

func TestHexRandomizedAgainstStdlib(t *testing.T) {
	rng := rand.New(rand.NewSource(0x4e))
	prefix := []byte("p:")
	for size := 0; size <= 300; size++ {
		src := make([]byte, size)
		for i := range src {
			src[i] = byte(rng.Intn(256))
		}
		want := hex.EncodeToString(src)
		if got := HexEncode(src); got != want {
			t.Fatalf("size %d: HexEncode = %q, want %q", size, got, want)
		}
		backing := make([]byte, 0, 2*size+4)
		app := AppendHexEncode(backing, src)
		if string(app) != want || (size > 0 && &app[:1][0] != &backing[:1][0]) {
			t.Fatalf("size %d: AppendHexEncode mismatch or did not reuse capacity", size)
		}
		app = AppendHexEncode(append([]byte(nil), prefix...), src)
		if string(app) != "p:"+want {
			t.Fatalf("size %d: AppendHexEncode prefix = %q", size, app)
		}
		// Mix upper-case input to exercise both nibble branches.
		upper := []byte(want)
		for i := range upper {
			if upper[i] >= 'a' && upper[i] <= 'f' {
				upper[i] -= 'a' - 'A'
			}
		}
		stdDec, _ := hex.DecodeString(string(upper))
		got, err := HexDecode(string(upper))
		if err != nil || !bytes.Equal(got, stdDec) || !bytes.Equal(got, src) {
			t.Fatalf("size %d: HexDecode = (%x, %v), want %x", size, got, err, src)
		}
		decBacking := make([]byte, 0, size+4)
		appDec, err := AppendHexDecode(decBacking, want)
		if err != nil || !bytes.Equal(appDec, src) || (size > 0 && &appDec[:1][0] != &decBacking[:1][0]) {
			t.Fatalf("size %d: AppendHexDecode mismatch (err=%v)", size, err)
		}
		appDec, err = AppendHexDecode(append([]byte(nil), prefix...), want)
		if err != nil || !bytes.Equal(appDec, append(append([]byte(nil), prefix...), src...)) {
			t.Fatalf("size %d: AppendHexDecode prefix mismatch (err=%v)", size, err)
		}
	}
}

var varintValues = []uint64{
	0, 1, 2, 3, 63, 127, 128, 129, 255, 256, 16383, 16384,
	1<<21 - 1, 1 << 21, 1<<28 - 1, 1 << 28, 1<<35 - 1, 1 << 35,
	1<<42 - 1, 1 << 42, 1<<49 - 1, 1 << 49, 1<<56 - 1, 1 << 56,
	1<<63 - 1, 1 << 63, 1<<64 - 1, 1<<64 - 2,
}

func TestUvarintAgainstStdlib(t *testing.T) {
	rng := rand.New(rand.NewSource(0x7a1))
	values := append([]uint64(nil), varintValues...)
	for i := 0; i < 500; i++ {
		values = append(values, rng.Uint64()>>uint(rng.Intn(64)))
	}
	for _, v := range values {
		stdBuf := make([]byte, binary.MaxVarintLen64)
		stdN := binary.PutUvarint(stdBuf, v)
		stdBuf = stdBuf[:stdN]

		got := make([]byte, 0, MaxVarintLen64)
		app := AppendUvarint(got, v)
		if !bytes.Equal(app, stdBuf) {
			t.Fatalf("AppendUvarint(%d) = %x, stdlib = %x", v, app, stdBuf)
		}
		putBuf := make([]byte, MaxVarintLen64)
		n := PutUvarint64(putBuf, v)
		if n != stdN || !bytes.Equal(putBuf[:n], stdBuf) {
			t.Fatalf("PutUvarint64(%d) = (%d, %x), stdlib = (%d, %x)", v, n, putBuf[:n], stdN, stdBuf)
		}
		if gotN, wantN := len(app), binary.PutUvarint(make([]byte, binary.MaxVarintLen64), v); gotN != wantN {
			t.Fatalf("varint length for %d = %d, want %d", v, gotN, wantN)
		}
		// Append onto a non-empty destination only grows at the end.
		dst := append([]byte("abc"), app...)
		if !bytes.Equal(dst[:3], []byte("abc")) || !bytes.Equal(dst[3:], stdBuf) {
			t.Fatalf("AppendUvarint clobbered destination for %d", v)
		}

		// Full decode.
		gotV, gotN := Uvarint(stdBuf)
		stdV, stdN := binary.Uvarint(stdBuf)
		if gotV != stdV || gotN != stdN || gotV != v {
			t.Fatalf("Uvarint(%x) = (%d, %d), stdlib = (%d, %d), want %d", stdBuf, gotV, gotN, stdV, stdN, v)
		}
		// Trailing garbage is ignored and the byte count is exact.
		withTail := append(append([]byte(nil), stdBuf...), 0xff, 0xff)
		if gotV, gotN := Uvarint(withTail); gotV != v || gotN != stdN {
			t.Fatalf("Uvarint with tail = (%d, %d), want (%d, %d)", gotV, gotN, v, stdN)
		}
		// Every truncated prefix reports "too small" exactly like stdlib.
		for cut := 0; cut < len(stdBuf); cut++ {
			gotV, gotN := Uvarint(stdBuf[:cut])
			stdV, stdN := binary.Uvarint(stdBuf[:cut])
			if gotV != stdV || gotN != stdN {
				t.Fatalf("Uvarint(truncated %x of %d) = (%d, %d), stdlib = (%d, %d)", stdBuf[:cut], v, gotV, gotN, stdV, stdN)
			}
			if gotN != 0 || gotV != 0 {
				// Canonical encodings have no early terminator, so every strict
				// prefix is incomplete and must report (0, 0).
				t.Fatalf("unexpected partial decode for %d at cut %d: (%d, %d)", v, cut, gotV, gotN)
			}
		}
	}
}

func TestUvarintEdgeCasesAgainstStdlib(t *testing.T) {
	inputs := [][]byte{
		nil,
		{},
		{0x00},
		{0x7f},
		{0x80},
		{0x80, 0x00},
		{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x01}, // max uint64
		{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x02}, // overflows uint64 (10th byte > 1)
		{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x7f}, // overflows uint64
		{0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80}, // 10 continuation bytes: too small
		{0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x00},
		{0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x01},
		{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff},
		{0x81, 0x82, 0x83, 0x84, 0x85, 0x86, 0x87, 0x88, 0x89, 0x01},
		{0x81, 0x82, 0x83, 0x84, 0x85, 0x86, 0x87, 0x88, 0x89, 0x00},
		{0x81, 0x82, 0x83, 0x84, 0x85, 0x86, 0x87, 0x88, 0x89, 0x80},
	}
	for _, in := range inputs {
		gotV, gotN := Uvarint(in)
		stdV, stdN := binary.Uvarint(in)
		if gotV != stdV || gotN != stdN {
			t.Errorf("Uvarint(%x) = (%d, %d), stdlib = (%d, %d)", in, gotV, gotN, stdV, stdN)
		}
	}
	// The ten-byte maximum encodes to exactly ten bytes and round-trips.
	buf := make([]byte, MaxVarintLen64)
	n := PutUvarint64(buf, ^uint64(0))
	if n != MaxVarintLen64 {
		t.Fatalf("PutUvarint64(max) wrote %d bytes, want %d", n, MaxVarintLen64)
	}
	if v, gotN := Uvarint(buf); v != ^uint64(0) || gotN != MaxVarintLen64 {
		t.Fatalf("Uvarint(max encoding) = (%d, %d)", v, gotN)
	}
	// PutUvarint64 needs only as many bytes as the value actually occupies.
	small := make([]byte, 2)
	if n := PutUvarint64(small, 300); n != 2 || !bytes.Equal(small, []byte{0xac, 0x02}) {
		t.Fatalf("PutUvarint64(small 2-byte buffer, 300) = %d, %x", n, small)
	}
}

func TestPutUvarint64PanicsOnShortBuffer(t *testing.T) {
	expectPanic := func(name string, f func()) {
		t.Helper()
		defer func() {
			if recover() == nil {
				t.Errorf("%s did not panic on short buffer", name)
			}
		}()
		f()
	}
	expectPanic("PutUvarint64 empty", func() { PutUvarint64(nil, 1) })
	expectPanic("PutUvarint64 truncated", func() { PutUvarint64(make([]byte, 1), 300) })
	expectPanic("PutUint16LE", func() { PutUint16LE(make([]byte, 1), 1) })
	expectPanic("PutUint32BE", func() { PutUint32BE(make([]byte, 3), 1) })
	expectPanic("PutUint64LE", func() { PutUint64LE(make([]byte, 7), 1) })
}

func TestFixedWidthAgainstStdlib(t *testing.T) {
	rng := rand.New(rand.NewSource(0xf1ed))
	values := []uint64{0, 1, 0x12, 0x1234, 0x12345678, 0x0102030405060708, ^uint64(0), 1 << 63, 0x8000000080000000}
	for i := 0; i < 1000; i++ {
		values = append(values, rng.Uint64())
	}
	le := binary.LittleEndian
	be := binary.BigEndian
	for _, v := range values {
		// 16-bit
		var b16 [4]byte
		fill := byte(0xa5)
		for i := range b16 {
			b16[i] = fill
		}
		PutUint16LE(b16[:], uint16(v))
		if b16[2] != fill || b16[3] != fill || Uint16LE(b16[:]) != uint16(v) || Uint16LE(b16[:]) != le.Uint16(b16[:]) {
			t.Fatalf("16LE mismatch for %#x", v)
		}
		PutUint16BE(b16[:], uint16(v))
		if b16[2] != fill || b16[3] != fill || Uint16BE(b16[:]) != uint16(v) || Uint16BE(b16[:]) != be.Uint16(b16[:]) {
			t.Fatalf("16BE mismatch for %#x", v)
		}
		// 32-bit
		var b32 [6]byte
		for i := range b32 {
			b32[i] = fill
		}
		PutUint32LE(b32[:], uint32(v))
		if b32[4] != fill || b32[5] != fill || Uint32LE(b32[:]) != uint32(v) || Uint32LE(b32[:]) != le.Uint32(b32[:]) {
			t.Fatalf("32LE mismatch for %#x", v)
		}
		PutUint32BE(b32[:], uint32(v))
		if b32[4] != fill || b32[5] != fill || Uint32BE(b32[:]) != uint32(v) || Uint32BE(b32[:]) != be.Uint32(b32[:]) {
			t.Fatalf("32BE mismatch for %#x", v)
		}
		// 64-bit
		var b64 [10]byte
		for i := range b64 {
			b64[i] = fill
		}
		PutUint64LE(b64[:], v)
		if b64[8] != fill || b64[9] != fill || Uint64LE(b64[:]) != v || Uint64LE(b64[:]) != le.Uint64(b64[:]) {
			t.Fatalf("64LE mismatch for %#x", v)
		}
		PutUint64BE(b64[:], v)
		if b64[8] != fill || b64[9] != fill || Uint64BE(b64[:]) != v || Uint64BE(b64[:]) != be.Uint64(b64[:]) {
			t.Fatalf("64BE mismatch for %#x", v)
		}
	}
	// Byte-order spot checks independent of stdlib.
	var order [8]byte
	PutUint32BE(order[:], 0x01020304)
	if !bytes.Equal(order[:4], []byte{1, 2, 3, 4}) {
		t.Fatalf("PutUint32BE = %x", order[:4])
	}
	PutUint32LE(order[:], 0x01020304)
	if !bytes.Equal(order[:4], []byte{4, 3, 2, 1}) {
		t.Fatalf("PutUint32LE = %x", order[:4])
	}
	if got := Uint64BE([]byte{1, 0, 0, 0, 0, 0, 0, 2}); got != 0x0100000000000002 {
		t.Fatalf("Uint64BE = %#x", got)
	}
	if got := Uint16BE([]byte{0xab, 0xcd}); got != 0xabcd {
		t.Fatalf("Uint16BE = %#x", got)
	}
	if got := Uint16LE([]byte{0xab, 0xcd}); got != 0xcdab {
		t.Fatalf("Uint16LE = %#x", got)
	}
}
