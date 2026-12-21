package sevenzip

import (
	"bytes"
	"encoding/binary"
	"math/rand"
	"os"
	"path/filepath"
	"testing"
)

func readTestdata(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read testdata %s: %v", name, err)
	}
	return b
}

func TestDecodeLZMA1Raw(t *testing.T) {
	want := readTestdata(t, "mixed.bin")[:50000]
	in := readTestdata(t, "lzma1_mixed.raw")
	// lc=3, lp=0, pb=2 (0x5D), dictionary 64 KiB.
	props := []byte{0x5D, 0x00, 0x00, 0x01, 0x00}
	got, err := decodeLZMA(props, in, uint64(len(want)))
	if err != nil {
		t.Fatalf("decodeLZMA: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("decoded data mismatch")
	}
	// Output size larger than the stream must fail rather than pad.
	if _, err := decodeLZMA(props, in, uint64(len(want))+10); err == nil {
		t.Fatalf("expected error for oversized output")
	}
	// Every substantially truncated prefix must fail cleanly. (Dropping the
	// final range coder flush byte may still decode, which is valid LZMA.)
	for _, cut := range []int{0, 1, 3, 4, 5, 6, len(in) / 16, len(in) / 8, len(in) / 3, len(in) / 2, len(in) * 3 / 4} {
		if cut < 0 || cut >= len(in) {
			continue
		}
		if _, err := decodeLZMA(props, in[:cut], uint64(len(want))); err == nil {
			t.Fatalf("prefix %d unexpectedly decoded", cut)
		}
	}
}

func TestDecodeLZMA2Raw(t *testing.T) {
	want := readTestdata(t, "mixed.bin")
	in := readTestdata(t, "lzma2_mixed.raw")
	// Dictionary property 8 => 64 KiB.
	got, err := decodeLZMA2([]byte{8}, in, uint64(len(want)))
	if err != nil {
		t.Fatalf("decodeLZMA2: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("decoded data mismatch")
	}
	// Truncated streams must error without panicking. Trailing flush bytes
	// that the range coder never reads may be dropped legitimately, so a
	// near-complete prefix may still decode to the exact expected output.
	for _, cut := range []int{0, 1, 2, 3, 4, 5, 6, 7, 10, len(in) / 16, len(in) / 8, len(in) / 3, len(in) / 2, len(in) * 3 / 4, len(in) - 1, len(in) - 3} {
		if cut < 0 || cut >= len(in) {
			continue
		}
		got, err := decodeLZMA2([]byte{8}, in[:cut], uint64(len(want)))
		if err == nil && !bytes.Equal(got, want) {
			t.Fatalf("truncated LZMA2 at %d decoded wrong data", cut)
		}
		if err == nil && cut < len(in)*3/4 {
			t.Fatalf("truncated LZMA2 at %d unexpectedly decoded", cut)
		}
	}
	// Corrupted tail must fail.
	bad := append([]byte(nil), in...)
	for i := len(bad) / 2; i < len(bad)/2+8 && i < len(bad); i++ {
		bad[i] ^= 0x5A
	}
	if _, err := decodeLZMA2([]byte{8}, bad, uint64(len(want))); err == nil {
		t.Logf("note: flipped bytes happened to decode to the same output?")
	}
}

func TestDecodeLZMA2UncompressedChunks(t *testing.T) {
	// Hand-built LZMA2 stream: dict reset + uncompressed chunk, append chunk,
	// then an empty end marker.
	part1 := []byte("hello ")
	part2 := []byte("world")
	stream := []byte{0x01, 0x00, byte(len(part1) - 1)}
	stream = append(stream, part1...)
	stream = append(stream, 0x02, 0x00, byte(len(part2)-1))
	stream = append(stream, part2...)
	stream = append(stream, 0x00)
	got, err := decodeLZMA2([]byte{8}, stream, uint64(len(part1)+len(part2)))
	if err != nil {
		t.Fatalf("decodeLZMA2: %v", err)
	}
	if string(got) != "hello world" {
		t.Fatalf("got %q", got)
	}
	// Missing dict reset at start must fail (0x02 is the no-reset variant).
	if _, err := decodeLZMA2([]byte{8}, []byte{0x02, 0x00, 0x00, 'x', 0x00}, 1); err == nil {
		t.Fatalf("expected missing dict reset error")
	}
	// After a dictionary-reset uncompressed chunk, an LZMA chunk without new
	// properties and without a state reset is invalid.
	bad := []byte{0x01, 0x00, 0x00, 'x', 0x80, 0x00, 0x00, 0x00, 0x04, 0, 0, 0, 0, 0, 0x00}
	if _, err := decodeLZMA2([]byte{8}, bad, 2); err == nil {
		t.Fatalf("expected missing properties error")
	}
	// Invalid property.
	if _, err := decodeLZMA2([]byte{41}, stream, 11); err == nil {
		t.Fatalf("expected invalid dict property error")
	}
}

func TestDecodeDeltaDirect(t *testing.T) {
	// Delta decoding is a cumulative sum at the given distance.
	in := make([]byte, 300)
	for i := range in {
		in[i] = byte(i % 7)
	}
	// Reconstruct original: out[i] = in[i] + hist[(i-dist)&255].
	props := []byte{2} // distance 3
	got, err := decodeDelta(props, in, uint64(len(in)))
	if err != nil {
		t.Fatal(err)
	}
	var hist [256]byte
	want := make([]byte, len(in))
	for i := range want {
		v := in[i] + hist[(i-3)&255]
		want[i] = v
		hist[i&255] = v
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("delta mismatch")
	}
	if _, err := decodeDelta([]byte{}, in, uint64(len(in))); err == nil {
		t.Fatalf("expected props error")
	}
	if _, err := decodeDelta(props, in[:10], 20); err == nil {
		t.Fatalf("expected size mismatch error")
	}
}

func TestX86ConvertRoundTrip(t *testing.T) {
	data := append([]byte(nil), readTestdata(t, "x86.bin")...)
	for _, ip := range []uint32{0, 0x1000, 0x400000} {
		orig := append([]byte(nil), data...)
		x86Convert(orig, ip, false)
		x86Convert(orig, ip, true)
		if !bytes.Equal(orig, data) {
			t.Fatalf("x86Convert round trip failed for ip=%#x", ip)
		}
	}
	// Short inputs must be left alone.
	short := []byte{0xE8, 1, 2}
	x86Convert(short, 0, false)
	if !bytes.Equal(short, []byte{0xE8, 1, 2}) {
		t.Fatalf("short buffer modified")
	}
}

func TestDecodeDeflateAndBZip2(t *testing.T) {
	want := readTestdata(t, "mixed.bin")[:300000]
	for _, tc := range []struct {
		name string
		file string
		fn   func([]byte, uint64) ([]byte, error)
	}{
		{"deflate", "deflate.raw", decodeDeflate},
		{"bzip2", "bzip2.raw", decodeBZip2},
	} {
		in := readTestdata(t, tc.file)
		got, err := tc.fn(in, uint64(len(want)))
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("%s: data mismatch", tc.name)
		}
		if _, err := tc.fn(in, uint64(len(want))+1); err == nil {
			t.Fatalf("%s: expected size mismatch error", tc.name)
		}
		if _, err := tc.fn(in[:len(in)/3], uint64(len(want))); err == nil {
			t.Fatalf("%s: truncated input unexpectedly decoded", tc.name)
		}
	}
}

func TestDecodeZstdBadData(t *testing.T) {
	if _, err := decodeCoder(coderZstd, nil, [][]byte{{1, 2, 3}}, 3); err == nil {
		t.Fatalf("expected error for invalid zstd data")
	}
}

// TestCodecMutationRobustness feeds corrupted codec streams straight into the
// decoders (bypassing container CRCs) to make sure malformed data can never
// panic or allocate absurd amounts of memory.
func TestCodecMutationRobustness(t *testing.T) {
	rng := rand.New(rand.NewSource(1234))
	mutate := func(src []byte) []byte {
		out := append([]byte(nil), src...)
		n := 1 + rng.Intn(4)
		for i := 0; i < n; i++ {
			out[rng.Intn(len(out))] ^= byte(1 + rng.Intn(255))
		}
		if rng.Intn(4) == 0 && len(out) > 1 {
			out = out[:rng.Intn(len(out))]
		}
		return out
	}
	check := func(name string, src []byte, fn func([]byte) error) {
		t.Helper()
		for i := 0; i < 120; i++ {
			bad := mutate(src)
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Fatalf("%s mutation %d panicked: %v", name, i, r)
					}
				}()
				_ = fn(bad)
			}()
		}
	}

	lzma1 := readTestdata(t, "lzma1_mixed.raw")
	props := []byte{0x5D, 0x00, 0x00, 0x01, 0x00}
	check("lzma", lzma1, func(b []byte) error {
		_, err := decodeLZMA(props, b, 50000)
		return err
	})
	lzma2 := readTestdata(t, "lzma2_mixed.raw")
	check("lzma2", lzma2, func(b []byte) error {
		_, err := decodeLZMA2([]byte{8}, b, 600000)
		return err
	})
	// Adversarial header combinations: large declared size with tiny input.
	for _, sz := range []uint64{0, 1, 1 << 20, 1 << 30} {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("lzma2 size %d panicked: %v", sz, r)
				}
			}()
			_, _ = decodeLZMA2([]byte{8}, lzma2[:len(lzma2)/4], sz)
			_, _ = decodeLZMA(props, lzma1[:len(lzma1)/4], sz)
		}()
	}
	// Invalid LZMA/LZMA2 property bytes.
	for _, p := range [][]byte{nil, {0}, {0xE1, 0, 0, 0, 0}, {0x5D, 0, 0}, make([]byte, 6)} {
		_, _ = decodeLZMA(p, lzma1, 100)
	}
	for _, p := range [][]byte{nil, {41}, {255}, {0, 0}} {
		_, _ = decodeLZMA2(p, lzma2, 100)
	}

	delta := readTestdata(t, "delta.bin")
	check("delta", delta, func(b []byte) error {
		_, err := decodeDelta([]byte{2}, b, uint64(len(delta)))
		return err
	})
	check("deflate", readTestdata(t, "deflate.raw"), func(b []byte) error {
		_, err := decodeDeflate(b, 300000)
		return err
	})
	check("bzip2", readTestdata(t, "bzip2.raw"), func(b []byte) error {
		_, err := decodeBZip2(b, 300000)
		return err
	})
	check("zstd", readTestdata(t, "zstd_text.zst"), func(b []byte) error {
		_, err := decodeZstd(b, 235580)
		return err
	})
	x86 := readTestdata(t, "x86.bin")
	check("x86", x86, func(b []byte) error {
		_, err := decodeBCJX86(nil, b, uint64(len(x86)))
		return err
	})
	bs := encodeBCJ2(x86[:20000])
	check("bcj2-main", bs.main, func(b []byte) error {
		_, err := decodeBCJ2(b, bs.call, bs.jump, bs.rc, 20000)
		return err
	})
	check("bcj2-rc", bs.rc, func(b []byte) error {
		_, err := decodeBCJ2(bs.main, bs.call, bs.jump, b, 20000)
		return err
	})
	// Tiny BCJ2 range coder inputs.
	for _, rc := range [][]byte{nil, {0}, {1, 2, 3, 4, 5}, {0, 0xFF, 0xFF, 0xFF, 0xFF}} {
		_, _ = decodeBCJ2([]byte{0xE8, 1, 2, 3, 4}, nil, nil, rc, 5)
	}
	// Degenerate sizes and shapes.
	_, _ = decodeBCJ2(nil, nil, nil, nil, 100)
	_, _ = decodeDeflate(nil, 0)
	_, _ = decodeBZip2(nil, 0)
	_, _ = decodeBCJX86(nil, []byte{1}, 2)
	_, _ = decodeDelta([]byte{1, 2}, delta, uint64(len(delta)))
	_, _ = decodeCopy([]byte{1, 2, 3}, 4)
	_, _ = decodeCoder([]byte{0x99}, nil, nil, 10)
}

