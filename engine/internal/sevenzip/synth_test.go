package sevenzip

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"strings"
	"testing"
	"unicode/utf16"
)

// --- Minimal 7z writer used only by tests to exercise codec graphs ---

type synthCoder struct {
	id            []byte
	props         []byte
	numIn, numOut int // zero means 1,1
}

type synthFolder struct {
	coders      []synthCoder
	bindPairs   [][2]int
	packedIdx   []int
	packedData  [][]byte
	unpackSizes []uint64
	folderCRC   *uint32
	subSizes    []uint64
	subCRCs     []*uint32
}

type synthArchive struct {
	folders     []synthFolder
	streamNames []string
	emptyNames  []string
	dirNames    []string
}

func appendNum(dst []byte, v uint64) []byte {
	for l := 0; l < 8; l++ {
		if v < uint64(1)<<(7+7*l) {
			first := byte(0xFF) << uint(8-l)
			first |= byte(v >> (8 * uint(l)))
			dst = append(dst, first)
			for i := 0; i < l; i++ {
				dst = append(dst, byte(v>>(8*uint(i))))
			}
			return dst
		}
	}
	dst = append(dst, 0xFF)
	for i := 0; i < 8; i++ {
		dst = append(dst, byte(v>>(8*uint(i))))
	}
	return dst
}

func appendBits(dst []byte, bits []bool) []byte {
	var cur byte
	mask := byte(0x80)
	for _, b := range bits {
		if b {
			cur |= mask
		}
		mask >>= 1
		if mask == 0 {
			dst = append(dst, cur)
			cur = 0
			mask = 0x80
		}
	}
	if mask != 0x80 {
		dst = append(dst, cur)
	}
	return dst
}

func appendUTF16Z(dst []byte, s string) []byte {
	for _, u := range utf16.Encode([]rune(s)) {
		dst = append(dst, byte(u), byte(u>>8))
	}
	return append(dst, 0, 0)
}

func u32ptr(v uint32) *uint32 { return &v }

func crcPtr(b []byte) *uint32 {
	v := crc32.ChecksumIEEE(b)
	return &v
}

