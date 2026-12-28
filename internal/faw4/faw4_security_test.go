package faw4

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
)

func faw4PutU(buf *bytes.Buffer, v uint64) {
	var tmp [10]byte
	n := binary.PutUvarint(tmp[:], v)
	buf.Write(tmp[:n])
}

type faw4TestBlock struct {
	stored, raw uint64
	codec       byte
}

type faw4TestEntry struct {
	kind byte
	name string
	size uint64
	link string
}

func faw4TestRawCatalogue(total uint64, blocks []faw4TestBlock, entries []faw4TestEntry) []byte {
	var buf bytes.Buffer
	buf.Write(faw4CatalogueMagic[:])
	faw4PutU(&buf, total)
	faw4PutU(&buf, uint64(len(blocks)))
	var zeroHash [32]byte
	for _, b := range blocks {
		faw4PutU(&buf, b.stored)
		faw4PutU(&buf, b.raw)
		buf.WriteByte(b.codec)
		buf.Write(zeroHash[:])
	}
	faw4PutU(&buf, uint64(len(entries)))
	for _, e := range entries {
		buf.WriteByte(e.kind)
		faw4PutU(&buf, uint64(len(e.name)))
		buf.WriteString(e.name)
		faw4PutU(&buf, uint64(uint64(1700000000)<<1)) // zigzag positive mtime
		faw4PutU(&buf, 0644)
		switch e.kind {
		case 2:
			faw4PutU(&buf, e.size)
			buf.Write(zeroHash[:])
		case 3:
			faw4PutU(&buf, uint64(len(e.link)))
			buf.WriteString(e.link)
		}
	}
	return buf.Bytes()
}

func TestFAW4HeaderTrailerValidation(t *testing.T) {
	baseHdr := faw4Header{CodecHint: 1, BlockSize: faw4BlockFast}
	valid := baseHdr.build()
	var h faw4Header
	if e := h.parse(valid); e != nil {
		t.Fatalf("valid header rejected: %v", e)
	}
	rebuild := func(mut func([]byte)) []byte {
		b := append([]byte(nil), valid...)
		mut(b)
		binary.LittleEndian.PutUint32(b[124:128], crc32.ChecksumIEEE(b[:124]))
		return b
	}
	badHeaders := [][]byte{
		rebuild(func(b []byte) { b[48] = 1 }),                                  // reserved byte 48
		rebuild(func(b []byte) { b[123] = 0x80 }),                              // reserved byte 123
		rebuild(func(b []byte) { b[15] = 1 }),                                  // reserved byte 15
		rebuild(func(b []byte) { b[12] = 0x80 }),                               // unknown flag bit
		rebuild(func(b []byte) { b[14] = 3 }),                                  // invalid codec hint
		rebuild(func(b []byte) { b[16] = 0; b[17] = 0; b[18] = 0; b[19] = 0 }), // zero block size
		rebuild(func(b []byte) { binary.LittleEndian.PutUint32(b[16:20], 12345) }),
		rebuild(func(b []byte) { binary.LittleEndian.PutUint32(b[20:24], 600000) }), // iters on plain archive
		rebuild(func(b []byte) { b[24] = 7 }),                                       // salt on plain archive
		rebuild(func(b []byte) { b[40] = 9 }),                                       // base nonce on plain archive
		func() []byte { // encrypted with zero salt
			b := rebuild(func(b []byte) {
				binary.LittleEndian.PutUint16(b[12:14], faw4FlagEncrypted)
				binary.LittleEndian.PutUint32(b[20:24], 1000)
				b[40] = 1
			})
			return b
		}(),
		func() []byte { // encrypted with too few iterations
			b := rebuild(func(b []byte) {
				binary.LittleEndian.PutUint16(b[12:14], faw4FlagEncrypted)
				binary.LittleEndian.PutUint32(b[20:24], 999)
				b[24] = 1
			})
			return b
		}(),
		func() []byte { // encrypted with too many iterations
			b := rebuild(func(b []byte) {
				binary.LittleEndian.PutUint16(b[12:14], faw4FlagEncrypted)
				binary.LittleEndian.PutUint32(b[20:24], faw4MaxKDFIters+1)
				b[24] = 1
			})
			return b
		}(),
	}
	for i, raw := range badHeaders {
		var x faw4Header
		if e := x.parse(raw); e == nil {
			t.Fatalf("bad header %d accepted", i)
		}
	}
	// Bad CRC without recomputation.
	badCRC := append([]byte(nil), valid...)
	badCRC[16] ^= 1
	var x faw4Header
	if x.parse(badCRC) == nil {
		t.Fatal("header with bad CRC accepted")
	}
	// Valid encrypted header.
	enc := rebuild(func(b []byte) {
		binary.LittleEndian.PutUint16(b[12:14], faw4FlagEncrypted|faw4FlagRecovery)
		binary.LittleEndian.PutUint32(b[20:24], 1000)
		b[24] = 1
		b[40] = 2
	})
	if e := x.parse(enc); e != nil {
		t.Fatalf("valid encrypted header rejected: %v", e)
	}

	tr := faw4Trailer{CatalogueOffset: 128, CatalogueStored: 20, CatalogueCodec: 0}
	tb := tr.build(valid, bytes.Repeat([]byte{'x'}, 20))
	var tt faw4Trailer
	if e := tt.parse(tb); e != nil {
		t.Fatalf("valid trailer rejected: %v", e)
	}
	badTrailers := [][]byte{}
	for _, off := range []int{44, 48, 63, 96, 123} {
		b := append([]byte(nil), tb...)
		b[off] = 1
		binary.LittleEndian.PutUint32(b[124:128], crc32.ChecksumIEEE(b[:124]))
		badTrailers = append(badTrailers, b)
	}
	setU32 := func(off int, v uint32) []byte {
		b := append([]byte(nil), tb...)
		binary.LittleEndian.PutUint32(b[off:off+4], v)
		binary.LittleEndian.PutUint32(b[124:128], crc32.ChecksumIEEE(b[:124]))
		return b
	}
	setU64 := func(off int, v uint64) []byte {
		b := append([]byte(nil), tb...)
		binary.LittleEndian.PutUint64(b[off:off+8], v)
		binary.LittleEndian.PutUint32(b[124:128], crc32.ChecksumIEEE(b[:124]))
		return b
	}
	badTrailers = append(badTrailers,
		setU32(40, 2),  // invalid catalogue codec
		setU64(8, 0),   // catalogue offset below header
		setU64(8, 100), // catalogue offset below header
		setU64(16, 0),  // zero catalogue stored
		setU64(16, faw4CatalogueLimit+17),
		setU64(8, ^uint64(0)), // overflow offset
		setU64(16, ^uint64(0)),
		func() []byte {
			b := append([]byte(nil), tb...)
			b[10] ^= 0xff
			return b
		}(),
	)
	for i, raw := range badTrailers {
		var x faw4Trailer
		if e := x.parse(raw); e == nil {
			t.Fatalf("bad trailer %d accepted", i)
		}
	}
}

