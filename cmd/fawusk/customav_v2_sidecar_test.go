package main

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"
)

func v2DeflateZip(name string, data []byte) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	h := &zip.FileHeader{Name: name, Method: zip.Deflate}
	w, _ := zw.CreateHeader(h)
	_, _ = w.Write(data)
	_ = zw.Close()
	return buf.Bytes()
}
func TestV2SidecarMetadataAndScope(t *testing.T) {
	db := []byte(`{"version":2,"signatures":[
		{"id":"V2_NESTED_MARK","type":"contains","pattern":"V2NESTED_MARKER","classification":"malware","description":"v2 nested marker","severity":"high","confidence":"high","tags":["v2","custom"],"scope":"nested"},
		{"id":"V2_TOP_MARK","type":"contains","pattern":"V2TOPMARKER","classification":"malware","description":"v2 top marker","severity":"medium","confidence":"low","tags":["v2"],"scope":"top"}]}`)
	r1 := avScanBytes(t, "top.txt", []byte("hello V2TOPMARKER world"), db)
	if !hasFinding(r1, "KNOWN_SIGNATURE", "top.txt", "V2_TOP_MARK") || !r1.blocked() || r1.Stats == nil || r1.Stats.SignatureHits < 1 {
		t.Fatalf("top-level v2 signature missing: findings=%+v stats=%+v", r1.Findings, r1.Stats)
	}
	for _, f := range r1.Findings {
		if strings.HasPrefix(f.Detail, "V2_TOP_MARK:") {
			if f.Severity != "medium" || f.Confidence != "low" || len(f.Tags) != 1 || f.Tags[0] != "v2" {
				t.Fatalf("bad v2 finding metadata: %+v", f)
			}
		}
	}
	inner := append(bytes.Repeat([]byte("compressible filler line 0123456789\n"), 256), []byte("V2NESTED_MARKER and V2TOPMARKER")...)
	r2 := avScanBytes(t, "outer.zip", v2DeflateZip("inner.txt", inner), db)
	child := "outer.zip!/inner.txt"
	if !hasFinding(r2, "KNOWN_SIGNATURE", child, "V2_NESTED_MARK") || !r2.blocked() {
		t.Fatalf("nested v2 signature missing: %+v", r2.Findings)
	}
	if hasFinding(r2, "KNOWN_SIGNATURE", child, "V2_TOP_MARK") {
		t.Fatalf("scope=top signature fired inside nested member: %+v", r2.Findings)
	}
	for _, f := range r2.Findings {
		if strings.HasPrefix(f.Detail, "V2_TOP_MARK:") {
			t.Fatalf("scope=top signature fired anywhere on compressed outer: %+v", f)
		}
		if strings.HasPrefix(f.Detail, "V2_NESTED_MARK:") {
			if f.Path != child || f.Confidence != "high" || len(f.Tags) != 2 || f.Tags[1] != "custom" || f.Severity != "high" {
				t.Fatalf("bad nested v2 finding metadata: %+v", f)
			}
		}
	}
}
