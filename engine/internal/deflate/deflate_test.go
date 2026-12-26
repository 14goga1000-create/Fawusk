package deflate

import (
	"bytes"
	stdf "compress/flate"
	stdg "compress/gzip"
	stdz "compress/zlib"
	"encoding/binary"
	"errors"
	"hash/adler32"
	"hash/crc32"
	"io"
	"math/rand"
	"sort"
	"strings"
	"testing"
)

// ---------------------------------------------------------------------------
// Helpers and datasets
// ---------------------------------------------------------------------------

type testDataset struct {
	name string
	data []byte
}

func makeDatasets() []testDataset {
	rng := rand.New(rand.NewSource(20261221))
	random := make([]byte, 96*1024)
	rng.Read(random)

	textBase := "The quick brown fox jumps over the lazy dog. DEFLATE (RFC 1951) compresses streams of bytes; zlib adds Adler-32 and gzip adds CRC32 plus ISIZE. "
	text := []byte(strings.Repeat(textBase, 1200))

	repeat := bytes.Repeat([]byte("abcdefgh"), 12000)
	zeros := make([]byte, 128*1024+123)

	large := make([]byte, 0, 320*1024)
	for i := 0; i < 4; i++ {
		large = append(large, text[:48000]...)
		large = append(large, random[i*20000:(i+1)*20000]...)
		large = append(large, bytes.Repeat([]byte{byte('A' + i), byte('0' + i)}, 4000)...)
	}

	first := make([]byte, 32768)
	rng.Read(first)
	longDist := make([]byte, 0, len(first)*2+24)
	longDist = append(longDist, first...)
	longDist = append(longDist, first...)
	longDist = append(longDist, []byte("tail-tail-tail-tail")...)

	allBytes := make([]byte, 0, 256*64)
	for i := 0; i < 64; i++ {
		for b := 0; b < 256; b++ {
			allBytes = append(allBytes, byte(b))
		}
	}

	return []testDataset{
		{"empty", []byte{}},
		{"one", []byte("x")},
		{"short", []byte("hello, deflate!")},
		{"text", text},
		{"repeat", repeat},
		{"zeros", zeros},
		{"random", random},
		{"large", large},
		{"longdist", longDist},
		{"allbytes", allBytes},
	}
}

func stdFlateCompress(t testing.TB, data []byte, level int) []byte {
	t.Helper()
	var buf bytes.Buffer
	w, err := stdf.NewWriter(&buf, level)
	if err != nil {
		t.Fatalf("stdlib flate.NewWriter(%d): %v", level, err)
	}
	if len(data) > 0 {
		if _, err := w.Write(data); err != nil {
			t.Fatalf("stdlib flate write: %v", err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatalf("stdlib flate close: %v", err)
	}
	return buf.Bytes()
}

func stdZlibCompress(t testing.TB, data []byte, level int) []byte {
	t.Helper()
	var buf bytes.Buffer
	w, err := stdz.NewWriterLevel(&buf, level)
	if err != nil {
		t.Fatalf("stdlib zlib.NewWriterLevel(%d): %v", level, err)
	}
	if len(data) > 0 {
		if _, err := w.Write(data); err != nil {
			t.Fatalf("stdlib zlib write: %v", err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatalf("stdlib zlib close: %v", err)
	}
	return buf.Bytes()
}

func stdGzipCompress(t testing.TB, data []byte, level int) []byte {
	t.Helper()
	var buf bytes.Buffer
	w, err := stdg.NewWriterLevel(&buf, level)
	if err != nil {
		t.Fatalf("stdlib gzip.NewWriterLevel(%d): %v", level, err)
	}
	if len(data) > 0 {
		if _, err := w.Write(data); err != nil {
			t.Fatalf("stdlib gzip write: %v", err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatalf("stdlib gzip close: %v", err)
	}
	return buf.Bytes()
}

func stdDecodeFlate(t testing.TB, comp []byte) []byte {
	t.Helper()
	r := stdf.NewReader(bytes.NewReader(comp))
	got, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("stdlib flate decode: %v", err)
	}
	return got
}

func stdDecodeZlib(t testing.TB, comp []byte) []byte {
	t.Helper()
	r, err := stdz.NewReader(bytes.NewReader(comp))
	if err != nil {
		t.Fatalf("stdlib zlib open: %v", err)
	}
	got, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("stdlib zlib decode: %v", err)
	}
	return got
}

func stdDecodeGzip(t testing.TB, comp []byte) []byte {
	t.Helper()
	r, err := stdg.NewReader(bytes.NewReader(comp))
	if err != nil {
		t.Fatalf("stdlib gzip open: %v", err)
	}
	got, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("stdlib gzip decode: %v", err)
	}
	return got
}

func checkBytes(t testing.TB, label string, got, want []byte) {
	t.Helper()
	if !bytes.Equal(got, want) {
		t.Fatalf("%s: data mismatch (got %d bytes, want %d bytes)", label, len(got), len(want))
	}
}

func checkOurRaw(t testing.TB, comp, want []byte, label string) {
	t.Helper()
	rc, err := NewReader(bytes.NewReader(comp))
	if err != nil {
		t.Fatalf("%s: NewReader: %v", label, err)
	}
	got, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("%s: ReadAll: %v", label, err)
	}
	if err := rc.Close(); err != nil {
		t.Fatalf("%s: Close: %v", label, err)
	}
	checkBytes(t, label+" stream", got, want)

	prefix := []byte("pre:")
	got2, err := DecodeAll(comp, append([]byte(nil), prefix...))
	if err != nil {
		t.Fatalf("%s: DecodeAll: %v", label, err)
	}
	if !bytes.HasPrefix(got2, prefix) {
		t.Fatalf("%s: DecodeAll did not preserve dst prefix", label)
	}
	checkBytes(t, label+" DecodeAll", got2[len(prefix):], want)
}

func checkOurZlib(t testing.TB, comp, want []byte, label string) {
	t.Helper()
	rc, err := NewZlibReader(bytes.NewReader(comp))
	if err != nil {
		t.Fatalf("%s: NewZlibReader: %v", label, err)
	}
	got, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("%s: ReadAll: %v", label, err)
	}
	_ = rc.Close()
	checkBytes(t, label, got, want)
}

func checkOurGzip(t testing.TB, comp, want []byte, label string) {
	t.Helper()
	rc, err := NewGzipReader(bytes.NewReader(comp))
	if err != nil {
		t.Fatalf("%s: NewGzipReader: %v", label, err)
	}
	got, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("%s: ReadAll: %v", label, err)
	}
	_ = rc.Close()
	checkBytes(t, label, got, want)
}

type chunkReader struct {
	r   io.Reader
	max int
}

func (c *chunkReader) Read(p []byte) (int, error) {
	if len(p) > c.max {
		p = p[:c.max]
	}
	return c.r.Read(p)
}

type trackWriter struct {
	buf    bytes.Buffer
	closed bool
}

func (t *trackWriter) Write(p []byte) (int, error) { return t.buf.Write(p) }
func (t *trackWriter) Close() error {
	t.closed = true
	return nil
}

var (
	_ io.WriteCloser = (*Writer)(nil)
	_ io.WriteCloser = (*ZlibWriter)(nil)
	_ io.WriteCloser = (*GzipWriter)(nil)
)

// ---------------------------------------------------------------------------
// Golden decompression of stdlib-produced streams
// ---------------------------------------------------------------------------