func TestFAW4CatalogueParserHardening(t *testing.T) {
	bs := uint32(faw4BlockFast)
	validRaw := faw4TestRawCatalogue(10,
		[]faw4TestBlock{{stored: 10, raw: 10, codec: faw4CodecRaw}},
		[]faw4TestEntry{
			{kind: 1, name: "dir"},
			{kind: 2, name: "dir/a.txt", size: 10},
			{kind: 3, name: "link", link: "dir/a.txt"},
		})
	cat, e := decodeFAW4Catalogue(validRaw, bs, false)
	if e != nil {
		t.Fatalf("valid catalogue rejected: %v", e)
	}
	if len(cat.Entries) != 3 || len(cat.Blocks) != 1 || cat.Total != 10 {
		t.Fatalf("valid catalogue decoded unexpectedly: %+v", cat)
	}
	if _, e := decodeFAW4Catalogue(append(append([]byte(nil), validRaw...), 0), bs, false); e == nil {
		t.Fatal("catalogue with trailing byte accepted")
	}
	for n := 0; n < len(validRaw); n++ {
		if _, e := decodeFAW4Catalogue(validRaw[:n], bs, false); e == nil {
			t.Fatalf("truncated catalogue (%d bytes) accepted", n)
		}
	}
	for i := 0; i < len(validRaw); i++ {
		m := append([]byte(nil), validRaw...)
		m[i] ^= 0xff
		_, _ = decodeFAW4Catalogue(m, bs, false)
	}
	// Encrypted catalogue enforces the 16-byte overhead bounds.
	encRaw := faw4TestRawCatalogue(10,
		[]faw4TestBlock{{stored: 26, raw: 10, codec: faw4CodecRaw}},
		[]faw4TestEntry{{kind: 2, name: "a", size: 10}})
	if _, e := decodeFAW4Catalogue(encRaw, bs, true); e != nil {
		t.Fatalf("valid encrypted catalogue rejected: %v", e)
	}
	badRawCat := faw4TestRawCatalogue(10,
		[]faw4TestBlock{{stored: 25, raw: 10, codec: faw4CodecRaw}},
		[]faw4TestEntry{{kind: 2, name: "a", size: 10}})
	if _, e := decodeFAW4Catalogue(badRawCat, bs, true); e == nil {
		t.Fatal("encrypted raw block with wrong stored size accepted")
	}

	oneBlock := func(raw uint64) []faw4TestBlock {
		return []faw4TestBlock{{stored: raw, raw: raw, codec: faw4CodecRaw}}
	}
	fileEnt := func(name string, size uint64) []faw4TestEntry {
		return []faw4TestEntry{{kind: 2, name: name, size: size}}
	}
	badCats := []struct {
		name string
		raw  []byte
	}{
		{"total over limit", faw4TestRawCatalogue(maxTotal+1, oneBlock(10), fileEnt("a", 10))},
		{"block count mismatch", faw4TestRawCatalogue(10, []faw4TestBlock{{10, 10, 0}, {10, 10, 0}}, fileEnt("a", 10))},
		{"raw size mismatch total", faw4TestRawCatalogue(10, []faw4TestBlock{{9, 9, 0}}, fileEnt("a", 10))},
		{"raw size too large for last block", faw4TestRawCatalogue(10, []faw4TestBlock{{11, 11, 0}}, fileEnt("a", 10))},
		{"raw codec stored mismatch", faw4TestRawCatalogue(10, []faw4TestBlock{{11, 10, 0}}, fileEnt("a", 10))},
		{"invalid codec", faw4TestRawCatalogue(10, []faw4TestBlock{{10, 10, 3}}, fileEnt("a", 10))},
		{"compressed stored too small", faw4TestRawCatalogue(10, []faw4TestBlock{{0, 10, 1}}, fileEnt("a", 10))},
		{"compressed stored too large", faw4TestRawCatalogue(10, []faw4TestBlock{{27, 10, 1}}, fileEnt("a", 10))},
		{"zero total with block", faw4TestRawCatalogue(0, []faw4TestBlock{{0, 0, 0}}, nil)},
		{"entry sizes do not sum", faw4TestRawCatalogue(10, oneBlock(10), fileEnt("a", 9))},
		{"entry size over total", faw4TestRawCatalogue(10, oneBlock(10), fileEnt("a", 11))},
		{"empty name", faw4TestRawCatalogue(10, oneBlock(10), fileEnt("", 10))},
		{"too long name", faw4TestRawCatalogue(10, oneBlock(10), fileEnt(strings.Repeat("a", 3001), 10))},
		{"traversal name", faw4TestRawCatalogue(10, oneBlock(10), fileEnt("../escape", 10))},
		{"absolute name", faw4TestRawCatalogue(10, oneBlock(10), fileEnt("/etc/passwd", 10))},
		{"drive name", faw4TestRawCatalogue(10, oneBlock(10), fileEnt("C:/x", 10))},
		{"backslash name", faw4TestRawCatalogue(10, oneBlock(10), fileEnt(`a\b`, 10))},
		{"reserved device name", faw4TestRawCatalogue(10, oneBlock(10), fileEnt("CON", 10))},
		{"trailing dot name", faw4TestRawCatalogue(10, oneBlock(10), fileEnt("bad./x", 10))},
		{"control name", faw4TestRawCatalogue(10, oneBlock(10), fileEnt("a\x01b", 10))},
		{"duplicate case-insensitive", faw4TestRawCatalogue(20, oneBlock(20), []faw4TestEntry{{2, "A.txt", 10, ""}, {2, "a.txt", 10, ""}})},
		{"duplicate explicit", faw4TestRawCatalogue(20, oneBlock(20), []faw4TestEntry{{2, "a.txt", 10, ""}, {2, "a.txt", 10, ""}})},
		{"file used as dir", faw4TestRawCatalogue(20, oneBlock(20), []faw4TestEntry{{2, "a", 10, ""}, {2, "a/b", 10, ""}})},
		{"case ambiguous parent", faw4TestRawCatalogue(20, oneBlock(20), []faw4TestEntry{{2, "Dir/a", 10, ""}, {2, "dir/b", 10, ""}})},
		{"symlink escaping", faw4TestRawCatalogue(0, nil, []faw4TestEntry{{3, "link", 0, "../../escape"}})},
		{"symlink absolute", faw4TestRawCatalogue(0, nil, []faw4TestEntry{{3, "link", 0, "/etc/passwd"}})},
		{"symlink drive", faw4TestRawCatalogue(0, nil, []faw4TestEntry{{3, "link", 0, `C:\Windows\x`}})},
		{"symlink backslash relative", faw4TestRawCatalogue(0, nil, []faw4TestEntry{{3, "link", 0, `sub\file`}})},
		{"symlink empty", faw4TestRawCatalogue(0, nil, []faw4TestEntry{{3, "link", 0, ""}})},
		{"symlink NUL", faw4TestRawCatalogue(0, nil, []faw4TestEntry{{3, "link", 0, "a\x00b"}})},
		{"symlink over 4096", faw4TestRawCatalogue(0, nil, []faw4TestEntry{{3, "link", 0, strings.Repeat("a", 4097)}})},
		{"symlink parent then child", faw4TestRawCatalogue(10, oneBlock(10), []faw4TestEntry{{3, "dir", 0, "other"}, {2, "dir/x", 10, ""}})},
	}
	for _, c := range badCats {
		if _, e := decodeFAW4Catalogue(c.raw, bs, false); e == nil {
			t.Fatalf("bad catalogue %q accepted", c.name)
		}
	}
	// Entry count over maxFiles is rejected without allocating entries.
	var huge bytes.Buffer
	huge.Write(faw4CatalogueMagic[:])
	faw4PutU(&huge, 0)
	faw4PutU(&huge, 0)
	faw4PutU(&huge, maxFiles+1)
	if _, e := decodeFAW4Catalogue(huge.Bytes(), bs, false); e == nil {
		t.Fatal("catalogue with too many entries accepted")
	}
	// NameGuard byte limit.
	g := newNameGuard()
	g.byteLimit = 8
	if e := g.validate("12345678", false); e != nil {
		t.Fatalf("limit equal rejected: %v", e)
	}
	if e := g.validate("x", false); e == nil {
		t.Fatal("name byte limit exceeded accepted")
	}
}

