package av

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"slices"
	"testing"
)

type avTestChunkReader struct {
	data  []byte
	chunk int
	pos   int
}

func (r *avTestChunkReader) Read(p []byte) (int, error) {
	if r.pos >= len(r.data) {
		return 0, io.EOF
	}
	n := len(p)
	if n > r.chunk {
		n = r.chunk
	}
	if r.pos+n > len(r.data) {
		n = len(r.data) - r.pos
	}
	copy(p, r.data[r.pos:r.pos+n])
	r.pos += n
	return n, nil
}

func avTestDocxClean(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	w, err := zw.Create("[Content_Types].xml")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte(`<?xml version="1.0"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="xml" ContentType="application/xml"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`))
	w, err = zw.Create("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte(`<?xml version="1.0"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>clean ordinary document text</w:t></w:r></w:p></w:body></w:document>`))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func avTestDocmDDE(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	w, err := zw.Create("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte(`<w:document><w:body><w:p><w:r><w:instrText>DDEAUTO c:\\windows\\system32\\cmd.exe "/k calc"</w:instrText></w:r></w:p></w:body></w:document>`))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func avTestOverlapPE() []byte {
	pe := v2TestPE()
	binary.LittleEndian.PutUint16(pe[0x46:], 2)
	copy(pe[0x170:0x198], pe[0x148:0x170])
	return pe
}

func avTestSuspiciousLNK() []byte {
	lnk := make([]byte, 0x4c)
	copy(lnk[4:20], avLNKCLSID[:])
	return append(lnk, []byte("C:\\Windows\\System32\\powershell.exe -enc AAAA")...)
}

func TestV3StreamingParityAndCancel(t *testing.T) {
	fixtures := []struct {
		name string
		data []byte
		rule string
	}{
		{"overlap.exe", avTestOverlapPE(), "PE_OVERLAPPING_SECTIONS"},
		{"nosect.elf", v2TestELF(), "ELF_NO_SECTION_HEADERS"},
		{"clean.pdf", []byte("%PDF-1.7\n1 0 obj << /OpenAction 2 0 R /JavaScript true >> endobj\n%%EOF\n"), "PDF_ACTIVE_CONTENT"},
		{"dde.docm", avTestDocmDDE(t), "OFFICE_DDE_EXECUTION"},
		{"cmd.lnk", avTestSuspiciousLNK(), "LNK_SUSPICIOUS_COMMAND"},
	}
	for _, fx := range fixtures {
		base := avScanBytes(t, fx.name, fx.data, nil)
		if fx.rule != "" && !hasFinding(base, fx.rule, fx.name, "") && !avHasRule(base, fx.rule) {
			t.Fatalf("%s: baseline missing rule %s (state=%s findings=%+v)", fx.name, fx.rule, base.State, base.Findings)
		}
		for _, chunk := range []int{1, 7, 64, 4096} {
			eng := NewEngine(Options{})
			rep, err := eng.ScanReader(context.Background(), InputReader{
				Name:   fx.name,
				Reader: &avTestChunkReader{data: fx.data, chunk: chunk},
				Size:   int64(len(fx.data)),
			})
			if err != nil {
				t.Fatalf("%s chunk %d: %v", fx.name, chunk, err)
			}
			if rep.ReportVersion != 2 || !rep.Complete || rep.State != base.State || len(rep.Findings) != len(base.Findings) || len(rep.Files) != 1 {
				t.Fatalf("%s chunk %d: stream mismatch state=%s/%s findings=%d/%d complete=%v", fx.name, chunk, rep.State, base.State, len(rep.Findings), len(base.Findings), rep.Complete)
			}
			if rep.Files[0].SHA256 != base.Files[0].SHA256 || rep.Files[0].State != base.Files[0].State || rep.Files[0].Complete != base.Files[0].Complete || rep.Files[0].Verdict != base.Files[0].Verdict {
				t.Fatalf("%s chunk %d: file metadata mismatch: %+v vs %+v", fx.name, chunk, rep.Files[0], base.Files[0])
			}
			for i := range base.Findings {
				a, b := base.Findings[i], rep.Findings[i]
				if a.Rule != b.Rule || a.Severity != b.Severity || a.Path != b.Path || a.Points != b.Points || a.Category != b.Category || !slices.Equal(a.Tags, b.Tags) {
					t.Fatalf("%s chunk %d: finding %d mismatch: %+v vs %+v", fx.name, chunk, i, b, a)
				}
			}
			va, vb := base.Files[0].Analysis, rep.Files[0].Analysis
			if (va == nil) != (vb == nil) {
				t.Fatalf("%s chunk %d: analysis presence mismatch", fx.name, chunk)
			}
			if va != nil && va.V3 != nil && vb.V3 != nil && !slices.Equal(va.V3.Indicators, vb.V3.Indicators) {
				t.Fatalf("%s chunk %d: indicators mismatch: %v vs %v", fx.name, chunk, vb.V3.Indicators, va.V3.Indicators)
			}
		}
		// Canceled context must abort streaming without a report.
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := NewEngine(Options{}).ScanReader(ctx, InputReader{Name: fx.name, Reader: &avTestChunkReader{data: fx.data, chunk: 8}, Size: int64(len(fx.data))}); err == nil {
			t.Fatalf("%s: canceled stream scan returned nil error", fx.name)
		}
	}
}

func avHasRule(r Report, rule string) bool {
	for _, f := range r.Findings {
		if f.Rule == rule {
			return true
		}
	}
	return false
}

func TestV3CleanDocumentsNoFalsePositives(t *testing.T) {
	clean := []struct {
		name string
		data []byte
	}{
		{"notes.txt", bytes.Repeat([]byte("ordinary documentation line 0123456789\n"), 64)},
		{"report.pdf", []byte("%PDF-1.7\n1 0 obj << /Type /Catalog /Pages 2 0 R >> endobj\n2 0 obj << /Type /Pages /Kids [] /Count 0 >> endobj\ntrailer << /Root 1 0 R >>\n%%EOF\n")},
		{"letter.docx", avTestDocxClean(t)},
	}
	for _, c := range clean {
		r := avScanBytes(t, c.name, c.data, nil)
		if r.State != "clear" || r.MalwareSignal != 0 || r.ReviewSignal != 0 || r.TestSignal != 0 || len(r.Findings) != 0 {
			t.Fatalf("%s: expected clear, got state=%s findings=%+v", c.name, r.State, r.Findings)
		}
		if len(r.Files) != 1 || r.Files[0].Analysis == nil {
			t.Fatalf("%s: missing analysis", c.name)
		}
		if v3 := r.Files[0].Analysis.V3; v3 != nil && len(v3.Indicators) != 0 {
			t.Fatalf("%s: unexpected v3 indicators %v", c.name, v3.Indicators)
		}
	}
}