func (a synthArchive) build(t *testing.T) []byte {
	t.Helper()
	var header []byte
	header = append(header, idHeader)

	totalSubs := 0
	for _, f := range a.folders {
		if f.subSizes == nil {
			totalSubs++
		} else {
			totalSubs += len(f.subSizes)
		}
	}
	if totalSubs != len(a.streamNames) {
		t.Fatalf("synth: %d substreams but %d stream names", totalSubs, len(a.streamNames))
	}

	if len(a.folders) > 0 {
		header = append(header, idMainStreamsInfo, idPackInfo)
		header = append(header, 0) // pack position 0
		var packSizes []uint64
		for _, f := range a.folders {
			for _, pd := range f.packedData {
				packSizes = append(packSizes, uint64(len(pd)))
			}
		}
		header = appendNum(header, uint64(len(packSizes)))
		header = append(header, idSize)
		for _, sz := range packSizes {
			header = appendNum(header, sz)
		}
		header = append(header, idEnd)

		header = append(header, idUnpackInfo, idFolder)
		header = appendNum(header, uint64(len(a.folders)))
		header = append(header, 0)
		for _, f := range a.folders {
			header = appendNum(header, uint64(len(f.coders)))
			totalIn, totalOut := 0, 0
			for _, c := range f.coders {
				ni, no := c.numIn, c.numOut
				if ni == 0 && no == 0 {
					ni, no = 1, 1
				}
				flags := byte(len(c.id) & 0x0F)
				if ni != 1 || no != 1 {
					flags |= 0x10
				}
				if len(c.props) > 0 {
					flags |= 0x20
				}
				header = append(header, flags)
				header = append(header, c.id...)
				if flags&0x10 != 0 {
					header = appendNum(header, uint64(ni))
					header = appendNum(header, uint64(no))
				}
				if flags&0x20 != 0 {
					header = appendNum(header, uint64(len(c.props)))
					header = append(header, c.props...)
				}
				totalIn += ni
				totalOut += no
			}
			if len(f.bindPairs) != totalOut-1 {
				t.Fatalf("synth: bind pair count %d, want %d", len(f.bindPairs), totalOut-1)
			}
			for _, bp := range f.bindPairs {
				header = appendNum(header, uint64(bp[0]))
				header = appendNum(header, uint64(bp[1]))
			}
			nPacked := totalIn - len(f.bindPairs)
			if len(f.packedData) != nPacked {
				t.Fatalf("synth: %d packed streams, graph needs %d", len(f.packedData), nPacked)
			}
			if nPacked > 1 {
				if len(f.packedIdx) != nPacked {
					t.Fatalf("synth: packed indices missing")
				}
				for _, idx := range f.packedIdx {
					header = appendNum(header, uint64(idx))
				}
			}
		}
		header = append(header, idCodersUnpackSize)
		for _, f := range a.folders {
			for _, sz := range f.unpackSizes {
				header = appendNum(header, sz)
			}
		}
		anyFolderCRC := false
		allFolderCRC := true
		for _, f := range a.folders {
			if f.folderCRC != nil {
				anyFolderCRC = true
			} else {
				allFolderCRC = false
			}
		}
		if anyFolderCRC {
			header = append(header, idCRC)
			if allFolderCRC {
				header = append(header, 1)
			} else {
				header = append(header, 0)
				bits := make([]bool, len(a.folders))
				for i, f := range a.folders {
					bits[i] = f.folderCRC != nil
				}
				header = appendBits(header, bits)
			}
			for _, f := range a.folders {
				if f.folderCRC != nil {
					header = binary.LittleEndian.AppendUint32(header, *f.folderCRC)
				}
			}
		}
		header = append(header, idEnd) // end UnpackInfo

		anyMulti := false
		needSubCRC := false
		for _, f := range a.folders {
			n := 1
			if f.subSizes != nil {
				n = len(f.subSizes)
			}
			if n != 1 {
				anyMulti = true
			}
			if n != 1 || f.folderCRC == nil {
				needSubCRC = true
			}
		}
		if anyMulti || needSubCRC {
			header = append(header, idSubStreamsInfo)
			if anyMulti {
				header = append(header, idNumUnpackStream)
				for _, f := range a.folders {
					n := 1
					if f.subSizes != nil {
						n = len(f.subSizes)
					}
					header = appendNum(header, uint64(n))
				}
				header = append(header, idSize)
				for _, f := range a.folders {
					if f.subSizes == nil {
						continue
					}
					for _, sz := range f.subSizes[:len(f.subSizes)-1] {
						header = appendNum(header, sz)
					}
				}
			}
			var digests []*uint32
			for _, f := range a.folders {
				n := 1
				if f.subSizes != nil {
					n = len(f.subSizes)
				}
				if n == 1 && f.folderCRC != nil {
					continue
				}
				if f.subCRCs == nil {
					for i := 0; i < n; i++ {
						digests = append(digests, nil)
					}
				} else {
					if len(f.subCRCs) != n {
						t.Fatalf("synth: subCRCs length mismatch")
					}
					digests = append(digests, f.subCRCs...)
				}
			}
			anyDigest := false
			for _, d := range digests {
				if d != nil {
					anyDigest = true
				}
			}
			if anyDigest {
				header = append(header, idCRC)
				allDef := true
				for _, d := range digests {
					if d == nil {
						allDef = false
					}
				}
				if allDef {
					header = append(header, 1)
				} else {
					header = append(header, 0)
					bits := make([]bool, len(digests))
					for i, d := range digests {
						bits[i] = d != nil
					}
					header = appendBits(header, bits)
				}
				for _, d := range digests {
					if d != nil {
						header = binary.LittleEndian.AppendUint32(header, *d)
					}
				}
			}
			header = append(header, idEnd)
		}
		header = append(header, idEnd) // end StreamsInfo
	}

	header = append(header, idFilesInfo)
	allNames := append(append(append([]string{}, a.streamNames...), a.emptyNames...), a.dirNames...)
	header = appendNum(header, uint64(len(allNames)))
	var namesData []byte
	namesData = append(namesData, 0)
	for _, nm := range allNames {
		namesData = appendUTF16Z(namesData, nm)
	}
	header = append(header, idName)
	header = appendNum(header, uint64(len(namesData)))
	header = append(header, namesData...)
	if len(a.emptyNames)+len(a.dirNames) > 0 {
		bits := make([]bool, len(allNames))
		for i := len(a.streamNames); i < len(allNames); i++ {
			bits[i] = true
		}
		data := appendBits(nil, bits)
		header = append(header, idEmptyStream)
		header = appendNum(header, uint64(len(data)))
		header = append(header, data...)
		eb := make([]bool, 0, len(a.emptyNames)+len(a.dirNames))
		for range a.emptyNames {
			eb = append(eb, true)
		}
		for range a.dirNames {
			eb = append(eb, false)
		}
		data = appendBits(nil, eb)
		header = append(header, idEmptyFile)
		header = appendNum(header, uint64(len(data)))
		header = append(header, data...)
	}
	header = append(header, idEnd) // end FilesInfo
	header = append(header, idEnd) // end Header

	var packed []byte
	for _, f := range a.folders {
		for _, pd := range f.packedData {
			packed = append(packed, pd...)
		}
	}
	out := []byte{'7', 'z', 0xBC, 0xAF, 0x27, 0x1C, 0, 4}
	var start [20]byte
	binary.LittleEndian.PutUint64(start[0:8], uint64(len(packed)))
	binary.LittleEndian.PutUint64(start[8:16], uint64(len(header)))
	binary.LittleEndian.PutUint32(start[16:20], crc32.ChecksumIEEE(header))
	out = binary.LittleEndian.AppendUint32(out, crc32.ChecksumIEEE(start[:]))
	out = append(out, start[:]...)
	out = append(out, packed...)
	out = append(out, header...)
	return out
}