func TestGoldenDecodeStdlib(t *testing.T) {
	sets := makeDatasets()
	// Includes stdlib-only level values: DefaultCompression (-1) and
	// HuffmanOnly (-2, literal-only blocks with no distance codes).
	for _, level := range []int{stdf.NoCompression, stdf.BestSpeed, stdf.DefaultCompression, 6, stdf.HuffmanOnly, stdf.BestCompression} {
		for _, ds := range sets {
			label := ds.name
			comp := stdFlateCompress(t, ds.data, level)
			checkOurRaw(t, comp, ds.data, "flate L"+itoa(level)+" "+label)
			zcomp := stdZlibCompress(t, ds.data, level)
			checkOurZlib(t, zcomp, ds.data, "zlib L"+itoa(level)+" "+label)
			gcomp := stdGzipCompress(t, ds.data, level)
			checkOurGzip(t, gcomp, ds.data, "gzip L"+itoa(level)+" "+label)
		}
	}
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	neg := v < 0
	if neg {
		v = -v
	}
	for v > 0 {
		i--
		b[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// TestGoldenDecodeChunked feeds stdlib streams through tiny readers so byte
// boundaries, accumulator refills and trailer crossings are exercised.
func TestGoldenDecodeChunked(t *testing.T) {
	sets := makeDatasets()
	byName := map[string][]byte{}
	for _, ds := range sets {
		byName[ds.name] = ds.data
	}
	for _, name := range []string{"text", "random", "longdist", "large"} {
		data := byName[name]
		for _, level := range []int{0, 1, 6, 9} {
			for _, chunk := range []int{1, 3, 17} {
				comp := stdFlateCompress(t, data, level)
				rc, err := NewReader(&chunkReader{r: bytes.NewReader(comp), max: chunk})
				if err != nil {
					t.Fatal(err)
				}
				got, err := io.ReadAll(rc)
				if err != nil {
					t.Fatalf("raw chunked %s L%d chunk %d: %v", name, level, chunk, err)
				}
				checkBytes(t, "raw chunked", got, data)

				zcomp := stdZlibCompress(t, data, level)
				zr, err := NewZlibReader(&chunkReader{r: bytes.NewReader(zcomp), max: chunk})
				if err != nil {
					t.Fatalf("zlib chunked open %s L%d chunk %d: %v", name, level, chunk, err)
				}
				got, err = io.ReadAll(zr)
				if err != nil {
					t.Fatalf("zlib chunked %s L%d chunk %d: %v", name, level, chunk, err)
				}
				checkBytes(t, "zlib chunked", got, data)

				gcomp := stdGzipCompress(t, data, level)
				gr, err := NewGzipReader(&chunkReader{r: bytes.NewReader(gcomp), max: chunk})
				if err != nil {
					t.Fatalf("gzip chunked open %s L%d chunk %d: %v", name, level, chunk, err)
				}
				got, err = io.ReadAll(gr)
				if err != nil {
					t.Fatalf("gzip chunked %s L%d chunk %d: %v", name, level, chunk, err)
				}
				checkBytes(t, "gzip chunked", got, data)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Our encoder checked against stdlib decoders and our decoder
// ---------------------------------------------------------------------------

func TestEncoderCrossStdlib(t *testing.T) {
	sets := makeDatasets()
	levels := []Level{NoCompression, Fastest, Default, Best, Level(9)}
	for _, level := range levels {
		for _, ds := range sets {
			label := ds.name + " level " + itoa(int(level))

			raw, err := EncodeAll(ds.data, nil, level)
			if err != nil {
				t.Fatalf("%s: EncodeAll: %v", label, err)
			}
			checkBytes(t, label+" stdlib flate", stdDecodeFlate(t, raw), ds.data)
			checkOurRaw(t, raw, ds.data, label+" self flate")

			// zlib writer
			var zbuf bytes.Buffer
			zw, err := NewZlibWriter(&zbuf, level)
			if err != nil {
				t.Fatalf("%s: NewZlibWriter: %v", label, err)
			}
			if len(ds.data) > 0 {
				if _, err := zw.Write(ds.data); err != nil {
					t.Fatalf("%s: zlib Write: %v", label, err)
				}
			}
			if err := zw.Close(); err != nil {
				t.Fatalf("%s: zlib Close: %v", label, err)
			}
			checkBytes(t, label+" stdlib zlib", stdDecodeZlib(t, zbuf.Bytes()), ds.data)
			checkOurZlib(t, zbuf.Bytes(), ds.data, label+" self zlib")

			// gzip writer
			var gbuf bytes.Buffer
			gw, err := NewGzipWriter(&gbuf, level)
			if err != nil {
				t.Fatalf("%s: NewGzipWriter: %v", label, err)
			}
			if len(ds.data) > 0 {
				if _, err := gw.Write(ds.data); err != nil {
					t.Fatalf("%s: gzip Write: %v", label, err)
				}
			}
			if err := gw.Close(); err != nil {
				t.Fatalf("%s: gzip Close: %v", label, err)
			}
			checkBytes(t, label+" stdlib gzip", stdDecodeGzip(t, gbuf.Bytes()), ds.data)
			checkOurGzip(t, gbuf.Bytes(), ds.data, label+" self gzip")
		}
	}
}

func TestEncodeAllAppendsToDst(t *testing.T) {
	src := []byte(strings.Repeat("append-to-destination ", 100))
	prefix := []byte("PREFIX")
	out, err := EncodeAll(src, append([]byte(nil), prefix...), Default)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(out, prefix) {
		t.Fatalf("EncodeAll did not preserve dst prefix")
	}
	got, err := DecodeAll(out[len(prefix):], nil)
	if err != nil {
		t.Fatal(err)
	}
	checkBytes(t, "EncodeAll dst", got, src)
}

func TestEncoderChunkedStreamingAndFlush(t *testing.T) {
	sets := makeDatasets()
	byName := map[string][]byte{}
	for _, ds := range sets {
		byName[ds.name] = ds.data
	}
	data := byName["large"]
	for _, level := range []Level{NoCompression, Fastest, Default, Best} {
		for _, chunkPlan := range [][]int{
			{1, 2, 3, 5, 8, 13, 21, 34, 55, 89, 144, 233, 377, 610, 987, 1597, 2584, 4181, 6765},
			{65535, 1, 65536, 4096, 100000},
		} {
			// Raw writer with periodic Flush calls.
			var tw trackWriter
			w, err := NewWriter(&tw, level)
			if err != nil {
				t.Fatal(err)
			}
			pos := 0
			ci := 0
			for pos < len(data) {
				n := chunkPlan[ci%len(chunkPlan)]
				ci++
				if pos+n > len(data) {
					n = len(data) - pos
				}
				written, err := w.Write(data[pos : pos+n])
				if err != nil || written != n {
					t.Fatalf("raw Write level %d: n=%d err=%v", level, written, err)
				}
				pos += n
				if ci%5 == 0 {
					if err := w.Flush(); err != nil {
						t.Fatalf("raw Flush level %d: %v", level, err)
					}
				}
			}
			if err := w.Close(); err != nil {
				t.Fatalf("raw Close: %v", err)
			}
			if tw.closed {
				t.Fatalf("raw Close closed the underlying writer")
			}
			_ = w.Close() // idempotent
			if _, err := w.Write([]byte("x")); !errors.Is(err, ErrClosed) {
				t.Fatalf("Write after Close: got %v, want ErrClosed", err)
			}
			if err := w.Flush(); !errors.Is(err, ErrClosed) {
				t.Fatalf("Flush after Close: got %v, want ErrClosed", err)
			}
			checkBytes(t, "raw streaming stdlib", stdDecodeFlate(t, tw.buf.Bytes()), data)
			checkOurRaw(t, tw.buf.Bytes(), data, "raw streaming self")
		}

		// Zlib writer with chunked writes and Flush.
		var ztw trackWriter
		zw, err := NewZlibWriter(&ztw, level)
		if err != nil {
			t.Fatal(err)
		}
		step := 3001
		for pos := 0; pos < len(data); pos += step {
			end := pos + step
			if end > len(data) {
				end = len(data)
			}
			if _, err := zw.Write(data[pos:end]); err != nil {
				t.Fatalf("zlib Write: %v", err)
			}
			if pos%5 == 0 {
				if err := zw.Flush(); err != nil {
					t.Fatalf("zlib Flush: %v", err)
				}
			}
		}
		if err := zw.Close(); err != nil {
			t.Fatalf("zlib Close: %v", err)
		}
		if ztw.closed {
			t.Fatalf("ZlibWriter.Close closed underlying writer")
		}
		_ = zw.Close()
		if _, err := zw.Write([]byte("x")); !errors.Is(err, ErrClosed) {
			t.Fatalf("zlib Write after Close: got %v, want ErrClosed", err)
		}
		checkBytes(t, "zlib streaming stdlib", stdDecodeZlib(t, ztw.buf.Bytes()), data)
		checkOurZlib(t, ztw.buf.Bytes(), data, "zlib streaming self")

		// Gzip writer with chunked writes and Flush.
		var gtw trackWriter
		gw, err := NewGzipWriter(&gtw, level)
		if err != nil {
			t.Fatal(err)
		}
		for pos := 0; pos < len(data); pos += step {
			end := pos + step
			if end > len(data) {
				end = len(data)
			}
			if _, err := gw.Write(data[pos:end]); err != nil {
				t.Fatalf("gzip Write: %v", err)
			}
			if pos%7 == 0 {
				if err := gw.Flush(); err != nil {
					t.Fatalf("gzip Flush: %v", err)
				}
			}
		}
		if err := gw.Close(); err != nil {
			t.Fatalf("gzip Close: %v", err)
		}
		if gtw.closed {
			t.Fatalf("GzipWriter.Close closed underlying writer")
		}
		_ = gw.Close()
		if _, err := gw.Write([]byte("x")); !errors.Is(err, ErrClosed) {
			t.Fatalf("gzip Write after Close: got %v, want ErrClosed", err)
		}
		checkBytes(t, "gzip streaming stdlib", stdDecodeGzip(t, gtw.buf.Bytes()), data)
		checkOurGzip(t, gtw.buf.Bytes(), data, "gzip streaming self")
	}
}

func TestFlushProducesDecodablePrefix(t *testing.T) {
	part1 := bytes.Repeat([]byte("hello, flushed prefix! "), 3000) // > 64 KiB, several blocks
	part2 := []byte("second half after another flush")
	full := append(append([]byte(nil), part1...), part2...)

	for _, level := range []Level{NoCompression, Fastest, Default, Best} {
		var tw trackWriter
		w, err := NewWriter(&tw, level)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(part1); err != nil {
			t.Fatal(err)
		}
		if err := w.Flush(); err != nil {
			t.Fatalf("level %d first Flush: %v", level, err)
		}
		snapshot := append([]byte(nil), tw.buf.Bytes()...)

		// The snapshot must already decode to part1 with both decoders.
		got, err := DecodeAll(snapshot, nil)
		if !errors.Is(err, ErrUnexpectedEOF) {
			t.Fatalf("level %d snapshot DecodeAll: err=%v, want ErrUnexpectedEOF", level, err)
		}
		checkBytes(t, "snapshot our prefix", got, part1)
		sr := stdf.NewReader(bytes.NewReader(snapshot))
		sgot, serr := io.ReadAll(sr)
		if serr == nil {
			t.Fatalf("level %d snapshot stdlib decode unexpectedly succeeded without error", level)
		}
		checkBytes(t, "snapshot stdlib prefix", sgot, part1)

		// Streaming reader must hand out part1 before needing more input.
		rc, err := NewReader(bytes.NewReader(snapshot))
		if err != nil {
			t.Fatal(err)
		}
		buf := make([]byte, len(part1)+16)
		n, rerr := io.ReadFull(rc, buf[:len(part1)])
		if rerr != nil || n != len(part1) {
			t.Fatalf("level %d streaming prefix read: n=%d err=%v", level, n, rerr)
		}
		checkBytes(t, "snapshot streaming prefix", buf[:len(part1)], part1)

		if _, err := w.Write(part2); err != nil {
			t.Fatal(err)
		}
		if err := w.Flush(); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		checkBytes(t, "full after flush stdlib", stdDecodeFlate(t, tw.buf.Bytes()), full)
		checkOurRaw(t, tw.buf.Bytes(), full, "full after flush self")
	}
}

// ---------------------------------------------------------------------------
// gzip multi-member and header fields
// ---------------------------------------------------------------------------

func TestGzipMultiMemberAndHeaderFields(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	part1 := []byte(strings.Repeat("first member with name, comment and extra field. ", 200))
	part2 := make([]byte, 5000)
	rng.Read(part2)
	part3 := []byte(strings.Repeat("third member is empty-header compressed data. ", 50))

	member := func(data []byte, name, comment string, extra []byte, level int) []byte {
		var buf bytes.Buffer
		w, err := stdg.NewWriterLevel(&buf, level)
		if err != nil {
			t.Fatal(err)
		}
		w.Name = name
		w.Comment = comment
		w.Extra = extra
		w.ModTime = w.ModTime.Add(12345)
		if len(data) > 0 {
			if _, err := w.Write(data); err != nil {
				t.Fatal(err)
			}
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	m1 := member(part1, "first.txt", "hello comment", []byte{1, 2, 3, 4, 5}, 6)
	m2 := member(part2, "", "", nil, 1)
	m3 := member(part3, "third.bin", "c", []byte("EXTRA"), 9)
	all := append(append(append([]byte(nil), m1...), m2...), m3...)
	want := append(append(append([]byte(nil), part1...), part2...), part3...)

	checkOurGzip(t, all, want, "multi-member gzip")

	// Chunked read across member/header/trailer boundaries.
	for _, chunk := range []int{1, 2, 7, 64} {
		rc, err := NewGzipReader(&chunkReader{r: bytes.NewReader(all), max: chunk})
		if err != nil {
			t.Fatalf("chunk %d open: %v", chunk, err)
		}
		got, err := io.ReadAll(rc)
		if err != nil {
			t.Fatalf("chunk %d read: %v", chunk, err)
		}
		checkBytes(t, "multi-member chunked", got, want)
	}
	checkBytes(t, "stdlib multi-member sanity", stdDecodeGzip(t, all), want)

	// Two consecutive empty members (stdlib gzip of empty data).
	emptyMember := stdGzipCompress(t, nil, 6)
	twoEmpty := append(append([]byte(nil), emptyMember...), emptyMember...)
	checkOurGzip(t, twoEmpty, nil, "two empty members")
	// Single empty member.
	checkOurGzip(t, emptyMember, nil, "single empty member")
}

func TestGzipFHCRCHeaderAndTrailer(t *testing.T) {
	payload := []byte(strings.Repeat("FHCRC header test payload. ", 40))
	raw := stdFlateCompress(t, payload, 6)
	crc := crc32.ChecksumIEEE(payload)
	header := []byte{0x1f, 0x8b, 8, 0x02, 0x10, 0x20, 0x30, 0x40, 0x00, 0xff}
	sum := crc32.ChecksumIEEE(header)
	header = append(header, byte(sum), byte(sum>>8))
	stream := append([]byte(nil), header...)
	stream = append(stream, raw...)
	var trailer [8]byte
	binary.LittleEndian.PutUint32(trailer[0:4], crc)
	binary.LittleEndian.PutUint32(trailer[4:8], uint32(len(payload)))
	stream = append(stream, trailer[:]...)

	checkOurGzip(t, stream, payload, "manual FHCRC gzip")

	// Corrupt header CRC16 must be rejected at open time.
	bad := append([]byte(nil), stream...)
	bad[len(header)-1] ^= 0x01
	if _, err := NewGzipReader(bytes.NewReader(bad)); !errors.Is(err, ErrHeader) {
		t.Fatalf("bad FHCRC: err=%v, want ErrHeader", err)
	}

	// Multi-member: valid FHCRC member followed by a normal stdlib member.
	second := stdGzipCompress(t, []byte("second member"), 6)
	two := append(append([]byte(nil), stream...), second...)
	checkOurGzip(t, two, append(append([]byte(nil), payload...), []byte("second member")...), "FHCRC + normal member")
}

func TestGzipErrors(t *testing.T) {
	payload := []byte(strings.Repeat("gzip error handling payload ", 100))
	good := stdGzipCompress(t, payload, 6)

	// Empty / truncated header.
	if _, err := NewGzipReader(bytes.NewReader(nil)); !errors.Is(err, ErrUnexpectedEOF) {
		t.Fatalf("empty gzip: err=%v, want ErrUnexpectedEOF", err)
	}
	for _, n := range []int{1, 2, 3, 9} {
		if _, err := NewGzipReader(bytes.NewReader(good[:n])); err == nil {
			t.Fatalf("truncated gzip header (%d bytes) accepted", n)
		}
	}
	// Bad magic, method, reserved flags.
	badMagic := append([]byte(nil), good...)
	badMagic[1] = 0x00
	if _, err := NewGzipReader(bytes.NewReader(badMagic)); !errors.Is(err, ErrHeader) {
		t.Fatalf("bad magic: err=%v, want ErrHeader", err)
	}
	badMethod := append([]byte(nil), good...)
	badMethod[2] = 7
	if _, err := NewGzipReader(bytes.NewReader(badMethod)); !errors.Is(err, ErrHeader) {
		t.Fatalf("bad method: err=%v, want ErrHeader", err)
	}
	badFlags := append([]byte(nil), good...)
	badFlags[3] |= 0x80
	if _, err := NewGzipReader(bytes.NewReader(badFlags)); !errors.Is(err, ErrHeader) {
		t.Fatalf("reserved flags: err=%v, want ErrHeader", err)
	}

	readAllGzip := func(data []byte) ([]byte, error) {
		rc, err := NewGzipReader(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		return io.ReadAll(rc)
	}

	// Bad CRC32.
	badCRC := append([]byte(nil), good...)
	badCRC[len(badCRC)-8] ^= 0xff
	if _, err := readAllGzip(badCRC); !errors.Is(err, ErrChecksum) {
		t.Fatalf("bad crc: err=%v, want ErrChecksum", err)
	}
	// Bad ISIZE.
	badSize := append([]byte(nil), good...)
	badSize[len(badSize)-4] ^= 0x01
	if _, err := readAllGzip(badSize); !errors.Is(err, ErrChecksum) {
		t.Fatalf("bad isize: err=%v, want ErrChecksum", err)
	}
	// Truncated trailer.
	for _, cut := range []int{1, 4, 7, 8} {
		trunc := good[:len(good)-cut]
		if _, err := readAllGzip(trunc); err == nil {
			t.Fatalf("gzip truncated by %d trailer bytes accepted", cut)
		}
	}
	// Trailing garbage after a complete member.
	garbage := append(append([]byte(nil), good...), []byte("not a gzip member")...)
	if _, err := readAllGzip(garbage); !errors.Is(err, ErrHeader) {
		t.Fatalf("trailing garbage: err=%v, want ErrHeader", err)
	}
	// One trailing byte.
	oneTrail := append(append([]byte(nil), good...), 0x1f)
	if _, err := readAllGzip(oneTrail); err == nil {
		t.Fatalf("single trailing byte accepted")
	}
	// Valid first member followed by corrupt second header: error must surface
	// after (or with) the first member's data.
	second := stdGzipCompress(t, []byte("second"), 6)
	badSecond := append([]byte(nil), second...)
	badSecond[0] = 0x00
	two := append(append([]byte(nil), good...), badSecond...)
	got, err := readAllGzip(two)
	if err == nil {
		t.Fatalf("bad second member header accepted")
	}
	checkBytes(t, "first member before bad second header", got, payload)

	// Second member with corrupted trailer checksum.
	badSecondCRC := append([]byte(nil), second...)
	badSecondCRC[len(badSecondCRC)-8] ^= 0x55
	twoCRC := append(append([]byte(nil), good...), badSecondCRC...)
	if _, err := readAllGzip(twoCRC); !errors.Is(err, ErrChecksum) {
		t.Fatalf("bad second member crc: err=%v, want ErrChecksum", err)
	}
	// Truncated second member body.
	twoTrunc := append(append([]byte(nil), good...), second[:len(second)-10]...)
	if _, err := readAllGzip(twoTrunc); err == nil {
		t.Fatalf("truncated second member accepted")
	}
}

// ---------------------------------------------------------------------------
// zlib header/trailer and errors
// ---------------------------------------------------------------------------

func TestZlibErrors(t *testing.T) {
	payload := []byte(strings.Repeat("zlib error handling payload ", 100))
	good := stdZlibCompress(t, payload, 6)

	readAllZlib := func(data []byte) ([]byte, error) {
		rc, err := NewZlibReader(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		return io.ReadAll(rc)
	}

	if _, err := NewZlibReader(bytes.NewReader(nil)); !errors.Is(err, ErrUnexpectedEOF) {
		t.Fatalf("empty zlib: err=%v, want ErrUnexpectedEOF", err)
	}
	if _, err := NewZlibReader(bytes.NewReader(good[:1])); !errors.Is(err, ErrUnexpectedEOF) {
		t.Fatalf("one-byte zlib: err=%v, want ErrUnexpectedEOF", err)
	}
	// Bad FCHECK (0x78 0x00 is not divisible by 31).
	if _, err := NewZlibReader(bytes.NewReader([]byte{0x78, 0x00})); !errors.Is(err, ErrHeader) {
		t.Fatalf("bad fcheck: err=%v, want ErrHeader", err)
	}
	// Bad compression method: 0x79 0x00? CM=9, need only method check to fire first.
	if _, err := NewZlibReader(bytes.NewReader([]byte{0x79, 0x01})); !errors.Is(err, ErrHeader) {
		t.Fatalf("bad method: err=%v, want ErrHeader", err)
	}
	// FDICT set with valid FCHECK: 0x78 0x20.
	if _, err := NewZlibReader(bytes.NewReader([]byte{0x78, 0x20})); !errors.Is(err, ErrDictionary) {
		t.Fatalf("preset dictionary: err=%v, want ErrDictionary", err)
	}
	// CINFO > 7 with valid FCHECK: 0x88 0x1c.
	if _, err := NewZlibReader(bytes.NewReader([]byte{0x88, 0x1c})); !errors.Is(err, ErrHeader) {
		t.Fatalf("bad cinfo: err=%v, want ErrHeader", err)
	}

	// Bad Adler-32 trailer.
	badAdler := append([]byte(nil), good...)
	badAdler[len(badAdler)-1] ^= 0x01
	if _, err := readAllZlib(badAdler); !errors.Is(err, ErrChecksum) {
		t.Fatalf("bad adler: err=%v, want ErrChecksum", err)
	}
	// Truncated trailer.
	for _, cut := range []int{1, 2, 3, 4} {
		if _, err := readAllZlib(good[:len(good)-cut]); err == nil {
			t.Fatalf("zlib truncated by %d trailer bytes accepted", cut)
		}
	}
	// Truncated compressed body.
	if _, err := readAllZlib(good[:len(good)/2]); err == nil {
		t.Fatalf("zlib with truncated body accepted")
	}
	// Trailing bytes after a valid zlib member are ignored by the single-member
	// reader (the stream ends at the Adler-32 trailer).
	got, err := readAllZlib(append(append([]byte(nil), good...), []byte("TRAILING")...))
	if err != nil {
		t.Fatalf("zlib trailing bytes: %v", err)
	}
	checkBytes(t, "zlib trailing bytes", got, payload)
}

// ---------------------------------------------------------------------------
// Limits / decompression bombs
// ---------------------------------------------------------------------------

func TestOutputLimits(t *testing.T) {
	zeros := make([]byte, 4<<20)
	bomb := stdFlateCompress(t, zeros, 9)
	if len(bomb) > len(zeros)/10 {
		t.Fatalf("bomb fixture did not compress well: %d -> %d", len(zeros), len(bomb))
	}
	if DefaultMaxOutput != 1<<30 {
		t.Fatalf("DefaultMaxOutput = %d, want 1 GiB", DefaultMaxOutput)
	}

	// DecodeAllLimit rejects output beyond the cap, appending exactly the cap.
	partial, err := DecodeAllLimit(bomb, nil, 1<<20)
	if !errors.Is(err, ErrOutputTooLarge) {
		t.Fatalf("DecodeAllLimit: err=%v, want ErrOutputTooLarge", err)
	}
	if len(partial) != 1<<20 || !bytes.Equal(partial, zeros[:1<<20]) {
		t.Fatalf("DecodeAllLimit partial output: len=%d, want %d matching bytes", len(partial), 1<<20)
	}
	// Exact-fit cap succeeds.
	got, err := DecodeAllLimit(bomb, nil, int64(len(zeros)))
	if err != nil {
		t.Fatalf("DecodeAllLimit exact fit: %v", err)
	}
	checkBytes(t, "exact fit zeros", got, zeros)

	// Streaming reader without a limit decodes everything.
	rc, err := NewReader(bytes.NewReader(bomb))
	if err != nil {
		t.Fatal(err)
	}
	got, err = io.ReadAll(rc)
	if err != nil {
		t.Fatalf("unlimited streaming bomb: %v", err)
	}
	checkBytes(t, "unlimited streaming zeros", got, zeros)

	// Streaming reader with MaxOutput cap returns exactly the cap before failing.
	rc = NewReaderOptions(bytes.NewReader(bomb), ReaderOptions{MaxOutput: 100000})
	partial, err = io.ReadAll(rc)
	if !errors.Is(err, ErrOutputTooLarge) {
		t.Fatalf("NewReaderOptions MaxOutput: err=%v, want ErrOutputTooLarge", err)
	}
	if len(partial) != 100000 || !bytes.Equal(partial, zeros[:100000]) {
		t.Fatalf("NewReaderOptions partial output: len=%d, want 100000 matching bytes", len(partial))
	}
	// Cap that fits works.
	rc = NewReaderOptions(bytes.NewReader(bomb), ReaderOptions{MaxOutput: int64(len(zeros))})
	got, err = io.ReadAll(rc)
	if err != nil {
		t.Fatalf("NewReaderOptions exact fit: %v", err)
	}
	checkBytes(t, "options exact fit", got, zeros)

	// zlib and gzip wrapper options enforce the cap too.
	z := stdZlibCompress(t, zeros[:1<<20], 9)
	zr, err := NewZlibReaderOptions(bytes.NewReader(z), ReaderOptions{MaxOutput: 4096})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(zr); !errors.Is(err, ErrOutputTooLarge) {
		t.Fatalf("zlib options limit: err=%v, want ErrOutputTooLarge", err)
	}
	g := stdGzipCompress(t, zeros[:1<<20], 9)
	gr, err := NewGzipReaderOptions(bytes.NewReader(g), ReaderOptions{MaxOutput: 4096})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(gr); !errors.Is(err, ErrOutputTooLarge) {
		t.Fatalf("gzip options limit: err=%v, want ErrOutputTooLarge", err)
	}
	// Exact fit on a two-member gzip caps across members.
	g1 := stdGzipCompress(t, zeros[:1000], 6)
	g2 := stdGzipCompress(t, zeros[:500], 6)
	two := append(append([]byte(nil), g1...), g2...)
	gr, err = NewGzipReaderOptions(bytes.NewReader(two), ReaderOptions{MaxOutput: 1200})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(gr); !errors.Is(err, ErrOutputTooLarge) {
		t.Fatalf("multi-member gzip options limit: err=%v, want ErrOutputTooLarge", err)
	}
}

// ---------------------------------------------------------------------------
// Malformed raw streams (handcrafted)
// ---------------------------------------------------------------------------

func rawBits(t testing.TB, fn func(bw *bitWriter)) []byte {
	t.Helper()
	var sw sliceWriter
	bw := &bitWriter{w: &sw}
	fn(bw)
	bw.flush()
	return sw.buf
}

func TestMalformedRawStreams(t *testing.T) {
	// Valid fixed empty block (final + fixed + EOB).
	emptyFixed := rawBits(t, func(bw *bitWriter) {
		bw.writeBits(1, 1)
		bw.writeBits(1, 2)
		bw.writeBits(uint32(fixedLitCodes[256]), uint(fixedLitLens[256]))
	})
	got, err := DecodeAll(emptyFixed, nil)
	if err != nil {
		t.Fatalf("empty fixed block: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("empty fixed block produced %d bytes", len(got))
	}

	// Valid stored block "hi".
	validStored := []byte{0x01, 0x02, 0x00, 0xfd, 0xff, 'h', 'i'}
	got, err = DecodeAll(validStored, nil)
	if err != nil || string(got) != "hi" {
		t.Fatalf("valid stored block: got %q err=%v", got, err)
	}

	cases := []struct {
		name string
		src  []byte
		want error
	}{
		{"empty", nil, ErrUnexpectedEOF},
		{"btype3", []byte{0x07}, ErrCorrupt},
		{"stored bad nlen", []byte{0x01, 0x01, 0x00, 0x00, 0x00}, ErrCorrupt},
		{"stored truncated data", []byte{0x01, 0x02, 0x00, 0xfd, 0xff, 'A'}, ErrUnexpectedEOF},
		{"stored truncated header", []byte{0x01, 0x02, 0x00}, ErrUnexpectedEOF},
		{"nonfinal stored then eof", []byte{0x00, 0x01, 0x00, 0xfe, 0xff, 'x'}, ErrUnexpectedEOF},
	}
	for _, tc := range cases {
		got, err := DecodeAll(tc.src, nil)
		if !errors.Is(err, tc.want) {
			t.Fatalf("%s: DecodeAll got %q err=%v, want %v", tc.name, got, err, tc.want)
		}
		rc, nerr := NewReader(bytes.NewReader(tc.src))
		if nerr != nil {
			t.Fatalf("%s: NewReader: %v", tc.name, nerr)
		}
		got, err = io.ReadAll(rc)
		if !errors.Is(err, tc.want) {
			t.Fatalf("%s: stream got %q err=%v, want %v", tc.name, got, err, tc.want)
		}
	}

	// Fixed block inflating symbol 286 (invalid literal/length code).
	badSym286 := rawBits(t, func(bw *bitWriter) {
		bw.writeBits(1, 1)
		bw.writeBits(1, 2)
		bw.writeBits(uint32(fixedLitCodes[286]), uint(fixedLitLens[286]))
	})
	if _, err := DecodeAll(badSym286, nil); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("literal symbol 286: err=%v, want ErrCorrupt", err)
	}

	// Fixed block with distance code 30 (invalid distance symbol).
	badDist30 := rawBits(t, func(bw *bitWriter) {
		bw.writeBits(1, 1)
		bw.writeBits(1, 2)
		bw.writeBits(uint32(fixedLitCodes['a']), uint(fixedLitLens['a']))
		bw.writeBits(uint32(fixedLitCodes[257]), uint(fixedLitLens[257]))
		bw.writeBits(uint32(fixedDistCodes[30]), uint(fixedDistLens[30]))
	})
	if _, err := DecodeAll(badDist30, nil); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("distance symbol 30: err=%v, want ErrCorrupt", err)
	}

	// Fixed block with distance too far back (no history yet).
	tooFar := rawBits(t, func(bw *bitWriter) {
		bw.writeBits(1, 1)
		bw.writeBits(1, 2)
		bw.writeBits(uint32(fixedLitCodes['a']), uint(fixedLitLens['a']))
		bw.writeBits(uint32(fixedLitCodes[257]), uint(fixedLitLens[257]))
		bw.writeBits(uint32(fixedDistCodes[1]), uint(fixedDistLens[1]))
	})
	if _, err := DecodeAll(tooFar, nil); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("distance too far: err=%v, want ErrCorrupt", err)
	}

	// Dynamic header with HLIT=288 > 286.
	tooManyLit := rawBits(t, func(bw *bitWriter) {
		bw.writeBits(1, 1)
		bw.writeBits(2, 2)
		bw.writeBits(31, 5) // HLIT = 288
	})
	if _, err := DecodeAll(tooManyLit, nil); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("HLIT=288: err=%v, want ErrCorrupt", err)
	}
	// Dynamic header with HDIST=32 > 30.
	tooManyDist := rawBits(t, func(bw *bitWriter) {
		bw.writeBits(1, 1)
		bw.writeBits(2, 2)
		bw.writeBits(0, 5)  // HLIT = 257
		bw.writeBits(31, 5) // HDIST = 32
	})
	if _, err := DecodeAll(tooManyDist, nil); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("HDIST=32: err=%v, want ErrCorrupt", err)
	}
}

// TestDynamicEmptyDistanceTree emits a legal dynamic block that uses only the
// EOB symbol (complete literal tree of one code of length 1, empty distance
// alphabet) and checks both decoders accept it.
func TestDynamicEmptyDistanceTree(t *testing.T) {
	var sw trackWriter
	w, err := NewWriter(&sw, Default)
	if err != nil {
		t.Fatal(err)
	}
	var litFreq [literalSymbols]int32
	var distFreq [distanceSymbols]int32
	litFreq[256] = 1
	w.lz.plan.build(&litFreq, &distFreq)
	if w.lz.plan.hdist != 1 || w.lz.plan.distLens[0] != 0 {
		t.Fatalf("unexpected distance plan: hdist=%d lens[0]=%d", w.lz.plan.hdist, w.lz.plan.distLens[0])
	}
	w.emitDynamic(1, &w.lz.plan, nil)
	w.bw.flush()
	if w.bw.err != nil {
		t.Fatal(w.bw.err)
	}
	comp := sw.buf.Bytes()
	if got := stdDecodeFlate(t, comp); len(got) != 0 {
		t.Fatalf("stdlib decoded %d bytes from empty dynamic block", len(got))
	}
	got, err := DecodeAll(comp, nil)
	if err != nil || len(got) != 0 {
		t.Fatalf("our decoder: len=%d err=%v", len(got), err)
	}
}

// ---------------------------------------------------------------------------
// Deep Huffman codes / package-merge
// ---------------------------------------------------------------------------

func kraftSum(lens []uint8, maxBits int) (sum int64, max int) {
	for _, l := range lens {
		if l == 0 {
			continue
		}
		if int(l) > max {
			max = int(l)
		}
		sum += int64(1) << uint(maxBits-int(l))
	}
	return
}

func TestCodeLengthBuilderEdgeAndLimits(t *testing.T) {
	// One symbol -> length 1; none -> empty.
	var lens [19]uint8
	var freq [19]int32
	buildCodeLengths(freq[:], 7, lens[:])
	for _, l := range lens {
		if l != 0 {
			t.Fatalf("empty frequencies produced nonzero length %d", l)
		}
	}
	freq[5] = 3
	buildCodeLengths(freq[:], 7, lens[:])
	if lens[5] != 1 {
		t.Fatalf("single symbol length = %d, want 1", lens[5])
	}
	// Two symbols -> complete 1,1.
	freq[5], freq[9] = 100, 1
	buildCodeLengths(freq[:], 7, lens[:])
	if lens[5] != 1 || lens[9] != 1 {
		t.Fatalf("two symbols lengths = %d,%d, want 1,1", lens[5], lens[9])
	}
	sum, maxLen := kraftSum(lens[:], 7)
	if sum != 1<<7 || maxLen != 1 {
		t.Fatalf("two-symbol Kraft sum=%d max=%d", sum, maxLen)
	}

	// Skewed Fibonacci frequencies on the 19-symbol code-length alphabet force
	// the package-merge fallback at maxBits=7.
	var fib [19]int32
	fib[0], fib[1] = 1, 1
	for i := 2; i < len(fib); i++ {
		fib[i] = fib[i-1] + fib[i-2]
	}
	copy(lens[:], make([]uint8, len(lens)))
	buildCodeLengths(fib[:], 7, lens[:])
	sum, maxLen = kraftSum(lens[:], 7)
	if maxLen > 7 {
		t.Fatalf("max code length %d exceeds 7", maxLen)
	}
	if sum != 1<<7 {
		t.Fatalf("package-merge lengths are not complete: Kraft sum=%d want %d", sum, 1<<7)
	}
	for i, l := range lens {
		if l == 0 {
			t.Fatalf("active symbol %d got zero length", i)
		}
	}
}

func TestDynamicDeepHuffmanCodes(t *testing.T) {
	// Powers-of-two weights (1, 2, 4, ..., 2^24) on 25 literals plus EOB make
	// an unrestricted Huffman tree far deeper than 15 bits. The plan is limited
	// to 15-bit codes by package-merge; emitting one token for every symbol
	// exercises 15-bit codes (which need the decoder's secondary lookup
	// tables) in both our encoder and Go's stdlib decoder. DEFLATE code lengths
	// do not have to match actual token frequencies, so the huge frequencies
	// are only a compact way to request a deep code tree.
	const nSym = 25
	var litFreq [literalSymbols]int32
	for i := 0; i < nSym; i++ {
		litFreq['A'+i] = int32(1) << uint(i)
	}
	litFreq[256] = 1

	// Confirm the unrestricted tree would exceed 15 bits, so the plan below is
	// really produced by the package-merge fallback.
	var active []int
	for sym, f := range litFreq {
		if f > 0 {
			active = append(active, sym)
		}
	}
	sort.Slice(active, func(i, j int) bool {
		fi, fj := litFreq[active[i]], litFreq[active[j]]
		if fi != fj {
			return fi < fj
		}
		return active[i] < active[j]
	})
	var unrestricted [literalSymbols]uint8
	if depth := plainHuffmanLengths(litFreq[:], active, unrestricted[:]); depth <= 15 {
		t.Fatalf("fixture plain Huffman depth = %d, expected > 15", depth)
	}

	var sw trackWriter
	w, err := NewWriter(&sw, Default)
	if err != nil {
		t.Fatal(err)
	}
	plan := &w.lz.plan
	plan.build(&litFreq, &[distanceSymbols]int32{})
	maxCodeLen := 0
	for _, l := range plan.litLens {
		if int(l) > maxCodeLen {
			maxCodeLen = int(l)
		}
	}
	if maxCodeLen != 15 {
		t.Fatalf("expected a 15-bit code length from package-merge, got max %d", maxCodeLen)
	}
	if plan.hdist != 1 || plan.distLens[0] != 0 {
		t.Fatalf("literal-only plan should have an empty distance tree, hdist=%d lens[0]=%d", plan.hdist, plan.distLens[0])
	}
	if plan.hlit != 257 {
		// Symbols 'A'..'Y' are below 256, so only 257 literal/length codes are needed.
		t.Fatalf("hlit = %d, want 257", plan.hlit)
	}

	tokens := make([]token, 0, nSym)
	expected := make([]byte, 0, nSym)
	used15 := 0
	for i := 0; i < nSym; i++ {
		sym := byte('A' + i)
		tokens = append(tokens, token{lit: uint16(sym)})
		expected = append(expected, sym)
		if plan.litLens[sym] == 15 {
			used15++
		}
	}
	if used15 == 0 {
		t.Fatalf("no emitted token uses a 15-bit code")
	}
	w.emitDynamic(1, plan, tokens)
	w.bw.flush()
	if w.bw.err != nil {
		t.Fatal(w.bw.err)
	}
	comp := sw.buf.Bytes()
	checkBytes(t, "stdlib decode deep dynamic", stdDecodeFlate(t, comp), expected)
	checkOurRaw(t, comp, expected, "self decode deep dynamic")
}

func TestBuildCodeLengthsRandom(t *testing.T) {
	rng := rand.New(rand.NewSource(424242))
	cfgs := []struct {
		n, maxBits int
	}{
		{2, 15}, {3, 15}, {5, 7}, {19, 7}, {30, 15}, {286, 15},
	}
	for _, cfg := range cfgs {
		for iter := 0; iter < 150; iter++ {
			freq := make([]int32, cfg.n)
			mode := iter % 5
			for i := range freq {
				switch mode {
				case 0:
					freq[i] = int32(1) << uint(rng.Intn(18))
				case 1:
					freq[i] = int32(rng.Intn(8) + 1)
				case 2:
					if rng.Intn(3) == 0 {
						freq[i] = int32(rng.Intn(1000) + 1)
					}
				case 3:
					freq[i] = int32(rng.Intn(50))
				case 4:
					freq[i] = int32(rng.Intn(1 << 16))
				}
			}
			if iter%11 == 0 {
				// Force a highly skewed few-symbol distribution.
				for i := range freq {
					freq[i] = 0
				}
				activeN := 1 + rng.Intn(cfg.n)
				for i := 0; i < activeN; i++ {
					freq[i] = int32(1) << uint(i%20)
				}
			}
			lens := make([]uint8, cfg.n)
			buildCodeLengths(freq, cfg.maxBits, lens)
			active := 0
			for sym, f := range freq {
				if f > 0 {
					active++
					if lens[sym] == 0 {
						t.Fatalf("n=%d max=%d iter=%d: active symbol %d has zero length", cfg.n, cfg.maxBits, iter, sym)
					}
				} else if lens[sym] != 0 {
					t.Fatalf("n=%d max=%d iter=%d: unused symbol %d has length %d", cfg.n, cfg.maxBits, iter, sym, lens[sym])
				}
			}
			switch active {
			case 0:
				// empty alphabet: all zero lengths
			case 1:
				for _, l := range lens {
					if l != 0 && l != 1 {
						t.Fatalf("single symbol length = %d, want 1", l)
					}
				}
			default:
				if !validCompleteLengths(lens, cfg.maxBits) {
					t.Fatalf("n=%d max=%d iter=%d: not a complete code <= %d bits: %v", cfg.n, cfg.maxBits, iter, cfg.maxBits, lens)
				}
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Table and checksum helpers
// ---------------------------------------------------------------------------

func TestLengthDistanceCodeTables(t *testing.T) {
	for l := minMatchLen; l <= maxMatchLen; l++ {
		li := lenCodeIdx[l]
		if int(li) >= len(lengthBase) {
			t.Fatalf("length %d maps to invalid code index %d", l, li)
		}
		got := int(lengthBase[li]) + int(lenExtraVal[l])
		if got != l {
			t.Fatalf("length %d maps to code %d base %d + extra %d = %d", l, li, lengthBase[li], lenExtraVal[l], got)
		}
		if int(lenExtraVal[l]) >= 1<<lengthExtra[li] {
			t.Fatalf("length %d extra value %d out of range for %d bits", l, lenExtraVal[l], lengthExtra[li])
		}
	}
	for d := 1; d <= windowSize; d++ {
		di := distCodeIdx[d]
		if int(di) >= len(distBase) {
			t.Fatalf("distance %d maps to invalid code index %d", d, di)
		}
		got := int(distBase[di]) + int(distExtraVal[d])
		if got != d {
			t.Fatalf("distance %d maps to code %d base %d + extra %d = %d", d, di, distBase[di], distExtraVal[d], got)
		}
		if int(distExtraVal[d]) >= 1<<distExtra[di] {
			t.Fatalf("distance %d extra value %d out of range for %d bits", d, distExtraVal[d], distExtra[di])
		}
	}
	if int(distExtraVal[windowSize]) != (1<<distExtra[29])-1 {
		t.Fatalf("max distance extra value = %d, want %d", distExtraVal[windowSize], (1<<distExtra[29])-1)
	}
}

func TestCRC32AndAdler32(t *testing.T) {
	rng := rand.New(rand.NewSource(99))
	data := make([]byte, 200000)
	rng.Read(data)

	// One-shot and incremental CRC-32 against hash/crc32.
	wantCRC := crc32.ChecksumIEEE(data)
	if got := crc32Update(0, data); got != wantCRC {
		t.Fatalf("crc32 one-shot = %08x, want %08x", got, wantCRC)
	}
	var crc uint32
	step := 1
	for pos := 0; pos < len(data); {
		end := pos + step
		if end > len(data) {
			end = len(data)
		}
		crc = crc32Update(crc, data[pos:end])
		pos = end
		step = step*3 + 1
		if step > 5000 {
			step = 1 + step%777
		}
	}
	if crc != wantCRC {
		t.Fatalf("crc32 incremental = %08x, want %08x", crc, wantCRC)
	}
	for _, s := range [][]byte{nil, {}, []byte("a"), []byte("123456789")} {
		if got, want := crc32Update(0, s), crc32.ChecksumIEEE(s); got != want {
			t.Fatalf("crc32(%q) = %08x, want %08x", s, got, want)
		}
	}

	// One-shot and incremental Adler-32 against hash/adler32.
	wantAdler := adler32.Checksum(data)
	if got := adler32Update(1, data); got != wantAdler {
		t.Fatalf("adler32 one-shot = %08x, want %08x", got, wantAdler)
	}
	var ad uint32 = 1
	for pos := 0; pos < len(data); {
		end := pos + 12345
		if end > len(data) {
			end = len(data)
		}
		ad = adler32Update(ad, data[pos:end])
		pos = end
	}
	if ad != wantAdler {
		t.Fatalf("adler32 incremental = %08x, want %08x", ad, wantAdler)
	}
	for _, s := range [][]byte{nil, {}, []byte("a"), []byte("123456789")} {
		if got, want := adler32Update(1, s), adler32.Checksum(s); got != want {
			t.Fatalf("adler32(%q) = %08x, want %08x", s, got, want)
		}
	}
}

// ---------------------------------------------------------------------------
// Error propagation, closed states, invalid levels
// ---------------------------------------------------------------------------

func TestInvalidLevels(t *testing.T) {
	for _, bad := range []Level{-1, -100, 10, 11} {
		if _, err := NewWriter(io.Discard, bad); !errors.Is(err, ErrInvalidLevel) {
			t.Fatalf("NewWriter(%d): err=%v, want ErrInvalidLevel", bad, err)
		}
		if _, err := EncodeAll([]byte("x"), nil, bad); !errors.Is(err, ErrInvalidLevel) {
			t.Fatalf("EncodeAll(%d): err=%v, want ErrInvalidLevel", bad, err)
		}
		if _, err := NewZlibWriter(io.Discard, bad); !errors.Is(err, ErrInvalidLevel) {
			t.Fatalf("NewZlibWriter(%d): err=%v, want ErrInvalidLevel", bad, err)
		}
		if _, err := NewGzipWriter(io.Discard, bad); !errors.Is(err, ErrInvalidLevel) {
			t.Fatalf("NewGzipWriter(%d): err=%v, want ErrInvalidLevel", bad, err)
		}
	}
	// All numeric levels 0..9 are accepted and produce decodable streams.
	src := []byte(strings.Repeat("level check 0123456789 ", 50))
	for lv := Level(0); lv <= 9; lv++ {
		out, err := EncodeAll(src, nil, lv)
		if err != nil {
			t.Fatalf("level %d: %v", lv, err)
		}
		checkBytes(t, "level "+itoa(int(lv)), stdDecodeFlate(t, out), src)
	}
}

func TestReaderClosedAndDoesNotCloseUnderlying(t *testing.T) {
	src := []byte(strings.Repeat("close behavior ", 100))
	comp := stdFlateCompress(t, src, 6)

	rc := &readCloserSpy{r: bytes.NewReader(comp)}
	dr, err := NewReader(rc)
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 10)
	if _, err := io.ReadFull(dr, buf); err != nil {
		t.Fatal(err)
	}
	if err := dr.Close(); err != nil {
		t.Fatal(err)
	}
	if rc.closed {
		t.Fatalf("raw reader Close closed the underlying reader")
	}
	if _, err := dr.Read(buf); !errors.Is(err, ErrClosed) {
		t.Fatalf("Read after Close: err=%v, want ErrClosed", err)
	}
	// Zero-length read after close still reports closed in our implementation;
	// only verify it does not panic or return data.
	_, _ = dr.Read(nil)

	// Same for zlib and gzip wrappers.
	zc := stdZlibCompress(t, src, 6)
	zrc := &readCloserSpy{r: bytes.NewReader(zc)}
	zr, err := NewZlibReader(zrc)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(zr); err != nil {
		t.Fatal(err)
	}
	_ = zr.Close()
	if zrc.closed {
		t.Fatalf("zlib reader Close closed underlying reader")
	}
	gc := stdGzipCompress(t, src, 6)
	grc := &readCloserSpy{r: bytes.NewReader(gc)}
	gr, err := NewGzipReader(grc)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(gr); err != nil {
		t.Fatal(err)
	}
	_ = gr.Close()
	if grc.closed {
		t.Fatalf("gzip reader Close closed underlying reader")
	}
}

type readCloserSpy struct {
	r      io.Reader
	closed bool
}

func (s *readCloserSpy) Read(p []byte) (int, error) { return s.r.Read(p) }
func (s *readCloserSpy) Close() error {
	s.closed = true
	return nil
}

var errTestRead = errors.New("test: synthetic read failure")
var errTestWrite = errors.New("test: synthetic write failure")

// failReader returns up to failAfter bytes then errTestRead (or an error
// immediately if failAfter is 0).
type failReader struct {
	data      []byte
	pos       int
	failAfter int
}

func (f *failReader) Read(p []byte) (int, error) {
	if f.pos >= f.failAfter {
		return 0, errTestRead
	}
	n := len(p)
	rem := f.failAfter - f.pos
	if n > rem {
		n = rem
	}
	if n > len(f.data)-f.pos {
		n = len(f.data) - f.pos
	}
	if n == 0 {
		return 0, errTestRead
	}
	copy(p[:n], f.data[f.pos:f.pos+n])
	f.pos += n
	return n, nil
}

type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) { return 0, nil }

func TestReaderErrorPropagation(t *testing.T) {
	src := []byte(strings.Repeat("reader error propagation payload ", 400))
	comp := stdFlateCompress(t, src, 6)

	// Synthetic error in the middle of the raw stream propagates unchanged.
	for _, cut := range []int{3, len(comp) / 2, len(comp) - 1} {
		fr := &failReader{data: comp, failAfter: cut}
		rc, err := NewReader(fr)
		if err != nil {
			t.Fatal(err)
		}
		_, err = io.ReadAll(rc)
		if !errors.Is(err, errTestRead) {
			t.Fatalf("raw cut %d: err=%v, want errTestRead", cut, err)
		}
	}
	// Synthetic error during gzip header and during body/trailer.
	gcomp := stdGzipCompress(t, src, 6)
	for _, cut := range []int{0, 4, 10, 20, len(gcomp) / 2} {
		fr := &failReader{data: gcomp, failAfter: cut}
		rc, err := NewGzipReader(fr)
		if err == nil {
			_, err = io.ReadAll(rc)
		}
		if !errors.Is(err, errTestRead) {
			t.Fatalf("gzip cut %d: err=%v, want errTestRead", cut, err)
		}
	}
	// A reader that never returns data must not hang (io.ErrNoProgress).
	if _, err := NewZlibReader(zeroReader{}); !errors.Is(err, io.ErrNoProgress) {
		t.Fatalf("zero reader zlib header: err=%v, want io.ErrNoProgress", err)
	}
	rc, err := NewReader(zeroReader{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(rc); !errors.Is(err, io.ErrNoProgress) {
		t.Fatalf("zero reader raw: err=%v, want io.ErrNoProgress", err)
	}
}

type failWriter struct {
	limit   int
	written int
	err     error
}

func (f *failWriter) Write(p []byte) (int, error) {
	if f.written >= f.limit {
		return 0, f.err
	}
	rem := f.limit - f.written
	if len(p) <= rem {
		f.written += len(p)
		return len(p), nil
	}
	f.written = f.limit
	return rem, f.err
}

func TestWriterErrorPropagation(t *testing.T) {
	// Failing underlying writer for raw DEFLATE.
	data := make([]byte, 300000)
	rng := rand.New(rand.NewSource(3))
	rng.Read(data)
	fw := &failWriter{limit: 500, err: errTestWrite}
	w, err := NewWriter(fw, Fastest)
	if err != nil {
		t.Fatal(err)
	}
	var werr error
	for pos := 0; pos < len(data) && werr == nil; pos += 20000 {
		end := pos + 20000
		if end > len(data) {
			end = len(data)
		}
		if _, werr = w.Write(data[pos:end]); werr == nil {
			werr = w.Flush()
		}
	}
	if werr == nil {
		werr = w.Close()
	}
	if !errors.Is(werr, errTestWrite) {
		t.Fatalf("raw writer error = %v, want errTestWrite", werr)
	}

	// Header failure surfaces from the wrapper constructors.
	_, err = NewZlibWriter(&failWriter{limit: 0, err: errTestWrite}, Default)
	if !errors.Is(err, errTestWrite) {
		t.Fatalf("NewZlibWriter header failure = %v", err)
	}
	_, err = NewGzipWriter(&failWriter{limit: 0, err: errTestWrite}, Default)
	if !errors.Is(err, errTestWrite) {
		t.Fatalf("NewGzipWriter header failure = %v", err)
	}

	// Body failure surfaces from Write/Close of zlib and gzip writers.
	for _, kind := range []string{"zlib", "gzip"} {
		var target io.Writer = &failWriter{limit: 50, err: errTestWrite}
		var zw *ZlibWriter
		var gw *GzipWriter
		if kind == "zlib" {
			zw, err = NewZlibWriter(target, Default)
			if err != nil {
				t.Fatalf("zlib constructor with 50-byte budget: %v", err)
			}
		} else {
			gw, err = NewGzipWriter(target, Default)
			if err != nil {
				t.Fatalf("gzip constructor with 50-byte budget: %v", err)
			}
		}
		var werr error
		for pos := 0; pos < len(data) && werr == nil; pos += 30000 {
			end := pos + 30000
			if end > len(data) {
				end = len(data)
			}
			if kind == "zlib" {
				_, werr = zw.Write(data[pos:end])
				if werr == nil {
					werr = zw.Flush()
				}
			} else {
				_, werr = gw.Write(data[pos:end])
				if werr == nil {
					werr = gw.Flush()
				}
			}
		}
		if werr == nil {
			if kind == "zlib" {
				werr = zw.Close()
			} else {
				werr = gw.Close()
			}
		}
		if !errors.Is(werr, errTestWrite) {
			t.Fatalf("%s writer error = %v, want errTestWrite", kind, werr)
		}
	}
}

// TestShortReadsFromOutput exercises small caller buffers and zero-length reads.
func TestShortReadsFromOutput(t *testing.T) {
	src := []byte(strings.Repeat("short reads from decoder output buffer ", 100))
	comp := stdFlateCompress(t, src, 6)
	rc, err := NewReader(bytes.NewReader(comp))
	if err != nil {
		t.Fatal(err)
	}
	if n, err := rc.Read(nil); n != 0 || err != nil {
		t.Fatalf("zero-length Read = %d, %v", n, err)
	}
	var out []byte
	one := make([]byte, 1)
	for {
		n, err := rc.Read(one)
		if n > 0 {
			out = append(out, one[0])
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("short read: %v", err)
		}
	}
	checkBytes(t, "byte-at-a-time output", out, src)
}