func TestFAW4CryptoParameters(t *testing.T) {
	goodSalt := bytes.Repeat([]byte{1}, 16)
	if _, e := faw4DeriveKey("", goodSalt, 1000); !errors.Is(e, errArchivePasswordRequired) {
		t.Fatalf("empty password: %v", e)
	}
	if _, e := faw4DeriveKey(strings.Repeat("p", faw4MaxPasswordLen+1), goodSalt, 1000); e == nil {
		t.Fatal("overlong password accepted")
	}
	if _, e := faw4DeriveKey("pw", goodSalt[:15], 1000); e == nil {
		t.Fatal("short salt accepted")
	}
	if _, e := faw4DeriveKey("pw", nil, 1000); e == nil {
		t.Fatal("nil salt accepted")
	}
	if _, e := faw4DeriveKey("pw", goodSalt, faw4MinKDFIters-1); e == nil {
		t.Fatal("too few iterations accepted")
	}
	if _, e := faw4DeriveKey("pw", goodSalt, faw4MaxKDFIters+1); e == nil {
		t.Fatal("too many iterations accepted")
	}
	if _, e := newFAW4Cipher("pw", make([]byte, 16), 1000, [8]byte{}); e == nil {
		t.Fatal("all-zero salt accepted")
	}
	c, e := newFAW4Cipher("pw", goodSalt, faw4MinKDFIters, [8]byte{1, 2, 3})
	if e != nil {
		t.Fatal(e)
	}
	hdr := make([]byte, faw4HeaderSize)
	if _, e := c.sealFrame(hdr, faw4FrameData, faw4CatalogueCounter, []byte("x")); e == nil {
		t.Fatal("data frame with catalogue counter allowed")
	}
	if _, e := c.sealFrame(hdr, faw4FrameCatalogue, 0, []byte("x")); e == nil {
		t.Fatal("catalogue frame with data counter allowed")
	}
	if _, e := c.sealFrame(hdr, 7, 0, []byte("x")); e == nil {
		t.Fatal("unknown frame type allowed")
	}
	sealed, e := c.sealFrame(hdr, faw4FrameData, 5, []byte("plain"))
	if e != nil {
		t.Fatal(e)
	}
	if _, e := c.openFrame(hdr, faw4FrameCatalogue, 5, sealed); e == nil {
		t.Fatal("frame accepted under wrong type AAD")
	}
	if _, e := c.openFrame(hdr, faw4FrameData, 6, sealed); e == nil {
		t.Fatal("frame accepted under wrong counter AAD")
	}
	opened, e := c.openFrame(hdr, faw4FrameData, 5, sealed)
	if e != nil || string(opened) != "plain" {
		t.Fatalf("valid frame failed: %q %v", opened, e)
	}
}

func faw4TestArchive(t *testing.T, root string, opts faw4Options, level int) (string, string) {
	t.Helper()
	_, src, _ := faw4Fixture(t, 8<<10, 40<<10)
	out := filepath.Join(root, "archive.faw")
	ctx := withFAW4Options(context.Background(), opts)
	if e := packFAW4(ctx, []string{src}, out, level, nil); e != nil {
		t.Fatal(e)
	}
	return out, src
}

func TestFAW4MutationResilience(t *testing.T) {
	root := t.TempDir()
	out, _ := faw4TestArchive(t, root, faw4Options{Codec: "zstd", RecoveryPercent: 3}, 1)
	orig, e := os.ReadFile(out)
	if e != nil {
		t.Fatal(e)
	}
	encRoot := t.TempDir()
	encOut, _ := faw4TestArchive(t, encRoot, faw4Options{Codec: "zstd", RecoveryPercent: 2, Password: "mut-pass"}, 1)
	encOrig, e := os.ReadFile(encOut)
	if e != nil {
		t.Fatal(e)
	}
	exercise := func(name string, base []byte, password string, iterations int) {
		dir := t.TempDir()
		for i := 0; i < iterations; i++ {
			b := append([]byte(nil), base...)
			x := uint64(i+1)*0x9e3779b97f4a7c15 ^ 0x123456789abcdef
			pos := func(n int) int {
				x ^= x << 13
				x ^= x >> 7
				x ^= x << 17
				if n <= 0 {
					return 0
				}
				return int(x % uint64(n))
			}
			switch i % 5 {
			case 0:
				for k := 0; k < 1+pos(4); k++ {
					p := pos(len(b))
					b[p] ^= byte(1 + pos(255))
				}
			case 1:
				b = b[:pos(len(b))]
			case 2:
				b = append(b, byte(pos(255)), byte(pos(255)))
			case 3:
				if len(b) > 16 {
					start := pos(len(b))
					for k := start; k < len(b) && k < start+16; k++ {
						b[k] = 0xff
					}
				}
			case 4:
				if len(b) > 0 {
					b = b[:0]
				}
			}
			p := filepath.Join(dir, fmt.Sprintf("m%d.faw", i))
			if e := os.WriteFile(p, b, 0600); e != nil {
				t.Fatal(e)
			}
			ctx := context.Background()
			if password != "" && i%25 == 0 {
				ctx = withFAW4Options(ctx, faw4Options{Password: password})
			}
			if src, se := openFAW4Source(p); se == nil {
				_, _ = readFAW4Parsed(ctx, src, faw4OptionsFrom(ctx).Password)
				src.Close()
			}
			_, _ = scanArchive(ctx, p, nil)
			if v, ve := archiveVersion(p); ve == nil && v == 4 {
				dest := filepath.Join(dir, fmt.Sprintf("out%d", i))
				_ = unpack(ctx, p, dest, nil)
				if _, se := os.Stat(dest); se == nil {
					_ = os.RemoveAll(dest)
				}
			}
			_ = archiveNeedsPassword(p)
			_, _ = faw4RepairArchive(ctx, p)
			if _, se := os.Stat(p); se == nil {
				_ = os.Remove(p)
			}
		}
	}
	exercise("plain-recovery", orig, "", 90)
	exercise("encrypted-recovery", encOrig, "mut-pass", 70)

	// Repair on the untouched recovery archive must be a no-op that writes nothing.
	copyPath := filepath.Join(root, "intact.faw")
	if e := os.WriteFile(copyPath, orig, 0600); e != nil {
		t.Fatal(e)
	}
	fixed, e := faw4RepairArchive(context.Background(), copyPath)
	if e != nil || fixed != 0 {
		t.Fatalf("intact archive repair: fixed=%d err=%v", fixed, e)
	}
	after, _ := os.ReadFile(copyPath)
	if !bytes.Equal(after, orig) {
		t.Fatal("intact archive changed by repair")
	}
}

