package deflate

import (
	"bytes"
	"fmt"
	"io"
	"math/rand"
	"strings"
	"testing"
)

// decodeAny runs every decoder variant over src and reports the outcomes. It
// only fails the test if a decoder panics (which would abort the test anyway)
// or returns an implausibly large output for a tiny input.
func decodeAny(t *testing.T, src []byte, label string) {
	t.Helper()
	const maxPlausible = 4 << 20

	if got, err := DecodeAll(src, nil); err == nil && len(got) > maxPlausible {
		t.Fatalf("%s: raw DecodeAll produced %d bytes from %d input bytes", label, len(got), len(src))
	}
	if rc, err := NewReader(bytes.NewReader(src)); err == nil {
		got, rerr := io.ReadAll(rc)
		if rerr == nil && len(got) > maxPlausible {
			t.Fatalf("%s: raw stream produced %d bytes from %d input bytes", label, len(got), len(src))
		}
		_ = rc.Close()
	}
	if rc, err := NewZlibReader(bytes.NewReader(src)); err == nil {
		got, rerr := io.ReadAll(rc)
		if rerr == nil && len(got) > maxPlausible {
			t.Fatalf("%s: zlib stream produced %d bytes from %d input bytes", label, len(got), len(src))
		}
		_ = rc.Close()
	}
	if rc, err := NewGzipReader(bytes.NewReader(src)); err == nil {
		got, rerr := io.ReadAll(rc)
		if rerr == nil && len(got) > maxPlausible {
			t.Fatalf("%s: gzip stream produced %d bytes from %d input bytes", label, len(got), len(src))
		}
		_ = rc.Close()
	}
}

func TestTruncatedStreamsEveryCut(t *testing.T) {
	payload := []byte(strings.Repeat("truncate me at every single byte! 0123456789 ", 40))
	payload = append(payload, bytes.Repeat([]byte{0, 1, 2, 3, 255}, 60)...)

	// Raw streams from our encoder and from stdlib: every strict prefix must
	// fail to decode.
	for _, tc := range []struct {
		name string
		comp []byte
	}{
		{"our-default", mustEncodeAll(t, payload, Default)},
		{"our-fastest", mustEncodeAll(t, payload, Fastest)},
		{"our-stored", mustEncodeAll(t, payload, NoCompression)},
		{"std-level1", stdFlateCompress(t, payload, 1)},
		{"std-level6", stdFlateCompress(t, payload, 6)},
		{"std-level9", stdFlateCompress(t, payload, 9)},
	} {
		checkOurRaw(t, tc.comp, payload, tc.name+" full")
		for cut := 0; cut < len(tc.comp); cut++ {
			prefix := tc.comp[:cut]
			if got, err := DecodeAll(prefix, nil); err == nil {
				t.Fatalf("%s: raw truncation at %d/%d unexpectedly succeeded (%d bytes)", tc.name, cut, len(tc.comp), len(got))
			}
			rc, err := NewReader(bytes.NewReader(prefix))
			if err != nil {
				t.Fatalf("%s: NewReader at cut %d: %v", tc.name, cut, err)
			}
			if got, err := io.ReadAll(rc); err == nil {
				t.Fatalf("%s: raw stream truncation at %d/%d unexpectedly succeeded (%d bytes)", tc.name, cut, len(tc.comp), len(got))
			}
		}
	}

	// zlib streams: every strict prefix must fail (either at open or read).
	for _, tc := range []struct {
		name string
		comp []byte
	}{
		{"our-zlib", mustZlibEncode(t, payload, Default)},
		{"std-zlib", stdZlibCompress(t, payload, 6)},
	} {
		checkOurZlib(t, tc.comp, payload, tc.name+" full")
		for cut := 0; cut < len(tc.comp); cut++ {
			rc, err := NewZlibReader(bytes.NewReader(tc.comp[:cut]))
			if err == nil {
				_, err = io.ReadAll(rc)
			}
			if err == nil {
				t.Fatalf("%s: zlib truncation at %d/%d unexpectedly succeeded", tc.name, cut, len(tc.comp))
			}
		}
	}

	// Single-member gzip: every strict prefix must fail.
	for _, tc := range []struct {
		name string
		comp []byte
	}{
		{"our-gzip", mustGzipEncode(t, payload, Default)},
		{"std-gzip", stdGzipCompress(t, payload, 6)},
	} {
		checkOurGzip(t, tc.comp, payload, tc.name+" full")
		for cut := 0; cut < len(tc.comp); cut++ {
			rc, err := NewGzipReader(bytes.NewReader(tc.comp[:cut]))
			if err == nil {
				_, err = io.ReadAll(rc)
			}
			if err == nil {
				t.Fatalf("%s: gzip truncation at %d/%d unexpectedly succeeded", tc.name, cut, len(tc.comp))
			}
		}
	}

	// Multi-member gzip: cuts inside either member fail; the only cut that may
	// succeed is exactly at the end of the first complete member.
	p1 := []byte(strings.Repeat("first member ", 30))
	p2 := []byte(strings.Repeat("second member payload ", 25))
	m1 := stdGzipCompress(t, p1, 6)
	m2 := stdGzipCompress(t, p2, 1)
	both := append(append([]byte(nil), m1...), m2...)
	for cut := 0; cut < len(both); cut++ {
		rc, err := NewGzipReader(bytes.NewReader(both[:cut]))
		if err == nil {
			got, rerr := io.ReadAll(rc)
			err = rerr
			if err == nil {
				if cut == len(m1) {
					checkBytes(t, "cut at member boundary", got, p1)
					continue
				}
				t.Fatalf("multi-member gzip truncation at %d unexpectedly succeeded", cut)
			}
		}
		if cut == len(m1) {
			t.Fatalf("multi-member gzip at member boundary failed: %v", err)
		}
	}
}

