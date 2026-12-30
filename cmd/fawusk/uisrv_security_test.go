package main

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUIPreviewRejectsNameTraversal(t *testing.T) {
	s, ts := uiTestServer(t)
	dir := t.TempDir()
	secretName := "fawusk-ui-preview-secret-" + filepath.Base(dir) + ".txt"
	secretPath := filepath.Join(os.TempDir(), secretName)
	if err := os.WriteFile(secretPath, []byte("SECRET-PREVIEW-CONTENT"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(secretPath) })

	// A ZIP archive.
	var zb bytes.Buffer
	zw := zip.NewWriter(&zb)
	w, err := zw.Create("safe.txt")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte("archived payload"))
	_ = zw.Close()
	zipArc := filepath.Join(dir, "arc.zip")
	if err := os.WriteFile(zipArc, zb.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	// FAW 2 and FAW 3 archives.
	src := filepath.Join(dir, "src")
	if err := os.Mkdir(src, 0700); err != nil {
		t.Fatal(err)
	}
	safeFile := filepath.Join(src, "safe.txt")
	if err := os.WriteFile(safeFile, []byte("archived payload"), 0600); err != nil {
		t.Fatal(err)
	}
	faw2Arc := filepath.Join(dir, "arc2.faw")
	if err := pack(context.Background(), []string{safeFile}, faw2Arc, "faw2", 1, nil); err != nil {
		t.Fatal(err)
	}
	faw3Arc := filepath.Join(dir, "arc3.faw")
	if err := pack(context.Background(), []string{safeFile}, faw3Arc, "faw3", 1, nil); err != nil {
		t.Fatal(err)
	}
	// content dir is <os.TempDir()>/fawusk-view-*/content, so two levels up
	// resolve to os.TempDir(); a traversal name must never serve that file.
	name := "../../" + secretName
	for _, arc := range []string{zipArc, faw2Arc, faw3Arc} {
		code, body := uiCall(t, s, ts, "POST", "/api/preview", map[string]any{"path": arc, "name": name})
		if code == 200 || strings.Contains(string(body), "SECRET-PREVIEW-CONTENT") {
			t.Fatalf("%s: preview traversal was served: code=%d body=%q", filepath.Base(arc), code, body)
		}
		code, body = uiCall(t, s, ts, "POST", "/api/preview", map[string]any{"path": arc, "name": "safe.txt"})
		if code != 200 || string(body) != "archived payload" {
			t.Fatalf("%s: safe preview broken: code=%d body=%q", filepath.Base(arc), code, body)
		}
		// A missing selection must fail cleanly without leaking an internal temp path.
		code, body = uiCall(t, s, ts, "POST", "/api/preview", map[string]any{"path": arc, "name": "missing.txt"})
		if code == 200 || strings.Contains(string(body), "fawusk-view-") {
			t.Fatalf("%s: missing preview selection leaked/failed uncleanly: code=%d body=%q", filepath.Base(arc), code, body)
		}
	}
}