func TestFAW4VolumesResolutionHardening(t *testing.T) {
	root, src, want := faw4Fixture(t, 8<<10, 220<<10)
	out := filepath.Join(root, "vol.faw")
	ctx := withFAW4Options(context.Background(), faw4Options{Codec: "zstd", VolumeSize: 64 << 10})
	if e := packFAW4(ctx, []string{src}, out, 1, nil); e != nil {
		t.Fatal(e)
	}
	matches, _ := filepath.Glob(out + ".[0-9][0-9][0-9]")
	sort.Strings(matches)
	if len(matches) < 3 {
		t.Fatalf("need at least 3 volumes, got %v", matches)
	}
	orig := map[string][]byte{}
	for _, p := range matches {
		b, e := os.ReadFile(p)
		if e != nil {
			t.Fatal(e)
		}
		orig[p] = b
	}
	restore := func() {
		for _, p := range matches {
			if e := os.WriteFile(p, orig[p], 0600); e != nil {
				t.Fatal(e)
			}
		}
		os.Remove(out + ".005")
		os.Remove(out + ".006")
	}
	checkFails := func(label string) {
		t.Helper()
		if _, e := scanArchive(context.Background(), out, nil); e == nil {
			t.Fatalf("%s: scan succeeded", label)
		}
		dest := filepath.Join(root, "out-"+strings.ReplaceAll(label, " ", "_"))
		if e := unpack(context.Background(), out, dest, nil); e == nil {
			t.Fatalf("%s: unpack succeeded", label)
		}
		if _, e := os.Stat(dest); e == nil {
			t.Fatalf("%s: destination created after failure", label)
		}
		if _, e := faw4RepairArchive(context.Background(), out); e == nil {
			t.Fatalf("%s: repair succeeded", label)
		}
	}
	// Missing middle volume truncates the stream.
	os.Remove(matches[1])
	checkFails("missing middle")
	restore()
	// Missing first volume.
	os.Remove(matches[0])
	checkFails("missing first")
	restore()
	// Zero-byte volume.
	os.WriteFile(matches[1], nil, 0600)
	checkFails("zero middle")
	restore()
	// Extra non-contiguous part beyond a gap is ignored; the archive still reads.
	os.WriteFile(out+".006", []byte("stray"), 0600)
	if _, e := scanArchive(context.Background(), out, nil); e != nil {
		t.Fatalf("non-contiguous extra part broke reading: %v", e)
	}
	dest := filepath.Join(root, "out-extra-gap")
	if e := unpack(context.Background(), out, dest, nil); e != nil {
		t.Fatalf("non-contiguous extra part unpack: %v", e)
	}
	faw4CheckExtracted(t, dest, want)
	os.Remove(out + ".006")
	// Extra contiguous part makes the joined stream longer and invalid.
	os.WriteFile(out+".005", []byte("garbage"), 0600)
	checkFails("contiguous extra")
	restore()

	// Too many volumes is rejected before publishing anything.
	badDir := t.TempDir()
	badOut := filepath.Join(badDir, "tiny.faw")
	tctx := withFAW4Options(context.Background(), faw4Options{Codec: "zstd", VolumeSize: 1})
	if e := packFAW4(tctx, []string{src}, badOut, 1, nil); e == nil {
		t.Fatal("1-byte volume size accepted")
	}
	left, _ := os.ReadDir(badDir)
	if len(left) != 0 {
		t.Fatalf("failed volume pack left files: %v", left)
	}
	if e := packFAW4(withFAW4Options(context.Background(), faw4Options{VolumeSize: -1}), []string{src}, badOut, 1, nil); e == nil {
		t.Fatal("negative volume size accepted")
	}
}

func TestFAW4VolumeRepairBoundariesAndBeyond(t *testing.T) {
	root, src, want := faw4Fixture(t, 8<<10, 1500<<10)
	out := filepath.Join(root, "volrep.faw")
	volSize := int64(256 << 10)
	ctx := withFAW4Options(context.Background(), faw4Options{Codec: "zstd", RecoveryPercent: 5, VolumeSize: volSize})
	if e := packFAW4(ctx, []string{src}, out, 1, nil); e != nil {
		t.Fatal(e)
	}
	matches, _ := filepath.Glob(out + ".[0-9][0-9][0-9]")
	sort.Strings(matches)
	if len(matches) < 4 {
		t.Fatalf("need several volumes, got %v", matches)
	}
	orig := map[string][]byte{}
	var total int64
	for _, p := range matches {
		b, e := os.ReadFile(p)
		if e != nil {
			t.Fatal(e)
		}
		orig[p] = b
		total += int64(len(b))
	}
	// Locate the recovery parity offset from the parsed recovery record.
	p, e := openFAW4Patcher(out)
	if e != nil {
		t.Fatal(e)
	}
	trRaw := make([]byte, faw4TrailerSize)
	if e := faw4ReadFullAt(p, trRaw, total-faw4TrailerSize); e != nil {
		t.Fatal(e)
	}
	var tr faw4Trailer
	if e := tr.parse(trRaw); e != nil {
		t.Fatal(e)
	}
	info, e := parseFAW4Recovery(p, tr.RecoveryOffset, tr.RecoveryStored, uint64(total))
	p.Close()
	if e != nil {
		t.Fatal(e)
	}
	parityOff := int64(info.ParityOffset)
	writeLogical := func(off int64, val byte) {
		var pos int64
		for _, vp := range matches {
			cur, e := os.ReadFile(vp)
			if e != nil {
				t.Fatal(e)
			}
			if off < pos+int64(len(cur)) {
				cur[off-pos] ^= val
				if e := os.WriteFile(vp, cur, 0600); e != nil {
					t.Fatal(e)
				}
				return
			}
			pos += int64(len(cur))
		}
		t.Fatalf("offset %d beyond volumes", off)
	}
	restore := func() {
		for _, vp := range matches {
			if e := os.WriteFile(vp, orig[vp], 0600); e != nil {
				t.Fatal(e)
			}
		}
	}
	// Three damaged slices exceed the two parity slices of this stripe: repair
	// must fail and must not modify any volume.
	writeLogical(128+10, 0x11)
	writeLogical(65536+20, 0x22)
	writeLogical(2*65536+30, 0x33)
	damaged := map[string][]byte{}
	for _, vp := range matches {
		b, _ := os.ReadFile(vp)
		damaged[vp] = b
	}
	if _, e := faw4RepairArchive(context.Background(), out); e == nil {
		t.Fatal("repair beyond redundancy succeeded")
	}
	for _, vp := range matches {
		b, _ := os.ReadFile(vp)
		if !bytes.Equal(b, damaged[vp]) {
			t.Fatalf("failed repair modified volume %s", vp)
		}
	}
	restore()
	// One data slice in volume 1 and one parity slice in the last volume:
	// repair crosses volume boundaries and restores every byte.
	writeLogical(128+10, 0x44)
	writeLogical(parityOff+7, 0x55)
	if e := faw4Repair(out); e != nil {
		t.Fatalf("repair across volume boundaries: %v", e)
	}
	for _, vp := range matches {
		b, _ := os.ReadFile(vp)
		if !bytes.Equal(b, orig[vp]) {
			t.Fatalf("volume %s differs after repair", vp)
		}
	}
	dest := filepath.Join(root, "out-repaired")
	if e := unpack(context.Background(), out, dest, nil); e != nil {
		t.Fatal(e)
	}
	faw4CheckExtracted(t, dest, want)
}

func TestFAW4EncryptedVolumesRecoveryAndWrongPassword(t *testing.T) {
	root, src, want := faw4Fixture(t, 8<<10, 180<<10)
	out := filepath.Join(root, "encvolrep.faw")
	pass := "enc-volume-pass"
	o := faw4Options{Codec: "zstd", Password: pass, RecoveryPercent: 1, VolumeSize: 64 << 10}
	ctx := withFAW4Options(context.Background(), o)
	if e := packFAW4(ctx, []string{src}, out, 1, nil); e != nil {
		t.Fatal(e)
	}
	matches, _ := filepath.Glob(out + ".[0-9][0-9][0-9]")
	sort.Strings(matches)
	if len(matches) < 3 {
		t.Fatalf("need volumes, got %v", matches)
	}
	orig, _ := os.ReadFile(matches[1])
	// Wrong password repeatedly: no extraction, no repair writes.
	for i := 0; i < 3; i++ {
		wctx := withFAW4Options(context.Background(), faw4Options{Password: "wrong"})
		if _, e := scanArchive(wctx, out, nil); !errors.Is(e, errWrongArchivePassword) {
			t.Fatalf("wrong password scan #%d = %v", i, e)
		}
		dest := filepath.Join(root, fmt.Sprintf("wrong-%d", i))
		if e := unpack(wctx, out, dest, nil); !errors.Is(e, errWrongArchivePassword) {
			t.Fatalf("wrong password unpack #%d = %v", i, e)
		}
		if _, e := os.Stat(dest); e == nil {
			t.Fatalf("wrong password created destination #%d", i)
		}
	}
	if _, e := scanArchive(context.Background(), out, nil); !errors.Is(e, errArchivePasswordRequired) {
		t.Fatalf("missing password = %v", e)
	}
	now, _ := os.ReadFile(matches[1])
	if !bytes.Equal(orig, now) {
		t.Fatal("wrong password attempts modified archive volumes")
	}
	// Corrupt one byte inside volume 2; repair works without the password.
	mod := append([]byte(nil), orig...)
	mod[1000] ^= 0xff
	if e := os.WriteFile(matches[1], mod, 0600); e != nil {
		t.Fatal(e)
	}
	if e := faw4Repair(out); e != nil {
		t.Fatalf("encrypted volume repair: %v", e)
	}
	after, _ := os.ReadFile(matches[1])
	if !bytes.Equal(after, orig) {
		t.Fatal("encrypted volume not restored by repair")
	}
	dest := filepath.Join(root, "out")
	if e := unpack(ctx, out, dest, nil); e != nil {
		t.Fatal(e)
	}
	faw4CheckExtracted(t, dest, want)
}

