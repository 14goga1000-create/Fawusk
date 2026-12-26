package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUIPackRejectsInvalidFAW4Options(t *testing.T) {
	s, ts := uiTestServer(t)
	src := t.TempDir()
	if e := os.WriteFile(filepath.Join(src, "a.txt"), []byte("hello world"), 0o600); e != nil {
		t.Fatal(e)
	}
	out := filepath.Join(t.TempDir(), "out")
	cases := []map[string]any{
		{"paths": []string{src}, "format": "zip", "level": 6, "output": out + ".zip", "skip_scan": true, "password": "x"},
		{"paths": []string{src}, "format": "zip", "level": 6, "output": out + ".zip", "skip_scan": true, "recovery": 2},
		{"paths": []string{src}, "format": "zip", "level": 6, "output": out + ".zip", "skip_scan": true, "volume_mb": 10},
		{"paths": []string{src}, "format": "faw3", "level": 6, "output": out + ".faw", "skip_scan": true, "password": "x"},
		{"paths": []string{src}, "format": "faw4", "level": 6, "output": out + ".faw", "skip_scan": true, "recovery": 6},
		{"paths": []string{src}, "format": "faw4", "level": 6, "output": out + ".faw", "skip_scan": true, "recovery": -1},
		{"paths": []string{src}, "format": "faw4", "level": 6, "output": out + ".faw", "skip_scan": true, "volume_mb": -1},
		{"paths": []string{src}, "format": "faw4", "level": 6, "output": out + ".faw", "skip_scan": true, "volume_mb": 1 << 21},
		{"paths": []string{src}, "format": "faw4", "level": 6, "output": out + ".faw", "skip_scan": true, "password": strings.Repeat("p", 1025)},
	}
	for i, body := range cases {
		code, raw := uiCall(t, s, ts, "POST", "/api/pack", body)
		if code != 400 {
			t.Fatalf("case %d: status=%d body=%s", i, code, raw)
		}
	}
}

func TestUIServerEncryptedFAW4Flow(t *testing.T) {
	s, ts := uiTestServer(t)
	work := t.TempDir()
	src := filepath.Join(work, "src")
	if e := os.MkdirAll(filepath.Join(src, "sub"), 0o700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(src, "secret.txt"), []byte(strings.Repeat("top secret payload ", 4000)), 0o600); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(src, "sub", "b.bin"), bytes.Repeat([]byte{0x41, 0x42, 0x43, 0x00}, 100000), 0o600); e != nil {
		t.Fatal(e)
	}
	out := filepath.Join(work, "enc.faw")
	code, raw := uiCall(t, s, ts, "POST", "/api/pack", map[string]any{
		"paths": []string{src}, "format": "faw4-zstd", "level": 6, "output": out, "skip_scan": true,
		"password": "correct horse battery staple", "recovery": 2,
	})
	var packed map[string]any
	_ = json.Unmarshal(raw, &packed)
	if code != 200 || packed["ok"] != true {
		t.Fatalf("pack: status=%d body=%s", code, raw)
	}
	blob, e := os.ReadFile(out)
	if e != nil {
		t.Fatal(e)
	}
	if bytes.Contains(blob, []byte("secret.txt")) || bytes.Contains(blob, []byte("top secret payload")) {
		t.Fatal("encrypted archive leaks file name or contents")
	}
	// Listing without password must fail with a password code and no entries.
	code, raw = uiCall(t, s, ts, "POST", "/api/open", map[string]any{"path": out})
	var opened map[string]any
	_ = json.Unmarshal(raw, &opened)
	if code != 200 || opened["entries_code"] != "password_required" {
		t.Fatalf("open without password: status=%d body=%s", code, raw)
	}
	if ents, _ := opened["entries"].([]any); len(ents) != 0 {
		t.Fatalf("encrypted archive leaked %d entries without password", len(ents))
	}
	// Wrong password.
	code, raw = uiCall(t, s, ts, "POST", "/api/open", map[string]any{"path": out, "password": "wrong"})
	if code != 200 || !bytes.Contains(raw, []byte("wrong_password")) {
		t.Fatalf("open wrong password: status=%d body=%s", code, raw)
	}
	// Correct password lists files.
	code, raw = uiCall(t, s, ts, "POST", "/api/open", map[string]any{"path": out, "password": "correct horse battery staple"})
	if code != 200 || bytes.Contains(raw, []byte("password_required")) || !bytes.Contains(raw, []byte("secret.txt")) {
		t.Fatalf("open with password: status=%d body=%s", code, raw)
	}
	// Unpack without password is rejected with code.
	dest := filepath.Join(work, "dest")
	code, raw = uiCall(t, s, ts, "POST", "/api/unpack", map[string]any{"path": out, "dest": dest})
	if code != 200 || !bytes.Contains(raw, []byte("password_required")) {
		t.Fatalf("unpack without password: status=%d body=%s", code, raw)
	}
	if _, e := os.Stat(dest); e == nil {
		// A destination dir may be created empty, but no payload files may appear.
		if ents, _ := os.ReadDir(dest); len(ents) > 0 {
			t.Fatalf("unpack without password created %d entries", len(ents))
		}
	}
	// Wrong password cannot unpack.
	code, raw = uiCall(t, s, ts, "POST", "/api/unpack", map[string]any{"path": out, "dest": dest, "password": "wrong"})
	if code != 200 || !bytes.Contains(raw, []byte("wrong_password")) {
		t.Fatalf("unpack wrong password: status=%d body=%s", code, raw)
	}
	// Correct password extracts the files.
	code, raw = uiCall(t, s, ts, "POST", "/api/unpack", map[string]any{"path": out, "dest": dest, "password": "correct horse battery staple"})
	var unpacked map[string]any
	_ = json.Unmarshal(raw, &unpacked)
	if code != 200 || unpacked["ok"] != true {
		t.Fatalf("unpack with password: status=%d body=%s", code, raw)
	}
	var got []byte
	_ = filepath.Walk(dest, func(p string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() && info.Name() == "secret.txt" {
			got, _ = os.ReadFile(p)
		}
		return nil
	})
	if !bytes.Contains(got, []byte("top secret payload")) {
		t.Fatalf("extracted file missing or wrong")
	}
}
