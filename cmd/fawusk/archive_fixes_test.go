package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Unknown FAW header versions must be reported as an unsupported archive, not
// silently treated as a plain file / ZIP even when the extension is different.
// Version 5 is the FAW 5 format and is covered by the FAW 5 tests.
func TestFAWMagicUnknownVersionRejected(t *testing.T) {
	dir := t.TempDir()
	for _, v := range []byte{0, 6, 255} {
		p := filepath.Join(dir, "fake.zip")
		h := make([]byte, 64)
		copy(h, fawMagic[:])
		h[8] = v
		h[9] = 0
		if e := os.WriteFile(p, h, 0600); e != nil {
			t.Fatal(e)
		}
		if got, e := archiveVersion(p); e == nil || got != 0 {
			t.Fatalf("version %d: archiveVersion = %d, %v; want error", v, got, e)
		}
		if _, e := scanArchive(context.Background(), p, nil); e == nil {
			t.Fatalf("version %d: scanArchive accepted a FAW file with an unknown version", v)
		}
	}
}

// Multi-extent ISO files sum their segment lengths in 64 bits: the legacy
// 32-bit r.size field can wrap, which would truncate a legitimate >4 GiB file
// or mask an over-limit entry.
func TestISOMultiExtentSizeIs64Bit(t *testing.T) {
	var r isoDirRec
	r.addSegment(10, 0x80000000, 0)
	r.addSegment(20, 0x80000000, 0)
	r.addSegment(30, 0x80000000, 0)
	if r.total != 6<<30 {
		t.Fatalf("total = %d, want %d", r.total, uint64(6)<<30)
	}
	if r.size != 0x80000000 {
		t.Fatalf("32-bit size = %#x (wrap expected in legacy field), got %#x", r.size, r.size)
	}
	if len(r.segs) != 3 || r.segs[2][0] != 30 || r.segs[2][1] != 0x80000000 {
		t.Fatalf("segments = %v", r.segs)
	}
}

// A self-referencing Rock Ridge CE continuation must be bounded by recursion
// depth (and the byte budget), not recurse tens of thousands of frames.
func TestISOCERecursionIsBounded(t *testing.T) {
	buf := make([]byte, 2048)
	copy(buf, "CE")
	buf[2] = 28 // SUSP entry length: 4 header bytes + 24 CE data bytes
	buf[3] = 1
	// data[0:4]=lba, data[4:8]=offset, data[8:12]=length -> point back at buf[0:28]
	buf[8] = 0
	buf[12] = 28
	budget := int64(1 << 20)
	name, isLink, ok := isoSystemUseName(buf, bytes.NewReader(buf), 1, &budget)
	if name != "" || isLink || ok {
		t.Fatalf("unexpected CE result: name=%q link=%v ok=%v", name, isLink, ok)
	}
	if consumed := int64(1<<20) - budget; consumed > 17*28 {
		t.Fatalf("CE recursion consumed %d bytes of budget, want bounded depth", consumed)
	}
}

func TestISOMSUnterminatedMultiExtent(t *testing.T) {
	// parseISODirRecord must reject a record whose identifier runs past the record.
	b := make([]byte, 40)
	b[0] = 34
	b[32] = 5
	if _, e := parseISODirRecord(b); e == nil || !strings.Contains(e.Error(), "identifier") {
		t.Fatalf("expected identifier error, got %v", e)
	}
}