func TestFAW4EdgeCasesEmptyTinyAndNames(t *testing.T) {
	root := t.TempDir()
	// Empty file archive.
	srcEmpty := filepath.Join(root, "empty")
	if e := os.MkdirAll(srcEmpty, 0700); e != nil {
		t.Fatal(e)
	}
	emptyFile := filepath.Join(srcEmpty, "zero.bin")
	if e := os.WriteFile(emptyFile, nil, 0600); e != nil {
		t.Fatal(e)
	}
	out := filepath.Join(root, "empty.faw")
	if e := packFAW4(withFAW4Options(context.Background(), faw4Options{Codec: "zstd", RecoveryPercent: 2}), []string{srcEmpty}, out, 1, nil); e != nil {
		t.Fatal(e)
	}
	ents, e := scanArchive(context.Background(), out, nil)
	if e != nil || len(ents) != 2 {
		t.Fatalf("empty archive scan: %v %v", ents, e)
	}
	dest := filepath.Join(root, "empty-out")
	if e := unpack(context.Background(), out, dest, nil); e != nil {
		t.Fatal(e)
	}
	st, e := os.Stat(filepath.Join(dest, "empty", "zero.bin"))
	if e != nil || st.Size() != 0 {
		t.Fatalf("empty file: %v %v", st, e)
	}
	// Empty archive file itself (not a FAW archive).
	zeroPath := filepath.Join(root, "zero.faw")
	os.WriteFile(zeroPath, nil, 0600)
	if _, e := scanArchive(context.Background(), zeroPath, nil); e == nil {
		t.Fatal("0-byte .faw accepted")
	}
	if e := unpack(context.Background(), zeroPath, filepath.Join(root, "zero-out"), nil); e == nil {
		t.Fatal("0-byte .faw unpacked")
	}
	if _, e := faw4RepairArchive(context.Background(), zeroPath); e == nil {
		t.Fatal("0-byte .faw repaired")
	}

	// Many tiny files, unicode and space-containing names.
	srcMany := filepath.Join(root, "many")
	if e := os.MkdirAll(filepath.Join(srcMany, "вложенная папка"), 0700); e != nil {
		t.Fatal(e)
	}
	want := map[string][]byte{}
	for i := 0; i < 300; i++ {
		rel := fmt.Sprintf("tiny_%03d.txt", i)
		if i%3 == 0 {
			rel = filepath.Join("вложенная папка", fmt.Sprintf("файл %03d (копия).txt", i))
		}
		data := []byte(fmt.Sprintf("tiny %d\n", i))
		if e := os.WriteFile(filepath.Join(srcMany, rel), data, 0600); e != nil {
			t.Fatal(e)
		}
		want[filepath.ToSlash(rel)] = data
	}
	outMany := filepath.Join(root, "many.faw")
	if e := packFAW4(withFAW4Options(context.Background(), faw4Options{Codec: "zstd"}), []string{srcMany}, outMany, 1, nil); e != nil {
		t.Fatal(e)
	}
	destMany := filepath.Join(root, "many-out")
	if e := unpack(context.Background(), outMany, destMany, nil); e != nil {
		t.Fatal(e)
	}
	for rel, data := range want {
		got, e := os.ReadFile(filepath.Join(destMany, "many", filepath.FromSlash(rel)))
		if e != nil || !bytes.Equal(got, data) {
			t.Fatalf("tiny file %s: %v", rel, e)
		}
	}
	// Catalogue with a 3000-byte name is accepted by safeName bounds, 3001 is not.
	maxName := strings.Repeat("a", 3000)
	if _, e := safeName(maxName); e != nil {
		t.Fatalf("3000-byte name rejected: %v", e)
	}
	if _, e := safeName(strings.Repeat("a", 3001)); e == nil {
		t.Fatal("3001-byte name accepted")
	}

	// Duplicate archive names from inputs with differently cased roots.
	baseA := filepath.Join(root, "dupA", "Root")
	baseB := filepath.Join(root, "dupB", "root")
	os.MkdirAll(baseA, 0700)
	os.MkdirAll(baseB, 0700)
	os.WriteFile(filepath.Join(baseA, "f.txt"), []byte("a"), 0600)
	os.WriteFile(filepath.Join(baseB, "f.txt"), []byte("b"), 0600)
	if e := packFAW4(context.Background(), []string{baseA, baseB}, filepath.Join(root, "dup.faw"), 1, nil); e == nil {
		t.Fatal("duplicate archive names accepted")
	}

	// Destination already exists or parent is a file: nothing is overwritten.
	existing := filepath.Join(root, "existing")
	os.MkdirAll(existing, 0700)
	keep := filepath.Join(existing, "keep.txt")
	os.WriteFile(keep, []byte("keep"), 0600)
	if e := unpack(context.Background(), outMany, existing, nil); e == nil {
		t.Fatal("existing destination overwritten")
	}
	if b, _ := os.ReadFile(keep); string(b) != "keep" {
		t.Fatal("existing destination content changed")
	}
	parentFile := filepath.Join(root, "parentfile")
	os.WriteFile(parentFile, []byte("x"), 0600)
	if e := unpack(context.Background(), outMany, filepath.Join(parentFile, "sub"), nil); e == nil {
		t.Fatal("unpack into path under regular file succeeded")
	}
	roDir := filepath.Join(root, "ro-dest-parent")
	os.MkdirAll(roDir, 0700)
	if e := os.Chmod(roDir, 0555); e == nil {
		defer os.Chmod(roDir, 0700)
		if probe, pe := os.CreateTemp(roDir, "probe"); pe == nil {
			probe.Close()
			os.Remove(probe.Name())
		} else {
			roDest := filepath.Join(roDir, "out")
			if e := unpack(context.Background(), outMany, roDest, nil); e == nil {
				t.Fatal("unpack into read-only destination succeeded")
			}
			if _, e := os.Stat(roDest); e == nil {
				t.Fatal("read-only destination created")
			}
			entries, _ := os.ReadDir(roDir)
			if len(entries) != 0 {
				t.Fatalf("read-only destination left files: %v", entries)
			}
		}
	}

	// Overlong password is rejected before creating output.
	longOut := filepath.Join(root, "longpass.faw")
	if e := packFAW4(withFAW4Options(context.Background(), faw4Options{Password: strings.Repeat("p", faw4MaxPasswordLen+1)}), []string{srcMany}, longOut, 1, nil); e == nil {
		t.Fatal("overlong password accepted")
	}
	if _, e := os.Lstat(longOut); !os.IsNotExist(e) {
		t.Fatal("overlong password left output")
	}
}