func openSynth(t *testing.T, a synthArchive) *Reader {
	t.Helper()
	blob := a.build(t)
	r, err := NewReader(bytes.NewReader(blob), int64(len(blob)))
	if err != nil {
		t.Fatalf("NewReader(synth): %v", err)
	}
	return r
}

func TestSyntheticLZMA2MultiSubstream(t *testing.T) {
	mixed := readTestdata(t, "mixed.bin")
	half := len(mixed) / 2
	blob := readTestdata(t, "lzma2_mixed.raw")
	r := openSynth(t, synthArchive{
		folders: []synthFolder{{
			coders:      []synthCoder{{id: coderLZMA2, props: []byte{8}}},
			packedData:  [][]byte{blob},
			unpackSizes: []uint64{uint64(len(mixed))},
			subSizes:    []uint64{uint64(half), uint64(len(mixed) - half)},
			subCRCs:     []*uint32{crcPtr(mixed[:half]), crcPtr(mixed[half:])},
		}},
		streamNames: []string{"part1", "part2"},
		dirNames:    []string{"folder"},
		emptyNames:  []string{"zero.bin"},
	})
	if len(r.File) != 4 {
		t.Fatalf("got %d entries", len(r.File))
	}
	if r.File[0].Name != "part1" || r.File[0].UncompressedSize != uint64(half) {
		t.Fatalf("entry 0: %+v", r.File[0])
	}
	if r.File[1].Name != "part2" || r.File[1].UncompressedSize != uint64(len(mixed)-half) {
		t.Fatalf("entry 1: %+v", r.File[1])
	}
	if r.File[2].IsDir || r.File[2].UncompressedSize != 0 {
		t.Fatalf("entry 2 should be an empty file: %+v", r.File[2])
	}
	if !r.File[3].IsDir {
		t.Fatalf("entry 3 should be a directory: %+v", r.File[3])
	}
	rc, err := r.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	got1, err := io.ReadAll(rc)
	rc.Close()
	if err != nil || !bytes.Equal(got1, mixed[:half]) {
		t.Fatalf("part1 mismatch (err=%v)", err)
	}
	rc, err = r.File[1].Open()
	if err != nil {
		t.Fatal(err)
	}
	got2, err := io.ReadAll(rc)
	rc.Close()
	if err != nil || !bytes.Equal(got2, mixed[half:]) {
		t.Fatalf("part2 mismatch (err=%v)", err)
	}
	// Empty file yields an empty reader.
	rc, err = r.File[2].Open()
	if err != nil {
		t.Fatal(err)
	}
	empty, err := io.ReadAll(rc)
	rc.Close()
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty file: %v %q", err, empty)
	}
}