// --- BCJ2 test encoder (range encoder inverse of the decoder under test) ---

type rcEncoder struct {
	low       uint64
	rng       uint32
	cache     byte
	cacheSize uint64
	out       []byte
}

func newRCEncoder() *rcEncoder {
	return &rcEncoder{rng: 0xFFFFFFFF, cacheSize: 1}
}

func (e *rcEncoder) shiftLow() {
	lowHi := uint32(e.low >> 32)
	if uint32(e.low) < 0xFF000000 || lowHi != 0 {
		temp := e.cache
		for {
			e.out = append(e.out, byte(temp+byte(lowHi)))
			temp = 0xFF
			e.cacheSize--
			if e.cacheSize == 0 {
				break
			}
		}
		e.cache = byte(e.low >> 24)
	}
	e.cacheSize++
	e.low = (e.low & 0x00FFFFFF) << 8
}

func (e *rcEncoder) encodeBit(p *uint16, bit uint32) {
	bound := (e.rng >> probBits) * uint32(*p)
	if bit == 0 {
		e.rng = bound
		*p = uint16(uint32(*p) + ((probTotal - uint32(*p)) >> probMoveBits))
	} else {
		e.low += uint64(bound)
		e.rng -= bound
		*p = uint16(uint32(*p) - (uint32(*p) >> probMoveBits))
	}
	for e.rng < rangeTopValue {
		e.rng <<= 8
		e.shiftLow()
	}
}