func TestFAW4ReadOnlyArchiveAndSymlinkExtraction(t *testing.T) {
	root, src, want := faw4Fixture(t, 8<<10, 120<<10)
	out := filepath.Join(root, "ro.faw")
	ctx := withFAW4Options(context.Background(), faw4Options{Codec: "zstd", RecoveryPercent: 5})
	if e := packFAW4(ctx, []string{src}, out, 1, nil); e != nil {
		t.Fatal(e)
	}
	orig, _ := os.ReadFile(out)
	damaged := append([]byte(nil), orig...)
	damaged[faw4HeaderSize+100] ^= 0x7f
	if e := os.WriteFile(out, damaged, 0600); e != nil {
		t.Fatal(e)
	}
	if e := os.Chmod(out, 0444); e != nil {
		t.Fatal(e)
	}
	defer os.Chmod(out, 0600)
	if f, e := os.OpenFile(out, os.O_RDWR, 0); e == nil {
		f.Close()
	} else {
		dest := filepath.Join(root, "ro-out")
		if e := unpack(ctx, out, dest, nil); e == nil {
			t.Fatal("read-only damaged archive unpacked")
		}
		if _, e := os.Stat(dest); e == nil {
			t.Fatal("read-only archive failure left destination")
		}
		after, _ := os.ReadFile(out)
		if !bytes.Equal(after, damaged) {
			t.Fatal("read-only damaged archive was modified")
		}
	}
	os.Chmod(out, 0600)
	if e := os.WriteFile(out, orig, 0600); e != nil {
		t.Fatal(e)
	}
	// After restoring write permission, auto-repair works again.
	damaged2 := append([]byte(nil), orig...)
	damaged2[faw4HeaderSize+100] ^= 0x7f
	if e := os.WriteFile(out, damaged2, 0600); e != nil {
		t.Fatal(e)
	}
	dest2 := filepath.Join(root, "ro-out2")
	if e := unpack(ctx, out, dest2, nil); e != nil {
		t.Fatalf("auto-repair after restoring permissions: %v", e)
	}
	faw4CheckExtracted(t, dest2, want)

	if runtime.GOOS == "windows" {
		return
	}
	// setuid/setgid bits are stored but never restored on extraction.
	suDir := filepath.Join(root, "suid")
	os.MkdirAll(suDir, 0700)
	suFile := filepath.Join(suDir, "tool")
	if e := os.WriteFile(suFile, []byte("#!/bin/sh\n"), 0600); e != nil {
		t.Fatal(e)
	}
	if e := os.Chmod(suFile, 0755|os.ModeSetuid); e != nil {
		t.Skipf("chmod setuid unavailable: %v", e)
	}
	suOut := filepath.Join(root, "su.faw")
	if e := packFAW4(context.Background(), []string{suDir}, suOut, 1, nil); e != nil {
		t.Fatal(e)
	}
	ent, e := scanArchive(context.Background(), suOut, nil)
	if e != nil {
		t.Fatal(e)
	}
	foundSetuid := false
	for _, a := range ent {
		if a.Name == "suid/tool" && a.Mode&04000 != 0 {
			foundSetuid = true
		}
	}
	if !foundSetuid {
		t.Fatal("setuid bit not stored in catalogue")
	}
	suDest := filepath.Join(root, "su-out")
	if e := unpack(context.Background(), suOut, suDest, nil); e != nil {
		t.Fatal(e)
	}
	st, e := os.Stat(filepath.Join(suDest, "suid", "tool"))
	if e != nil {
		t.Fatal(e)
	}
	if st.Mode()&os.ModeSetuid != 0 || st.Mode().Perm() != 0755 {
		t.Fatalf("extracted mode %v, want 0755 without setuid", st.Mode())
	}
	// Symlinked archive/volume paths are rejected instead of followed.
	real, e := os.ReadFile(suOut)
	if e != nil {
		t.Fatal(e)
	}
	realPath := filepath.Join(root, "real.faw")
	os.WriteFile(realPath, real, 0600)
	linkPath := filepath.Join(root, "link.faw")
	if e := os.Symlink(realPath, linkPath); e == nil {
		if _, e := scanArchive(context.Background(), linkPath, nil); e == nil {
			t.Fatal("symlinked archive accepted")
		}
	}
}