func TestSyntheticBCJX86Chain(t *testing.T) {
	want := readTestdata(t, "x86.bin")
	comp := readTestdata(t, "lzma2_bcj_x86.raw")
	crc := crcPtr(want)
	folder := func(props []byte) synthFolder {
		return synthFolder{
			coders: []synthCoder{
				{id: coderLZMA2, props: []byte{8}},
				{id: coderBCJX86, props: props},
			},
			bindPairs:   [][2]int{{1, 0}},
			packedData:  [][]byte{comp},
			unpackSizes: []uint64{uint64(len(want)), uint64(len(want))},
			folderCRC:   crc,
		}
	}
	r := openSynth(t, synthArchive{
		folders:     []synthFolder{folder(nil), folder([]byte{0, 0, 0, 0})},
		streamNames: []string{"code-default-props", "code-zero-offset"},
	})
	for _, f := range r.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("%s: %v", f.Name, err)
		}
		got, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatalf("%s: %v", f.Name, err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("%s: BCJ x86 chain output mismatch", f.Name)
		}
	}
}

func TestSyntheticDeltaChain(t *testing.T) {
	want := readTestdata(t, "delta.bin")
	comp := readTestdata(t, "lzma2_delta.raw")
	r := openSynth(t, synthArchive{
		folders: []synthFolder{{
			coders: []synthCoder{
				{id: coderLZMA2, props: []byte{8}},
				{id: coderDelta, props: []byte{2}},
			},
			bindPairs:   [][2]int{{1, 0}},
			packedData:  [][]byte{comp},
			unpackSizes: []uint64{uint64(len(want)), uint64(len(want))},
			folderCRC:   crcPtr(want),
		}},
		streamNames: []string{"delta"},
	})
	rc, err := r.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(rc)
	rc.Close()
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("delta chain mismatch (err=%v)", err)
	}
}

func TestSyntheticBCJ2Chain(t *testing.T) {
	want := readTestdata(t, "x86.bin")[:60000]
	s := encodeBCJ2(want)
	r := openSynth(t, synthArchive{
		folders: []synthFolder{{
			coders: []synthCoder{
				{id: coderCopy},
				{id: coderBCJ2, numIn: 4, numOut: 1},
			},
			bindPairs:   [][2]int{{1, 0}},
			packedIdx:   []int{0, 2, 3, 4},
			packedData:  [][]byte{s.main, s.call, s.jump, s.rc},
			unpackSizes: []uint64{uint64(len(s.main)), uint64(len(want))},
			folderCRC:   crcPtr(want),
		}},
		streamNames: []string{"code"},
	})
	if len(r.File) != 1 || r.File[0].UncompressedSize != uint64(len(want)) {
		t.Fatalf("listing: %+v", r.File)
	}
	rc, err := r.File[0].Open()
	if err != nil {
		t.Fatalf("Open bcj2: %v", err)
	}
	got, err := io.ReadAll(rc)
	rc.Close()
	if err != nil {
		t.Fatalf("ReadAll bcj2: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("BCJ2 chain output mismatch")
	}
}

func TestSyntheticDeflateAndBZip2(t *testing.T) {
	want := readTestdata(t, "mixed.bin")[:300000]
	crc := crcPtr(want)
	r := openSynth(t, synthArchive{
		folders: []synthFolder{
			{
				coders:      []synthCoder{{id: coderDeflate}},
				packedData:  [][]byte{readTestdata(t, "deflate.raw")},
				unpackSizes: []uint64{uint64(len(want))},
				folderCRC:   crc,
			},
			{
				coders:      []synthCoder{{id: coderBZip2}},
				packedData:  [][]byte{readTestdata(t, "bzip2.raw")},
				unpackSizes: []uint64{uint64(len(want))},
				folderCRC:   crc,
			},
		},
		streamNames: []string{"deflate.out", "bzip2.out"},
	})
	for _, f := range r.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("%s: %v", f.Name, err)
		}
		got, err := io.ReadAll(rc)
		rc.Close()
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("%s mismatch (err=%v)", f.Name, err)
		}
	}
}

