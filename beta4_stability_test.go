package main

import (
	"archive/zip"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func TestUIHeavySemaphore(t *testing.T) {
	s := newUIServer()
	defer s.cancel()
	if !s.beginHeavy(httptest.NewRecorder()) {
		t.Fatal("first heavy operation should be accepted")
	}
	rec := httptest.NewRecorder()
	if s.beginHeavy(rec) {
		t.Fatal("second heavy operation should be rejected while first is active")
	}
	if rec.Code != http.StatusConflict {
		t.Fatalf("busy status = %d, want 409", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("busy response is not JSON: %v", err)
	}
	if body["code"] != "server_busy" {
		t.Fatalf("busy code = %v, want server_busy", body["code"])
	}
	s.endHeavy()
	rec = httptest.NewRecorder()
	if !s.beginHeavy(rec) {
		t.Fatal("heavy operation should be accepted after release")
	}
	s.endHeavy()
}

func makeOfficeTestZip(t *testing.T, rels int) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "doc.docx")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	write := func(name, data string) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	write("[Content_Types].xml", `<?xml version="1.0"?><Types><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/></Types>`)
	for i := 0; i < rels; i++ {
		write("word/_rels/r"+strconv.Itoa(i)+".xml.rels", `<?xml version="1.0"?><Relationships/>`)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestValidateOfficeRelsCapAndContext(t *testing.T) {
	ok := makeOfficeTestZip(t, 2)
	if err := validatePreviewContext(context.Background(), ok); err != nil {
		t.Fatalf("small docx rejected: %v", err)
	}
	tooMany := makeOfficeTestZip(t, maxOfficeRels+1)
	if err := validatePreviewContext(context.Background(), tooMany); err == nil {
		t.Fatal("docx with too many .rels entries should be rejected")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := validatePreviewContext(ctx, ok); err == nil {
		t.Fatal("canceled preview validation should fail")
	}
}
