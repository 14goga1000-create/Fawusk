package zstd

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func readTestFile(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return b
}

var fixtureNames = []string{"text", "random", "repeat", "small", "mixed"}
var fixtureLevels = []string{"fast", "default", "best", "stream"}

func TestXXH64(t *testing.T) {
	cases := []struct {
		in   string
		want uint64
	}{
		{"", 0xEF46DB3751D8E999},
		{"a", 0xD24EC4F1A98C6E5B},
		{"abc", 0x44BC2CF5AD770999},
		{"The quick brown fox jumps over the lazy dog", 0x0B242D361FDA71BC},
	}
	for _, c := range cases {
		if got := xxh64Sum([]byte(c.in)); got != c.want {
			t.Errorf("xxh64(%q) = %#x, want %#x", c.in, got, c.want)
		}
		// streaming update in odd chunks must match
		var st xxh64State
		st.reset()
		b := []byte(c.in)
		for len(b) > 0 {
			n := 7
			if n > len(b) {
				n = len(b)
			}
			st.update(b[:n])
			b = b[n:]
		}
		if got := st.digest(); got != c.want {
			t.Errorf("streaming xxh64(%q) = %#x, want %#x", c.in, got, c.want)
		}
	}
	// larger input, one-shot vs streaming
	big := make([]byte, 1000)
	for i := range big {
		big[i] = byte(i*31 + 7)
	}
	var st xxh64State
	st.reset()
	for i := 0; i < len(big); i += 13 {
		e := i + 13
		if e > len(big) {
			e = len(big)
		}
		st.update(big[i:e])
	}
	if xxh64Sum(big) != st.digest() {
		t.Errorf("streaming xxh64 mismatch on large input")
	}
}

func TestDecodeGolden(t *testing.T) {
	d, _ := NewDecoder(DecodeOptions{})
	for _, name := range fixtureNames {
		raw := readTestFile(t, "raw_"+name+".bin")
		for _, lvl := range fixtureLevels {
			fn := "zstd_" + name + "_" + lvl + ".zst"
			comp := readTestFile(t, fn)
			// package-level DecodeAll
			got, err := DecodeAll(comp, nil, DecodeOptions{})
			if err != nil {
				t.Fatalf("%s: DecodeAll error: %v", fn, err)
			}
			if !bytes.Equal(got, raw) {
				t.Fatalf("%s: DecodeAll mismatch (got %d bytes, want %d)", fn, len(got), len(raw))
			}
			// reusable decoder method with non-empty dst prefix
			out, err := d.DecodeAll(comp, []byte("prefix:"))
			if err != nil {
				t.Fatalf("%s: method DecodeAll error: %v", fn, err)
			}
			if !bytes.Equal(out, append([]byte("prefix:"), raw...)) {
				t.Fatalf("%s: method DecodeAll mismatch", fn)
			}
			// streaming reader
			dec, err := NewReader(bytes.NewReader(comp), DecodeOptions{})
			if err != nil {
				t.Fatalf("%s: NewReader error: %v", fn, err)
			}
			streamed, err := io.ReadAll(dec)
			if err != nil {
				t.Fatalf("%s: streaming ReadAll error: %v", fn, err)
			}
			if err := dec.Close(); err != nil {
				t.Fatalf("%s: Close error: %v", fn, err)
			}
			if !bytes.Equal(streamed, raw) {
				t.Fatalf("%s: streaming mismatch", fn)
			}
		}
	}
}

func TestDecodeGoldenSmallChunks(t *testing.T) {
	raw := readTestFile(t, "raw_mixed.bin")
	for _, lvl := range fixtureLevels {
		fn := "zstd_mixed_" + lvl + ".zst"
		comp := readTestFile(t, fn)
		dec, err := NewReader(bytes.NewReader(comp), DecodeOptions{})
		if err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		buf := make([]byte, 13)
		for {
			n, err := dec.Read(buf)
			if n > 0 {
				out.Write(buf[:n])
			}
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatalf("%s: read error: %v", fn, err)
			}
		}
		if !bytes.Equal(out.Bytes(), raw) {
			t.Fatalf("%s: small-chunk streaming mismatch", fn)
		}
	}
}

func TestDecodeMultiframe(t *testing.T) {
	comp := readTestFile(t, "zstd_multiframe.bin")
	want := []byte("first frame second frame")
	got, err := DecodeAll(comp, nil, DecodeOptions{})
	if err != nil {
		t.Fatalf("DecodeAll: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	dec, err := NewReader(bytes.NewReader(comp), DecodeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(dec)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if !bytes.Equal(out, want) {
		t.Fatalf("streaming got %q, want %q", out, want)
	}
}

func TestFixtureHeaders(t *testing.T) {
	// sanity check on fixture magic/leading bytes
	comp := readTestFile(t, "zstd_text_default.zst")
	if binary.LittleEndian.Uint32(comp[:4]) != zstdMagic {
		t.Fatalf("unexpected magic")
	}
	// skippable-only stream decodes to empty
	skip := []byte{0x50, 0x2a, 0x4d, 0x18, 3, 0, 0, 0, 9, 8, 7}
	got, err := DecodeAll(skip, nil, DecodeOptions{})
	if err != nil || len(got) != 0 {
		t.Fatalf("skippable only: got %v err %v", got, err)
	}
	if _, err := DecodeAll(nil, nil, DecodeOptions{}); err != nil {
		t.Fatalf("empty input: %v", err)
	}
}

var _ = errors.Is