func TestSyntheticZstd(t *testing.T) {
	want := readTestdata(t, "zstd_text_plain.bin")
	comp := readTestdata(t, "zstd_text.zst")
	r := openSynth(t, synthArchive{
		folders: []synthFolder{{
			coders:      []synthCoder{{id: coderZstd}},
			packedData:  [][]byte{comp},
			unpackSizes: []uint64{uint64(len(want))},
			folderCRC:   crcPtr(want),
		}},
		streamNames: []string{"text.txt"},
	})
	rc, err := r.File[0].Open()
	if err != nil {
		t.Fatalf("Open zstd: %v", err)
	}
	got, err := io.ReadAll(rc)
	rc.Close()
	if err != nil {
		t.Fatalf("ReadAll zstd: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("zstd output mismatch")
	}

	// Corrupt zstd data must produce an error, not a panic.
	bad := append([]byte(nil), comp...)
	bad[len(bad)/2] ^= 0xFF
	r = openSynth(t, synthArchive{
		folders: []synthFolder{{
			coders:      []synthCoder{{id: coderZstd}},
			packedData:  [][]byte{bad},
			unpackSizes: []uint64{uint64(len(want))},
		}},
		streamNames: []string{"text.txt"},
	})
	if _, err := r.File[0].Open(); err == nil {
		t.Fatalf("corrupt zstd stream accepted")
	}
}

func TestSyntheticEncryptedAndUnsupported(t *testing.T) {
	t.Run("AES", func(t *testing.T) {
		r := openSynth(t, synthArchive{
			folders: []synthFolder{{
				coders:      []synthCoder{{id: coderAES, props: make([]byte, 16)}},
				packedData:  [][]byte{bytes.Repeat([]byte{0xAB}, 32)},
				unpackSizes: []uint64{32},
			}},
			streamNames: []string{"secret"},
		})
		if len(r.File) != 1 {
			t.Fatalf("listing failed")
		}
		_, err := r.File[0].Open()
		if err == nil {
			t.Fatalf("expected encrypted error")
		}
		var re *ReadError
		if !errors.As(err, &re) || !re.Encrypted {
			t.Fatalf("expected ReadError{Encrypted:true}, got %T %v", err, err)
		}
		if !errors.Is(err, ErrEncrypted) {
			t.Fatalf("expected ErrEncrypted in chain, got %v", err)
		}
	})

	unsupported := []struct {
		name string
		id   []byte
	}{
		{"PPMd", coderPPMd},
		{"LZ4", coderLZ4},
		{"Brotli", coderBrotli},
		{"unknown", []byte{0x12, 0x34, 0x56}},
	}
	for _, tc := range unsupported {
		t.Run(tc.name, func(t *testing.T) {
			r := openSynth(t, synthArchive{
				folders: []synthFolder{{
					coders:      []synthCoder{{id: tc.id, props: []byte{1, 2, 3}}},
					packedData:  [][]byte{bytes.Repeat([]byte{0x11}, 16)},
					unpackSizes: []uint64{16},
				}},
				streamNames: []string{"x"},
			})
			_, err := r.File[0].Open()
			if err == nil {
				t.Fatalf("expected unsupported coder error")
			}
			if !errors.Is(err, ErrUnsupported) {
				t.Fatalf("expected ErrUnsupported, got %v", err)
			}
			var re *ReadError
			if errors.As(err, &re) && re.Encrypted {
				t.Fatalf("unsupported coder must not be reported as encrypted")
			}
		})
	}
}

func TestSyntheticUnsupportedTopology(t *testing.T) {
	// Coder 1 has two outputs; only single-output coders are supported.
	r := openSynth(t, synthArchive{
		folders: []synthFolder{{
			coders: []synthCoder{
				{id: coderCopy},
				{id: coderCopy, numIn: 2, numOut: 2},
			},
			bindPairs:   [][2]int{{1, 0}, {2, 1}},
			packedData:  [][]byte{[]byte("abcd")},
			unpackSizes: []uint64{4, 4, 8},
		}},
		streamNames: []string{"x"},
	})
	_, err := r.File[0].Open()
	if !errors.Is(err, ErrUnsupported) || !strings.Contains(err.Error(), "output") {
		t.Fatalf("expected unsupported topology error, got %v", err)
	}
}

func TestSyntheticCRCAndSizeErrors(t *testing.T) {
	want := readTestdata(t, "delta.bin")
	comp := readTestdata(t, "lzma2_delta.raw")
	base := func(crc *uint32, unpack uint64) synthFolder {
		return synthFolder{
			coders: []synthCoder{
				{id: coderLZMA2, props: []byte{8}},
				{id: coderDelta, props: []byte{2}},
			},
			bindPairs:   [][2]int{{1, 0}},
			packedData:  [][]byte{comp},
			unpackSizes: []uint64{uint64(len(want)), unpack},
			folderCRC:   crc,
		}
	}

	t.Run("folder crc", func(t *testing.T) {
		bad := *crcPtr(want)
		bad ^= 1
		r := openSynth(t, synthArchive{folders: []synthFolder{base(&bad, uint64(len(want)))}, streamNames: []string{"x"}})
		if _, err := r.File[0].Open(); !errors.Is(err, ErrCorrupt) {
			t.Fatalf("expected CRC error, got %v", err)
		}
	})

	t.Run("unpack size too large", func(t *testing.T) {
		crc := crcPtr(want)
		r := openSynth(t, synthArchive{folders: []synthFolder{base(crc, uint64(len(want))+100)}, streamNames: []string{"x"}})
		if _, err := r.File[0].Open(); err == nil {
			t.Fatalf("expected error for oversized unpack size")
		}
	})

	t.Run("unpack size too small", func(t *testing.T) {
		crc := crcPtr(want)
		r := openSynth(t, synthArchive{folders: []synthFolder{base(crc, uint64(len(want))-100)}, streamNames: []string{"x"}})
		if _, err := r.File[0].Open(); err == nil {
			t.Fatalf("expected error for undersized unpack size")
		}
	})

	t.Run("substream crc", func(t *testing.T) {
		bad := *crcPtr(want)
		bad ^= 0x80
		r := openSynth(t, synthArchive{
			folders: []synthFolder{{
				coders: []synthCoder{
					{id: coderLZMA2, props: []byte{8}},
					{id: coderDelta, props: []byte{2}},
				},
				bindPairs:   [][2]int{{1, 0}},
				packedData:  [][]byte{comp},
				unpackSizes: []uint64{uint64(len(want)), uint64(len(want))},
				subSizes:    []uint64{60000, uint64(len(want) - 60000)},
				subCRCs:     []*uint32{crcPtr(want[:60000]), &bad},
			}},
			streamNames: []string{"a", "b"},
		})
		rc, err := r.File[0].Open()
		if err != nil {
			t.Fatalf("first file: %v", err)
		}
		d, err := io.ReadAll(rc)
		rc.Close()
		if err != nil || !bytes.Equal(d, want[:60000]) {
			t.Fatalf("first file mismatch: %v", err)
		}
		rc, err = r.File[1].Open()
		if err != nil {
			t.Fatalf("second file open: %v", err)
		}
		// The mismatch is detected as soon as the last byte is consumed;
		// io.ReadFull discards the error when the buffer fills exactly, so
		// probe once more (as io.ReadAll would).
		buf := make([]byte, len(want)-60000)
		_, err = io.ReadFull(rc, buf)
		if err == nil {
			_, err = rc.Read(make([]byte, 1))
		}
		rc.Close()
		if err == nil {
			t.Fatalf("expected substream CRC error")
		}
	})
}

func TestSyntheticEncryptedHeader(t *testing.T) {
	// Build an archive whose next header is an EncodedHeader describing an
	// AES-encrypted folder: OpenReader must report ReadError{Encrypted:true}.
	var next []byte
	next = append(next, idEncodedHeader)
	next = append(next, idPackInfo)
	next = append(next, 0) // pack position
	next = appendNum(next, 1)
	next = append(next, idSize)
	next = appendNum(next, 32)
	next = append(next, idEnd)
	next = append(next, idUnpackInfo, idFolder)
	next = appendNum(next, 1)
	next = append(next, 0) // external
	next = appendNum(next, 1)
	next = append(next, 0x24) // id size 4 + properties
	next = append(next, coderAES...)
	next = appendNum(next, 16)
	next = append(next, make([]byte, 16)...)
	next = append(next, idCodersUnpackSize)
	next = appendNum(next, 64)
	next = append(next, idEnd) // end UnpackInfo
	next = append(next, idEnd) // end StreamsInfo

	packed := bytes.Repeat([]byte{0x5A}, 32)
	blob := []byte{'7', 'z', 0xBC, 0xAF, 0x27, 0x1C, 0, 4}
	var start [20]byte
	binary.LittleEndian.PutUint64(start[0:8], uint64(len(packed)))
	binary.LittleEndian.PutUint64(start[8:16], uint64(len(next)))
	binary.LittleEndian.PutUint32(start[16:20], crc32.ChecksumIEEE(next))
	blob = binary.LittleEndian.AppendUint32(blob, crc32.ChecksumIEEE(start[:]))
	blob = append(blob, start[:]...)
	blob = append(blob, packed...)
	blob = append(blob, next...)

	_, err := NewReader(bytes.NewReader(blob), int64(len(blob)))
	if err == nil {
		t.Fatalf("encrypted header accepted")
	}
	var re *ReadError
	if !errors.As(err, &re) || !re.Encrypted {
		t.Fatalf("got %T %v, want ReadError{Encrypted:true}", err, err)
	}
	if !errors.Is(err, ErrEncrypted) {
		t.Fatalf("error chain lacks ErrEncrypted: %v", err)
	}
}

func TestSyntheticEmptyAndDirsOnly(t *testing.T) {
	r := openSynth(t, synthArchive{
		dirNames:   []string{"dirA", "dirB"},
		emptyNames: []string{"empty.txt"},
	})
	if len(r.File) != 3 {
		t.Fatalf("entries=%d", len(r.File))
	}
	if r.File[0].Name != "empty.txt" || r.File[0].IsDir || r.File[0].UncompressedSize != 0 {
		t.Fatalf("empty file: %+v", r.File[0])
	}
	if !r.File[1].IsDir || !r.File[2].IsDir {
		t.Fatalf("dirs: %+v %+v", r.File[1], r.File[2])
	}
	if r.File[1].UncompressedSize != 0 {
		t.Fatalf("dir size: %+v", r.File[1])
	}
	// Totally empty archive.
	r = openSynth(t, synthArchive{})
	if len(r.File) != 0 {
		t.Fatalf("empty archive entries=%d", len(r.File))
	}
}
