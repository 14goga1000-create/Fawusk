package av

import (
	"bytes"
	"compress/zlib"
	"context"
	"testing"
	"time"
)

func TestV3LimitsAndCanceledParsers(t *testing.T) {
	var z bytes.Buffer
	zw := zlib.NewWriter(&z)
	_, _ = zw.Write(make([]byte, 8<<20))
	_ = zw.Close()
	var pdf bytes.Buffer
	pdf.WriteString("%PDF-1.7\n1 0 obj\n<< /Filter /FlateDecode /Length 999999 >>\nstream\n")
	pdf.Write(z.Bytes())
	pdf.WriteString("\nendstream\nendobj\n%%EOF\n")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	r, err := Scan(ctx, Input{Name: "bomb.pdf", Data: pdf.Bytes()}, Options{})
	cancel()
	if err != nil {
		t.Fatalf("pdf bomb scan error: %v", err)
	}
	if !r.Complete || r.ReportVersion != 2 || len(r.Files) != 1 || r.Files[0].Analysis == nil || r.Files[0].Analysis.PDF == nil {
		t.Fatalf("pdf bomb report malformed: %+v", r)
	}
	cctx, ccancel := context.WithCancel(context.Background())
	ccancel()
	run := &avRun{ctx: cctx, v2Analyses: make(map[string]*avFileAnalysis)}
	avAnalyzePEv2(run, "x.exe", v2TestPE(), &avFileAnalysis{})
	avAnalyzeELFv2(run, "x.elf", v2TestELF(), &avFileAnalysis{})
	avAnalyzePDFv2(run, "x.pdf", v2TestPDFObjStmXFA(), &avFileAnalysis{})
	avAnalyzeOfficeV2(run, "x.docm", v2TestDocmCFB(), ".docm", &avFileAnalysis{})
	if len(run.result.Findings) != 0 {
		t.Fatalf("canceled parsers added findings: %+v", run.result.Findings)
	}
}