func TestFAW4RecoveryMetadataHardening(t *testing.T) {
	// Crafted recovery record: 100000 stripes all claiming k=m=1 while the
	// protected region has one slice. Must be rejected from header bounds
	// before any per-stripe allocations.
	const stripeCount = 100000
	metaLen := uint64(stripeCount) * 16
	parityBytes := uint64(faw4RecoverySlice)
	recoveryOffset := uint64(faw4HeaderSize)
	recoveryStored := uint64(faw4RecoveryHdrSize) + metaLen + parityBytes
	totalSize := recoveryOffset + recoveryStored + faw4TrailerSize
	buf := make([]byte, totalSize)
	hdr := buf[recoveryOffset : recoveryOffset+faw4RecoveryHdrSize]
	copy(hdr[0:8], faw4RecoveryMagicStr)
	binary.LittleEndian.PutUint32(hdr[8:12], faw4RecoverySlice)
	binary.LittleEndian.PutUint32(hdr[12:16], 5)
	binary.LittleEndian.PutUint32(hdr[16:20], stripeCount)
	binary.LittleEndian.PutUint32(hdr[20:24], faw4RecoveryMaxData)
	binary.LittleEndian.PutUint64(hdr[24:32], recoveryOffset)
	binary.LittleEndian.PutUint64(hdr[32:40], metaLen)
	binary.LittleEndian.PutUint64(hdr[40:48], parityBytes)
	meta := buf[recoveryOffset+faw4RecoveryHdrSize : recoveryOffset+faw4RecoveryHdrSize+metaLen]
	for i := 0; i < stripeCount; i++ {
		binary.LittleEndian.PutUint32(meta[i*16:], 1)
		binary.LittleEndian.PutUint32(meta[i*16+4:], 1)
	}
	binary.LittleEndian.PutUint32(hdr[48:52], crc32.ChecksumIEEE(meta))
	binary.LittleEndian.PutUint32(hdr[56:60], crc32.ChecksumIEEE(hdr[:56]))
	r := bytes.NewReader(buf)
	if _, e := parseFAW4Recovery(r, recoveryOffset, recoveryStored, totalSize); e == nil {
		t.Fatal("crafted recovery metadata accepted")
	}
	// Minimal malformed recovery headers.
	for _, tc := range []struct {
		name string
		mut  func([]byte)
	}{
		{"wrong magic", func(h []byte) { h[0] = 'X' }},
		{"zero stripes", func(h []byte) { binary.LittleEndian.PutUint32(h[16:20], 0) }},
		{"bad percent", func(h []byte) { binary.LittleEndian.PutUint32(h[12:16], 9) }},
		{"bad slice size", func(h []byte) { binary.LittleEndian.PutUint32(h[8:12], 4096) }},
		{"bad max data", func(h []byte) { binary.LittleEndian.PutUint32(h[20:24], 127) }},
		{"protected len mismatch", func(h []byte) { binary.LittleEndian.PutUint64(h[24:32], recoveryOffset+1) }},
		{"metadata zero", func(h []byte) { binary.LittleEndian.PutUint64(h[32:40], 0) }},
		{"parity zero", func(h []byte) { binary.LittleEndian.PutUint64(h[40:48], 0) }},
	} {
		b := append([]byte(nil), hdr...)
		tc.mut(b)
		binary.LittleEndian.PutUint32(b[56:60], crc32.ChecksumIEEE(b[:56]))
		r2 := bytes.NewReader(buf)
		copy(buf[recoveryOffset:], b)
		if _, e := parseFAW4Recovery(r2, recoveryOffset, recoveryStored, totalSize); e == nil {
			t.Fatalf("malformed recovery header %q accepted", tc.name)
		}
	}

	// faw4RepairPass rejects malformed in-memory recovery info without writing.
	mp := &faw4MemPatcher{data: make([]byte, 3*65536)}
	if _, e := faw4RepairPass(context.Background(), mp, nil, true); e == nil {
		t.Fatal("nil recovery info accepted")
	}
	if _, e := faw4RepairPass(context.Background(), mp, &faw4RecoveryInfo{SliceSize: 1, ProtectedLen: 100, ParityOffset: 200}, true); e == nil {
		t.Fatal("bad slice size accepted")
	}
	info := &faw4RecoveryInfo{
		SliceSize:    faw4RecoverySlice,
		ProtectedLen: 65536,
		ParityOffset: 65536,
		Stripes:      []faw4RecoveryStripe{{K: 2, M: 1, CRCs: []uint32{1}}},
	}
	if _, e := faw4RepairPass(context.Background(), mp, info, true); e == nil {
		t.Fatal("malformed CRC table accepted")
	}
	for name, malformed := range map[string]*faw4RecoveryInfo{
		"missing data slices": {
			SliceSize: faw4RecoverySlice, ProtectedLen: 2 * faw4RecoverySlice,
			ParityOffset: 2 * faw4RecoverySlice,
			Stripes:      []faw4RecoveryStripe{{K: 1, M: 1, CRCs: make([]uint32, 2)}},
		},
		"extra data slices": {
			SliceSize: faw4RecoverySlice, ProtectedLen: faw4RecoverySlice,
			ParityOffset: faw4RecoverySlice,
			Stripes:      []faw4RecoveryStripe{{K: 2, M: 1, CRCs: make([]uint32, 3)}},
		},
		"parity outside file": {
			SliceSize: faw4RecoverySlice, ProtectedLen: faw4RecoverySlice,
			ParityOffset: 3 * faw4RecoverySlice,
			Stripes:      []faw4RecoveryStripe{{K: 1, M: 1, CRCs: make([]uint32, 2)}},
		},
		"overflowing parity": {
			SliceSize: faw4RecoverySlice, ProtectedLen: faw4RecoverySlice,
			ParityOffset: ^uint64(0) - uint64(faw4RecoverySlice) + 1,
			Stripes:      []faw4RecoveryStripe{{K: 1, M: 1, CRCs: make([]uint32, 2)}},
		},
	} {
		if _, e := faw4RepairPass(context.Background(), mp, malformed, true); e == nil {
			t.Fatalf("%s recovery layout accepted", name)
		}
	}
	if mp.writes != 0 {
		t.Fatalf("failed repair pass wrote %d times", mp.writes)
	}
	// Malformed RS inputs return errors instead of panicking.
	data := [][]byte{make([]byte, 16), make([]byte, 16)}
	parity := [][]byte{make([]byte, 16)}
	for _, c := range []struct {
		k, m int
		d, p [][]byte
		bd   []int
		bp   []int
	}{
		{0, 1, data, parity, nil, nil},
		{2, 0, data, parity, nil, nil},
		{2, 1, data[:1], parity, nil, nil},
		{2, 1, [][]byte{make([]byte, 8), make([]byte, 16)}, parity, nil, nil},
		{2, 1, data, parity, []int{-1}, nil},
		{2, 1, data, parity, []int{2}, nil},
		{2, 1, data, parity, []int{0, 0}, nil},
		{2, 1, data, parity, nil, []int{1}},
		{2, 1, data, parity, []int{0, 1}, []int{0}},
	} {
		if e := faw4RSReconstruct(c.k, c.m, 16, c.d, c.p, c.bd, c.bp); e == nil {
			t.Fatalf("invalid RS call accepted: %+v", c)
		}
	}

	// Corrupting the recovery header of a real archive: repair errors and does
	// not modify any byte.
	root := t.TempDir()
	out, _ := faw4TestArchive(t, root, faw4Options{Codec: "zstd", RecoveryPercent: 2}, 1)
	orig, _ := os.ReadFile(out)
	var tr faw4Trailer
	if e := tr.parse(orig[len(orig)-faw4TrailerSize:]); e != nil {
		t.Fatal(e)
	}
	bad := append([]byte(nil), orig...)
	bad[tr.RecoveryOffset+16] ^= 0xff // stripe count field
	if e := os.WriteFile(out, bad, 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := faw4RepairArchive(context.Background(), out); e == nil {
		t.Fatal("repair with corrupt recovery header succeeded")
	}
	after, _ := os.ReadFile(out)
	if !bytes.Equal(after, bad) {
		t.Fatal("repair with corrupt recovery header modified archive")
	}

	// Recovery metadata whose stored CRC does not match the actually
	// reconstructed data: the verification pass must reject the repair and
	// write nothing.
	if e := os.WriteFile(out, orig, 0600); e != nil {
		t.Fatal(e)
	}
	tampered := append([]byte(nil), orig...)
	metaOff := int(tr.RecoveryOffset) + faw4RecoveryHdrSize
	recoveryMetaLen := binary.LittleEndian.Uint64(orig[tr.RecoveryOffset+32 : tr.RecoveryOffset+40])
	binary.LittleEndian.PutUint32(tampered[metaOff+8:metaOff+12], crc32.ChecksumIEEE(orig[:10])^1)
	binary.LittleEndian.PutUint32(tampered[tr.RecoveryOffset+48:tr.RecoveryOffset+52], crc32.ChecksumIEEE(tampered[metaOff:metaOff+int(recoveryMetaLen)]))
	binary.LittleEndian.PutUint32(tampered[tr.RecoveryOffset+56:tr.RecoveryOffset+60], crc32.ChecksumIEEE(tampered[tr.RecoveryOffset:tr.RecoveryOffset+56]))
	tampered[faw4HeaderSize+100] ^= 0xff
	if e := os.WriteFile(out, tampered, 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := faw4RepairArchive(context.Background(), out); e == nil {
		t.Fatal("repair with inconsistent stored slice CRC succeeded")
	}
	after, _ = os.ReadFile(out)
	if !bytes.Equal(after, tampered) {
		t.Fatal("failed verification modified the archive")
	}
}

func TestFAW4EncryptedMetadataNoPlaintextLeak(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	if e := os.MkdirAll(src, 0700); e != nil {
		t.Fatal(e)
	}
	secretName := "SECRET_FILENAME_9f3a7c.txt"
	secretBody := "SECRET_BODY_MARKER_5e8b1d_SECRET_BODY_MARKER_5e8b1d\n"
	if e := os.WriteFile(filepath.Join(src, secretName), []byte(secretBody), 0600); e != nil {
		t.Fatal(e)
	}
	out := filepath.Join(root, "leak.faw")
	ctx := withFAW4Options(context.Background(), faw4Options{Codec: "zstd", Password: "leak-pass", RecoveryPercent: 2, VolumeSize: 64 << 10})
	if e := packFAW4(ctx, []string{src}, out, 1, nil); e != nil {
		t.Fatal(e)
	}
	matches, _ := filepath.Glob(out + ".[0-9][0-9][0-9]")
	files := matches
	if len(files) == 0 {
		files = []string{out}
	}
	for _, p := range files {
		b, e := os.ReadFile(p)
		if e != nil {
			t.Fatal(e)
		}
		if bytes.Contains(b, []byte(secretName)) || bytes.Contains(b, []byte("SECRET_BODY_MARKER")) {
			t.Fatalf("plaintext name/body leaked in %s", p)
		}
	}
	// Wrong password error text must not echo the password or names.
	dest := filepath.Join(root, "out")
	e := unpack(withFAW4Options(context.Background(), faw4Options{Password: "bad-secret-pass"}), out, dest, nil)
	if !errors.Is(e, errWrongArchivePassword) {
		t.Fatalf("wrong password error = %v", e)
	}
	if strings.Contains(e.Error(), "bad-secret-pass") || strings.Contains(e.Error(), secretName) {
		t.Fatalf("error leaks secret data: %v", e)
	}
	if _, se := os.Stat(dest); se == nil {
		t.Fatal("wrong password created destination")
	}
	// Overlong password on scan/unpack is rejected without writing.
	longCtx := withFAW4Options(context.Background(), faw4Options{Password: strings.Repeat("x", faw4MaxPasswordLen+1)})
	if _, e := scanArchive(longCtx, out, nil); e == nil {
		t.Fatal("overlong password scan succeeded")
	}
	if e := unpack(longCtx, out, dest, nil); e == nil {
		t.Fatal("overlong password unpack succeeded")
	}
	if _, se := os.Stat(dest); se == nil {
		t.Fatal("overlong password created destination")
	}
}

type faw4MemPatcher struct {
	data   []byte
	writes int
	short  bool
}

func (m *faw4MemPatcher) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 || off >= int64(len(m.data)) {
		return 0, errors.New("EOF")
	}
	n := copy(p, m.data[off:])
	if n < len(p) {
		return n, errors.New("EOF")
	}
	return n, nil
}
func (m *faw4MemPatcher) WriteAt(p []byte, off int64) (int, error) {
	m.writes++
	if off < 0 || off+int64(len(p)) > int64(len(m.data)) {
		return 0, errors.New("short write")
	}
	if m.short && len(p) > 0 {
		copy(m.data[off:], p[:len(p)-1])
		return len(p) - 1, nil
	}
	copy(m.data[off:], p)
	return len(p), nil
}
func (m *faw4MemPatcher) Size() int64  { return int64(len(m.data)) }
func (m *faw4MemPatcher) Close() error { return nil }

func TestFAW4RepairRejectsSuccessfulShortWrite(t *testing.T) {
	data := faw4PseudoRandom(0x5a17, faw4RecoverySlice)
	parity := faw4RSEncodeStripe([][]byte{data}, 1, 1, faw4RecoverySlice)[0]
	all := make([]byte, 2*faw4RecoverySlice)
	copy(all, data)
	copy(all[faw4RecoverySlice:], parity)
	info := &faw4RecoveryInfo{
		SliceSize:    faw4RecoverySlice,
		ProtectedLen: faw4RecoverySlice,
		ParityOffset: faw4RecoverySlice,
		Stripes: []faw4RecoveryStripe{{
			K:    1,
			M:    1,
			CRCs: []uint32{crc32.ChecksumIEEE(data), crc32.ChecksumIEEE(parity)},
		}},
	}
	all[123] ^= 0xff
	p := &faw4MemPatcher{data: all, short: true}
	if _, err := faw4RepairPass(context.Background(), p, info, true); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("repair short write error = %v, want %v", err, io.ErrShortWrite)
	}
}

