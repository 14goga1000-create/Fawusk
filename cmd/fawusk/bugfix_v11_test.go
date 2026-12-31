package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

type closeCountingReadCloser struct {
	io.ReadCloser
	closes *int
}

func (c *closeCountingReadCloser) Close() error {
	*c.closes = *c.closes + 1
	return c.ReadCloser.Close()
}

func TestValidateOfficeClosesXMLReaderOnLimit(t *testing.T) {
	p := makeOfficeTestZip(t, 1)
	entries, closeFn, err := officeZipEntries(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	defer closeFn()
	opens, closes := 0, 0
	const oversized = (1 << 20) + 1
	for i := range entries {
		e := &entries[i]
		orig := e.open
		if e.name == "word/_rels/r0.xml.rels" {
			e.open = func() (io.ReadCloser, error) {
				opens++
				r := io.NopCloser(bytes.NewReader(bytes.Repeat([]byte(" "), oversized)))
				return &closeCountingReadCloser{ReadCloser: r, closes: &closes}, nil
			}
			continue
		}
		e.open = func() (io.ReadCloser, error) {
			r, err := orig()
			if err != nil {
				return nil, err
			}
			opens++
			return &closeCountingReadCloser{ReadCloser: r, closes: &closes}, nil
		}
	}
	if err := validateOfficeEntries(context.Background(), entries); err == nil {
		t.Fatal("oversized Office XML was accepted")
	}
	if opens == 0 || closes != opens {
		t.Fatalf("XML readers leaked: opened=%d closed=%d", opens, closes)
	}
}

func TestInspectDirectoryZIP64Bounds(t *testing.T) {
	for _, size := range []int{22, 30, 55, 56} {
		t.Run(strconv.Itoa(size), func(t *testing.T) {
			b := make([]byte, size)
			end := size - 22
			binary.LittleEndian.PutUint32(b[end:], 0x06054b50)
			binary.LittleEndian.PutUint16(b[end+8:], 0xffff)
			binary.LittleEndian.PutUint16(b[end+10:], 0xffff)
			binary.LittleEndian.PutUint32(b[end+12:], 0xffffffff)
			binary.LittleEndian.PutUint32(b[end+16:], 0xffffffff)
			if loc := end - 20; loc >= 0 {
				binary.LittleEndian.PutUint32(b[loc:], 0x07064b50)
				binary.LittleEndian.PutUint64(b[loc+8:], uint64(size)+4096)
				binary.LittleEndian.PutUint32(b[loc+16:], 1)
			}
			err := inspectDirectory(bytes.NewReader(b), int64(size))
			if err == nil {
				t.Fatal("out-of-range ZIP64 locator accepted")
			}
			if size >= 55 && err.Error() != tr("Неверный адрес ZIP64") {
				t.Fatalf("error = %q, want ZIP64 bounds error", err)
			}
		})
	}
}

func TestUIPreviewLimitAndContentLength(t *testing.T) {
	s, ts := uiTestServer(t)
	root := t.TempDir()
	src := filepath.Join(root, "src")
	if e := os.MkdirAll(src, 0700); e != nil {
		t.Fatal(e)
	}
	small := []byte(strings.Repeat("a", 100) + "\n")
	large := []byte(strings.Repeat("b", 300) + "\n")
	if e := os.WriteFile(filepath.Join(src, "small.txt"), small, 0600); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(src, "large.txt"), large, 0600); e != nil {
		t.Fatal(e)
	}
	zipPath := filepath.Join(root, "preview.zip")
	code, body := uiCall(t, s, ts, "POST", "/api/pack", map[string]any{"paths": []string{src}, "format": "zip", "level": 1, "output": zipPath, "skip_scan": true})
	if code != 200 || !strings.Contains(string(body), `"ok":true`) {
		t.Fatalf("pack zip: %d %s", code, body)
	}
	oldLimit := previewResponseLimit
	previewResponseLimit = int64(len(small))
	defer func() { previewResponseLimit = oldLimit }()

	preview := func(name string) (*http.Response, []byte, error) {
		payload, e := json.Marshal(map[string]any{"path": zipPath, "name": "src/" + name})
		if e != nil {
			return nil, nil, e
		}
		req, e := http.NewRequest("POST", ts.URL+"/api/preview", bytes.NewReader(payload))
		if e != nil {
			return nil, nil, e
		}
		req.Header.Set("X-Fawusk-Token", s.token)
		req.Header.Set("Content-Type", "application/json")
		resp, e := http.DefaultClient.Do(req)
		if e != nil {
			return nil, nil, e
		}
		defer resp.Body.Close()
		b, re := io.ReadAll(resp.Body)
		return resp, b, re
	}

	resp, got, err := preview("small.txt")
	if err != nil {
		t.Fatalf("preview at limit protocol error: %v", err)
	}
	if resp.StatusCode != 200 || !bytes.Equal(got, small) {
		t.Fatalf("preview at limit: code=%d body=%q", resp.StatusCode, got)
	}
	if resp.ContentLength != int64(len(small)) || resp.Header.Get("Content-Length") != strconv.Itoa(len(small)) {
		t.Fatalf("preview at limit Content-Length: parsed=%d header=%q want=%d", resp.ContentLength, resp.Header.Get("Content-Length"), len(small))
	}

	resp, got, err = preview("large.txt")
	if err != nil {
		t.Fatalf("preview over limit protocol error: %v", err)
	}
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("preview over limit: code=%d body=%q", resp.StatusCode, got)
	}
	var parsed map[string]any
	if e := json.Unmarshal(got, &parsed); e != nil || parsed["ok"] != false || parsed["error"] != tr("Просмотр ограничен 1 ГиБ") {
		t.Fatalf("preview over limit JSON: err=%v body=%s", e, got)
	}
	if resp.ContentLength >= 0 && resp.ContentLength != int64(len(got)) {
		t.Fatalf("preview over limit Content-Length: parsed=%d body=%d", resp.ContentLength, len(got))
	}
}
