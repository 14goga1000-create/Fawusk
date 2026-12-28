package av

import (
	"context"
	"encoding/binary"
	"testing"
)

func TestBeta11CFBTruncatedStreamRejected(t *testing.T) {
	b := v2TestCFB("x")
	// End the VBA stream's FAT chain after its first sector.
	binary.LittleEndian.PutUint32(b[512+4*2:], 0xFFFFFFFE)
	c, ok := avV2CFBOpen(b)
	if !ok {
		t.Fatal("avV2CFBOpen failed")
	}
	var stream avV2CFBEntry
	found := false
	for _, e := range c.entries {
		if e.typ == 2 {
			stream, found = e, true
			break
		}
	}
	if !found {
		t.Fatal("stream entry not found")
	}
	if data, ok := c.readStream(stream); ok {
		t.Fatalf("readStream accepted truncated stream: len=%d size=%d", len(data), stream.size)
	}
}

func TestBeta11PDFStreamCRLineEnd(t *testing.T) {
	for _, eol := range []string{"\r", "\r\n", "\n"} {
		pdf := "%PDF-1.7\n1 0 obj\n<< >>\nstream" + eol + "hello" + eol + "endstream\nendobj\n%%EOF\n"
		an := &avFileAnalysis{}
		run := &avRun{ctx: context.Background(), v2Analyses: make(map[string]*avFileAnalysis)}
		avAnalyzePDFv2(run, "x.pdf", []byte(pdf), an)
		if an.PDF == nil || an.PDF.Streams != 1 {
			t.Fatalf("eol=%q: streams=%v, want 1", eol, an.PDF)
		}
	}
}
