//go:build unix

package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestUIBeta11SpecialFilesRejectedWithoutHanging(t *testing.T) {
	s, ts := uiTestServer(t)
	dir := t.TempDir()
	fifo := filepath.Join(dir, "pipe.faw")
	if e := syscall.Mkfifo(fifo, 0600); e != nil {
		t.Skipf("mkfifo unavailable: %v", e)
	}
	done := make(chan string, 1)
	go func() {
		for _, ep := range []struct {
			path string
			body map[string]any
		}{
			{"/api/open", map[string]any{"path": fifo}},
			{"/api/unpack", map[string]any{"path": fifo, "dest": filepath.Join(dir, "out")}},
			{"/api/preview", map[string]any{"path": fifo, "name": "notes.txt"}},
		} {
			raw, _ := json.Marshal(ep.body)
			req, e := http.NewRequest(http.MethodPost, ts.URL+ep.path, bytes.NewReader(raw))
			if e != nil {
				done <- e.Error()
				return
			}
			req.Header.Set("X-Fawusk-Token", s.token)
			req.Header.Set("Content-Type", "application/json")
			resp, e := http.DefaultClient.Do(req)
			if e != nil {
				done <- e.Error()
				return
			}
			b, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode != 400 {
				done <- ep.path + ": want 400, got " + resp.Status + " " + string(b)
				return
			}
		}
		done <- ""
	}()
	select {
	case msg := <-done:
		if msg != "" {
			t.Fatal(strings.TrimSpace(msg))
		}
	case <-time.After(5 * time.Second):
		t.Fatal("UI API blocked on a named pipe instead of rejecting a non-regular file")
	}
}
