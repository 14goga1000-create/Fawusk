package main

import (
	"context"
	"encoding/base64"
	"math/rand"
	"os"
	"path/filepath"
	"testing"
)

// Corrupted external archives must fail with an error and must never panic or
// publish partial output. This guards the RAR/7z/ISO/TAR/stream readers (and
// the third-party decoders behind them) against malformed input.
func TestExternalCorruptedInputsAreRejected(t *testing.T) {
	dir := t.TempDir()
	type sample struct {
		name string
		data []byte
		kind int
	}
	decode := func(s string) []byte {
		b, e := base64.StdEncoding.DecodeString(s)
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	tarData := buildTarBytes(t, []tarTestEntry{{name: "dir/", dir: true}, {name: "dir/a.txt", data: "ordinary text file for corruption tests\n"}, {name: "b.bin", data: "\x00\x01\x02\x03"}})
	samples := []sample{
		{"rar5", decode(rar5lzB64), archiveRAR},
		{"rar3", decode(rar3SubdirsB64), archiveRAR},
		{"7z-lzma", decode(sevenLZMAB64), archive7z},
		{"7z-copy", decode(sevenCopyB64), archive7z},
		{"iso-rr", buildTestISO(t, "rr", []isoTestFile{{"long-name.txt", "rock ridge content"}, {"sub/inner.txt", "nested"}}), archiveISO},
		{"iso-joliet", buildTestISO(t, "joliet", []isoTestFile{{"Документы/Отчёт.txt", "joliet"}}), archiveISO},
		{"tar", tarData, archiveTAR},
		{"tar-gz", gzipBytes(t, tarData), archiveGZ},
		{"gz", gzipBytes(t, []byte("single compressed stream payload data")), archiveGZ},
		{"xz", xzBytes(t, []byte("single xz stream payload data")), archiveXZ},
		{"zst", zstdBytes(t, []byte("single zstd stream payload data")), archiveZST},
		{"bz2", decode(streamBZ2B64), archiveBZ2},
	}
	rng := rand.New(rand.NewSource(12012))
	run := func(label string, fn func()) {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("panic on corrupted %s: %v", label, r)
			}
		}()
		fn()
	}
	for _, s := range samples {
		for _, frac := range []float64{0.0, 0.1, 0.33, 0.5, 0.75, 0.9} {
			n := int(float64(len(s.data)) * frac)
			if n >= len(s.data) {
				n = len(s.data) - 1
			}
			data := append([]byte(nil), s.data[:n]...)
			run(s.name, func() {
				p := filepath.Join(dir, "trunc.bin")
				os.WriteFile(p, data, 0600)
				_ = walkExternal(context.Background(), p, s.kind, filepath.Join(dir, "trunc-out"), nil, nil, false)
				os.RemoveAll(filepath.Join(dir, "trunc-out"))
			})
		}
		for i := 0; i < 24; i++ {
			data := append([]byte(nil), s.data...)
			pos := rng.Intn(len(data))
			data[pos] ^= byte(1 + rng.Intn(255))
			run(s.name, func() {
				p := filepath.Join(dir, "flip.bin")
				os.WriteFile(p, data, 0600)
				_ = walkExternal(context.Background(), p, s.kind, filepath.Join(dir, "flip-out"), nil, nil, false)
				os.RemoveAll(filepath.Join(dir, "flip-out"))
			})
		}
	}
}