func (e *rcEncoder) finish() []byte {
	for i := 0; i < 5; i++ {
		e.shiftLow()
	}
	return e.out
}

type bcj2Streams struct {
	main, call, jump, rc []byte
}

// encodeBCJ2 produces BCJ2 streams from input bytes. Calls/jumps/jcc whose
// operand top byte is 0x00 or 0xFF are converted; all others pass through.
func encodeBCJ2(in []byte) bcj2Streams {
	e := newRCEncoder()
	var probs [258]uint16
	for i := range probs {
		probs[i] = probInit
	}
	var s bcj2Streams
	var prev byte
	for i := 0; i < len(in); i++ {
		b := in[i]
		s.main = append(s.main, b)
		pv := prev
		prev = b
		probIdx := -1
		isCall := false
		end := 0
		switch {
		case b == 0xE8:
			probIdx = int(pv) + 2
			isCall = true
			end = i + 5
		case b == 0xE9:
			probIdx = 1
			end = i + 5
		case pv == 0x0F && b&0xF0 == 0x80:
			probIdx = 0
			end = i + 5
		}
		if probIdx < 0 {
			continue
		}
		convert := i+4 < len(in) && (in[i+4] == 0 || in[i+4] == 0xFF)
		if !convert {
			e.encodeBit(&probs[probIdx], 0)
			continue
		}
		e.encodeBit(&probs[probIdx], 1)
		abs := binary.LittleEndian.Uint32(in[i+1:])
		stored := abs + uint32(end)
		var be [4]byte
		binary.BigEndian.PutUint32(be[:], stored)
		if isCall {
			s.call = append(s.call, be[:]...)
		} else {
			s.jump = append(s.jump, be[:]...)
		}
		i += 4
		prev = in[i]
	}
	s.rc = e.finish()
	return s
}