func TestRawTrailingBytesIgnored(t *testing.T) {
	payload := []byte(strings.Repeat("raw trailing bytes ", 20))
	comp := append(mustEncodeAll(t, payload, Default), []byte{0xde, 0xad, 0xbe, 0xef, 1, 2, 3}...)
	got, err := DecodeAll(comp, nil)
	if err != nil {
		t.Fatalf("raw stream with trailing bytes: %v", err)
	}
	checkBytes(t, "raw trailing bytes", got, payload)
}

func TestMutationsAndGarbageNeverPanic(t *testing.T) {
	payload := []byte(strings.Repeat("mutation testing payload; the quick brown fox jumps over the lazy dog. 0123456789 ", 60))
	raw := mustEncodeAll(t, payload, Default)
	zcomp := stdZlibCompress(t, payload, 6)
	gcomp := stdGzipCompress(t, payload, 6)

	rng := rand.New(rand.NewSource(0x5eed))
	mutate := func(src []byte) []byte {
		out := append([]byte(nil), src...)
		switch rng.Intn(5) {
		case 0: // single bit flip
			if len(out) > 0 {
				i := rng.Intn(len(out))
				out[i] ^= 1 << uint(rng.Intn(8))
			}
		case 1: // several bit flips
			for k := 0; k < 1+rng.Intn(4) && len(out) > 0; k++ {
				i := rng.Intn(len(out))
				out[i] ^= 1 << uint(rng.Intn(8))
			}
		case 2: // random byte replacement
			if len(out) > 0 {
				out[rng.Intn(len(out))] = byte(rng.Intn(256))
			}
		case 3: // truncate
			if len(out) > 0 {
				out = out[:rng.Intn(len(out))]
			}
		case 4: // append random garbage
			n := 1 + rng.Intn(16)
			for k := 0; k < n; k++ {
				out = append(out, byte(rng.Intn(256)))
			}
		}
		return out
	}

	for iter := 0; iter < 400; iter++ {
		decodeAny(t, mutate(raw), "raw mutation")
		decodeAny(t, mutate(zcomp), "zlib mutation")
		decodeAny(t, mutate(gcomp), "gzip mutation")
	}

	// Random garbage, both bare and behind valid zlib/gzip headers.
	zlibHdr := []byte{0x78, 0x9c}
	gzipHdr := []byte{0x1f, 0x8b, 8, 0, 0, 0, 0, 0, 0, 0xff}
	for iter := 0; iter < 400; iter++ {
		n := rng.Intn(300)
		garbage := make([]byte, n)
		rng.Read(garbage)
		decodeAny(t, garbage, "random garbage")
		decodeAny(t, append(append([]byte(nil), zlibHdr...), garbage...), "zlib header + garbage")
		decodeAny(t, append(append([]byte(nil), gzipHdr...), garbage...), "gzip header + garbage")
	}

	// Deterministic list of short garbage prefixes/patterns.
	patterns := [][]byte{
		{0}, {0xff}, {0x00, 0x00}, {0xff, 0xff}, {0x01, 0x00, 0x00}, {0x05},
		{0x78, 0x9c}, {0x1f, 0x8b}, {0x1f, 0x8b, 0x08, 0x00},
		bytes.Repeat([]byte{0xaa}, 32), bytes.Repeat([]byte{0x55}, 33),
	}
	for _, p := range patterns {
		decodeAny(t, p, "pattern garbage")
	}
}

