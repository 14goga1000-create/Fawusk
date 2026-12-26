package av

import (
	"archive/zip"
	"bytes"
	"testing"
)

func TestV3OOXMLEntryLimit(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for i := 0; i < 600; i++ {
		if _, err := zw.Create("word/part" + string(rune('a'+i%26)) + ".xml"); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	r := avScanBytes(t, "many.docm", buf.Bytes(), nil)
	if r.Files[0].Analysis == nil || r.Files[0].Analysis.Office == nil || !avV2HasSignal(r.Files[0].Analysis.Office.Signals, "entry_limit") {
		t.Fatalf("entry_limit signal missing: %+v", r.Files[0].Analysis)
	}
	if !r.Complete || len(r.Files) != 1 {
		t.Fatalf("limited OOXML scan should still complete: %+v", r)
	}
}