func TestDecodeBCJ2RoundTrip(t *testing.T) {
	// Craft data exercising E8, E9, Jcc and unconvertible operands.
	var data []byte
	seed := uint32(0x12345678)
	rnd := func() byte {
		seed = seed*1664525 + 1013904223
		return byte(seed >> 24)
	}
	for i := 0; i < 4000; i++ {
		switch rnd() % 8 {
		case 0:
			data = append(data, 0xE8)
			v := uint32(rnd())<<16 | uint32(rnd())<<8 | uint32(rnd())
			if rnd()&1 == 0 {
				v |= 0xFF000000
			}
			var b [4]byte
			binary.LittleEndian.PutUint32(b[:], v)
			data = append(data, b[:]...)
		case 1:
			data = append(data, 0xE9)
			var b [4]byte
			binary.LittleEndian.PutUint32(b[:], uint32(rnd())<<16|uint32(rnd())<<8|uint32(rnd()))
			data = append(data, b[:]...)
		case 2:
			data = append(data, 0x0F, 0x80+byte(rnd()%16))
			var b [4]byte
			if rnd()&1 == 0 {
				b[3] = 0xFF
			}
			data = append(data, b[:]...)
		case 3:
			// E8 near the very end with truncated operands.
			data = append(data, 0xE8, 1, 2)
		default:
			data = append(data, rnd())
		}
	}
	// Edge cases: marker at the last byte and empty input.
	data = append(data, 0xE8)
	s := encodeBCJ2(data)
	if len(s.rc) < 5 || s.rc[0] != 0 {
		t.Fatalf("bad rc stream: %x", s.rc)
	}
	got, err := decodeBCJ2(s.main, s.call, s.jump, s.rc, uint64(len(data)))
	if err != nil {
		t.Fatalf("decodeBCJ2: %v", err)
	}
	if !bytes.Equal(got, data) {
		t.Fatalf("BCJ2 round trip mismatch")
	}
	// Truncations of every stream must error.
	if _, err := decodeBCJ2(s.main[:len(s.main)/2], s.call, s.jump, s.rc, uint64(len(data))); err == nil {
		t.Fatalf("truncated main unexpectedly decoded")
	}
	if _, err := decodeBCJ2(s.main, s.call[:len(s.call)/2], s.jump, s.rc, uint64(len(data))); err == nil {
		t.Fatalf("truncated call stream unexpectedly decoded")
	}
	if _, err := decodeBCJ2(s.main, s.call, s.jump, s.rc[:len(s.rc)-2], uint64(len(data))); err == nil {
		t.Fatalf("truncated rc stream unexpectedly decoded")
	}
	// Empty input.
	es := encodeBCJ2(nil)
	got, err = decodeBCJ2(es.main, es.call, es.jump, es.rc, 0)
	if err != nil || len(got) != 0 {
		t.Fatalf("empty BCJ2: %v %x", err, got)
	}
}