func TestSampledTruncationLargeStream(t *testing.T) {
	sets := makeDatasets()
	var large []byte
	for _, ds := range sets {
		if ds.name == "large" {
			large = ds.data
		}
	}
	comp := mustEncodeAll(t, large, Default)
	if len(comp) < 1000 {
		t.Fatalf("large fixture compressed to only %d bytes", len(comp))
	}
	cuts := []int{0, 1, 2, len(comp) / 7, len(comp) / 3, len(comp) / 2, len(comp) - 2, len(comp) - 1}
	for cut := 0; cut < len(comp); cut += 997 {
		cuts = append(cuts, cut)
	}
	for _, cut := range cuts {
		if cut < 0 || cut >= len(comp) {
			continue
		}
		if _, err := DecodeAll(comp[:cut], nil); err == nil {
			t.Fatalf("large stream truncation at %d/%d unexpectedly succeeded", cut, len(comp))
		}
	}
}

func mustEncodeAll(t *testing.T, src []byte, level Level) []byte {
	t.Helper()
	out, err := EncodeAll(src, nil, level)
	if err != nil {
		t.Fatalf("EncodeAll: %v", err)
	}
	return out
}

func mustZlibEncode(t *testing.T, src []byte, level Level) []byte {
	t.Helper()
	var buf bytes.Buffer
	w, err := NewZlibWriter(&buf, level)
	if err != nil {
		t.Fatal(err)
	}
	if len(src) > 0 {
		if _, err := w.Write(src); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func mustGzipEncode(t *testing.T, src []byte, level Level) []byte {
	t.Helper()
	var buf bytes.Buffer
	w, err := NewGzipWriter(&buf, level)
	if err != nil {
		t.Fatal(err)
	}
	if len(src) > 0 {
		if _, err := w.Write(src); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func makeRandomBlob(rng *rand.Rand, iter int) []byte {
	n := rng.Intn(70000)
	if iter%7 == 0 {
		n = rng.Intn(300000)
	}
	dict := [][]byte{
		[]byte("the "), []byte("quick "), []byte("brown "), []byte("fox "),
		[]byte("alpha"), []byte("beta"), []byte("gamma"), []byte("engine"),
		[]byte("deflate "), []byte("0123456789"),
	}
	data := make([]byte, 0, n)
	for len(data) < n {
		remain := n - len(data)
		switch rng.Intn(6) {
		case 0: // incompressible random chunk
			k := 1 + rng.Intn(64)
			if k > remain {
				k = remain
			}
			start := len(data)
			data = append(data, make([]byte, k)...)
			rng.Read(data[start:])
		case 1: // repeated byte run
			b := byte(rng.Intn(256))
			k := 1 + rng.Intn(300)
			if k > remain {
				k = remain
			}
			for i := 0; i < k; i++ {
				data = append(data, b)
			}
		case 2: // dictionary words repeated
			w := dict[rng.Intn(len(dict))]
			k := 1 + rng.Intn(40)
			if k*len(w) > remain {
				k = remain / len(w)
			}
			for i := 0; i < k; i++ {
				data = append(data, w...)
			}
		case 3: // back-reference copy (may overlap)
			if len(data) > 4 {
				d := 1 + rng.Intn(len(data))
				if d > 32768 {
					d = 32768
				}
				k := 1 + rng.Intn(300)
				if k > remain {
					k = remain
				}
				for i := 0; i < k; i++ {
					data = append(data, data[len(data)-d])
				}
			}
		case 4: // small-alphabet literals
			k := 1 + rng.Intn(200)
			if k > remain {
				k = remain
			}
			for i := 0; i < k; i++ {
				data = append(data, byte('a'+rng.Intn(4)))
			}
		default: // zeros
			k := 1 + rng.Intn(1000)
			if k > remain {
				k = remain
			}
			for i := 0; i < k; i++ {
				data = append(data, 0)
			}
		}
	}
	return data
}

func TestRandomizedRoundTripDifferential(t *testing.T) {
	rng := rand.New(rand.NewSource(0x5eed))
	stdLevels := []int{0, 1, 6, 9, -2, -1}
	for iter := 0; iter < 60; iter++ {
		data := makeRandomBlob(rng, iter)
		level := Level(rng.Intn(10))
		comp, err := EncodeAll(data, nil, level)
		if err != nil {
			t.Fatalf("iter %d: EncodeAll(level %d): %v", iter, level, err)
		}
		want := data
		got := stdDecodeFlate(t, comp)
		checkBytes(t, fmt.Sprintf("iter %d level %d stdlib decode", iter, level), got, want)
		checkOurRaw(t, comp, want, fmt.Sprintf("iter %d level %d self decode", iter, level))

		stdLevel := stdLevels[rng.Intn(len(stdLevels))]
		stdComp := stdFlateCompress(t, data, stdLevel)
		checkOurRaw(t, stdComp, want, fmt.Sprintf("iter %d stdlib level %d", iter, stdLevel))
	}
}

// End of mutation and robustness tests.