func TestFAW4RecoveryEncodingDeterministic(t *testing.T) {
	root := t.TempDir()
	data := faw4PseudoRandom(0xabcdef, 1500<<10)
	orig := filepath.Join(root, "orig.bin")
	if e := os.WriteFile(orig, data, 0600); e != nil {
		t.Fatal(e)
	}
	for _, percent := range []int{1, 5} {
		f1, e := os.OpenFile(filepath.Join(root, fmt.Sprintf("w1-%d.bin", percent)), os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0600)
		if e != nil {
			t.Fatal(e)
		}
		f4, e := os.OpenFile(filepath.Join(root, fmt.Sprintf("w4-%d.bin", percent)), os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0600)
		if e != nil {
			t.Fatal(e)
		}
		for _, f := range []*os.File{f1, f4} {
			if _, e := f.Write(data); e != nil {
				t.Fatal(e)
			}
		}
		s1, e1 := faw4WriteRecovery(context.Background(), f1, int64(len(data)), percent, 1)
		s4, e4 := faw4WriteRecovery(context.Background(), f4, int64(len(data)), percent, 4)
		if e1 != nil || e4 != nil || s1 != s4 {
			t.Fatalf("percent %d sizes %d/%d errs %v/%v", percent, s1, s4, e1, e4)
		}
		f1.Close()
		f4.Close()
		b1, _ := os.ReadFile(f1.Name())
		b4, _ := os.ReadFile(f4.Name())
		if !bytes.Equal(b1, b4) {
			t.Fatalf("percent %d parallel recovery output differs from sequential", percent)
		}
		// The recovery metadata must parse as valid.
		r := bytes.NewReader(b4)
		info, e := parseFAW4Recovery(r, uint64(len(data)), uint64(s4), uint64(len(b4))+faw4TrailerSize)
		if e != nil {
			t.Fatalf("percent %d written recovery unparsable: %v", percent, e)
		}
		if len(info.Stripes) == 0 || info.ProtectedLen != uint64(len(data)) {
			t.Fatalf("percent %d parsed recovery unexpected: %+v", percent, info)
		}
	}
	// Verify the copy source file is unchanged.
	got, _ := os.ReadFile(orig)
	if !bytes.Equal(got, data) {
		t.Fatal("source data changed")
	}
}

func TestFAW4CachedAndStreamingExtraction(t *testing.T) {
	root, src, want := faw4Fixture(t, 8<<10, 1500<<10)
	out := filepath.Join(root, "both.faw")
	ctx := withFAW4Options(context.Background(), faw4Options{Codec: "zstd"})
	if e := packFAW4(ctx, []string{src}, out, 1, nil); e != nil {
		t.Fatal(e)
	}
	old := faw4ExtractCacheLimit
	defer func() { faw4ExtractCacheLimit = old }()
	for i, lim := range []int64{64 << 20, 0} {
		faw4ExtractCacheLimit = lim
		dest := filepath.Join(root, fmt.Sprintf("extract-%d", i))
		if e := unpack(ctx, out, dest, nil); e != nil {
			t.Fatalf("limit %d: %v", lim, e)
		}
		faw4CheckExtracted(t, dest, want)
	}
}

func TestFAW4VolumeSuffixAndHelpers(t *testing.T) {
	cases := []struct {
		in   string
		base string
		idx  int
		ok   bool
	}{
		{"a.faw.001", "a.faw", 1, true},
		{"a.faw.123", "a.faw", 123, true},
		{"a.faw.0001", "a.faw", 1, true},
		{".001", "", 0, false},
		{"a.01", "", 0, false},
		{"a.faw.abc", "", 0, false},
		{"a.faw.1234567890", "", 0, false},
		{"a.faw.9999999999", "", 0, false},
		{"plain", "", 0, false},
	}
	for _, c := range cases {
		base, idx, ok := faw4VolumeSuffix(c.in)
		if ok != c.ok || (ok && (base != c.base || idx != c.idx)) {
			t.Fatalf("faw4VolumeSuffix(%q) = %q,%d,%v", c.in, base, idx, ok)
		}
	}
	// Existing non-regular path is rejected by source/patcher openers.
	dir := t.TempDir()
	if _, e := openFAW4Source(dir); e == nil {
		t.Fatal("directory accepted as archive source")
	}
	if _, e := openFAW4Patcher(dir); e == nil {
		t.Fatal("directory accepted as archive patcher")
	}
	// archiveNeedsPassword never panics on tiny files.
	p := filepath.Join(dir, "tiny.faw")
	os.WriteFile(p, []byte("FAWUSK"), 0600)
	if archiveNeedsPassword(p) {
		t.Fatal("short file reported encrypted")
	}
	os.WriteFile(p, []byte("FAWUSK\r\n\x04\x00\x10"), 0600)
	_ = archiveNeedsPassword(p)
}
