//go:build faw4fixtures

package faw4

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// TestFAW4GenerateFixtures regenerates the v1 compatibility fixtures in
// internal/faw4/testdata. It is excluded from normal test builds; run only
// when intentionally creating fixtures for a new frozen format version:
//
//	FAW4_WRITE_FIXTURES=1 go test -tags faw4fixtures -run TestFAW4GenerateFixtures -v ./internal/faw4
func TestFAW4GenerateFixtures(t *testing.T) {
	if os.Getenv("FAW4_WRITE_FIXTURES") != "1" {
		t.Skip("set FAW4_WRITE_FIXTURES=1 to regenerate internal/faw4/testdata fixtures")
	}
	if e := os.MkdirAll(faw4CompatFixturesDir, 0755); e != nil {
		t.Fatal(e)
	}
	generate := func(name string, opts faw4Options, level int, files []faw4CompatFile) {
		t.Helper()
		root := t.TempDir()
		src := filepath.Join(root, "src")
		faw4CompatWriteSource(t, src, files)
		outDir := filepath.Join(root, "out")
		if e := os.MkdirAll(outDir, 0700); e != nil {
			t.Fatal(e)
		}
		out := filepath.Join(outDir, name)
		opts.NoSync = true
		ctx := withFAW4Options(context.Background(), opts)
		if e := packFAW4(ctx, []string{src}, out, level, nil); e != nil {
			t.Fatalf("%s: %v", name, e)
		}
		ents, e := os.ReadDir(outDir)
		if e != nil {
			t.Fatal(e)
		}
		var produced []string
		for _, en := range ents {
			if strings.HasPrefix(en.Name(), name) {
				produced = append(produced, en.Name())
			}
		}
		sort.Strings(produced)
		if len(produced) == 0 {
			t.Fatalf("%s: no output produced", name)
		}
		for _, fn := range produced {
			raw, e := os.ReadFile(filepath.Join(outDir, fn))
			if e != nil {
				t.Fatal(e)
			}
			dst := filepath.Join(faw4CompatFixturesDir, fn)
			if faw4CompatEncodedName(fn) {
				// Opaque fixtures (encrypted / split volumes) are stored base64.
				enc := base64.StdEncoding.EncodeToString(raw)
				var wrapped strings.Builder
				for len(enc) > 76 {
					wrapped.WriteString(enc[:76])
					wrapped.WriteString("\n")
					enc = enc[76:]
				}
				wrapped.WriteString(enc)
				wrapped.WriteString("\n")
				dst += ".b64"
				if e := os.Remove(filepath.Join(faw4CompatFixturesDir, fn)); e != nil && !os.IsNotExist(e) {
					t.Fatal(e)
				}
				if e := os.WriteFile(dst, []byte(wrapped.String()), 0644); e != nil {
					t.Fatal(e)
				}
			} else if e := os.WriteFile(dst, raw, 0644); e != nil {
				t.Fatal(e)
			}
			sum := sha256.Sum256(raw)
			fmt.Printf("FIXTURE %s %d %s\n", fn, len(raw), hex.EncodeToString(sum[:]))
		}
	}
	srcFiles := faw4CompatSourceFiles()
	emptyFiles := []faw4CompatFile{{name: "empty.txt", data: []byte{}}}
	generate("v1_plain_zstd.faw", faw4Options{Codec: "zstd"}, 3, srcFiles)
	generate("v1_plain_lzma2.faw", faw4Options{Codec: "lzma2"}, 3, srcFiles)
	generate("v1_plain_auto.faw", faw4Options{Codec: "auto"}, 5, srcFiles)
	generate("v1_plain_empty.faw", faw4Options{Codec: "zstd"}, 3, emptyFiles)
	generate("v1_enc_legacy_pbkdf2.faw", faw4Options{Codec: "zstd", Password: faw4CompatLegacyPassword, KDF: "legacy"}, 3, srcFiles)
	generate("v1_enc_pbkdf2.faw", faw4Options{Codec: "zstd", Password: faw4CompatPBKDF2Password, KDF: "pbkdf2"}, 3, srcFiles)
	generate("v1_enc_scrypt.faw", faw4Options{Codec: "zstd", Password: faw4CompatScryptPassword}, 3, srcFiles)
	generate("v1_recovery2.faw", faw4Options{Codec: "zstd", RecoveryPercent: 2}, 3, srcFiles)
	// Remove stale volume files before regenerating (both raw and base64).
	if old, _ := filepath.Glob(filepath.Join(faw4CompatFixturesDir, "v1_volumes.faw.*")); len(old) > 0 {
		for _, p := range old {
			os.Remove(p)
		}
	}
	generate("v1_volumes.faw", faw4Options{Codec: "zstd", VolumeSize: 768}, 3, srcFiles)
	// Metadata fixture is synthetic so mode bits and a symlink entry are
	// identical on every OS (no symlink privileges required at generation).
	meta := generateMetadataFixture(t)
	dst := filepath.Join(faw4CompatFixturesDir, "v1_metadata.faw")
	if e := os.WriteFile(dst, meta, 0644); e != nil {
		t.Fatal(e)
	}
	sum := sha256.Sum256(meta)
	fmt.Printf("FIXTURE v1_metadata.faw %d %s\n", len(meta), hex.EncodeToString(sum[:]))
}

func generateMetadataFixture(t *testing.T) []byte {
	t.Helper()
	hello := []byte("hello metadata\n")
	script := []byte("#!/bin/sh\necho hi\n")
	nested := []byte("nested\n")
	var payload []byte
	addFile := func(name string, data []byte, mode uint32) faw4Entry {
		payload = append(payload, data...)
		return faw4Entry{
			archiveEntry: archiveEntry{
				Name: name, Size: uint64(len(data)), SizeKnown: true,
				Modified: faw4CompatStamp, DateKnown: true, Mode: mode,
			},
			Hash: sha256.Sum256(data),
		}
	}
	helloEnt := addFile("hello.txt", hello, 0644)
	scriptEnt := addFile("mode.sh", script, 0751)
	nestedEnt := addFile("dir/nested.txt", nested, 0600)
	dirEnt := faw4Entry{archiveEntry: archiveEntry{Name: "dir", Directory: true, SizeKnown: false, Modified: faw4CompatStamp, DateKnown: true, Mode: 0710}}
	linkEnt := faw4Entry{archiveEntry: archiveEntry{Name: "link", SizeKnown: false, Modified: faw4CompatStamp, DateKnown: true, Mode: 0777, Symlink: true, Link: "hello.txt"}}
	entries := []faw4Entry{dirEnt, helloEnt, scriptEnt, nestedEnt, linkEnt}
	cat := faw4Catalogue{
		Total: uint64(len(payload)),
		Blocks: []faw4Block{{
			Stored: uint64(len(payload)), Raw: uint64(len(payload)),
			Codec: faw4CodecRaw, Hash: sha256.Sum256(payload),
		}},
		Entries: entries,
	}
	rawCat, e := encodeFAW4Catalogue(&cat)
	if e != nil {
		t.Fatal(e)
	}
	hdr := faw4Header{BlockSize: faw4BlockFast}
	hb := hdr.build()
	tr := faw4Trailer{
		CatalogueOffset: uint64(faw4HeaderSize + len(payload)),
		CatalogueStored: uint64(len(rawCat)),
		CatalogueCodec:  0,
	}
	tb := tr.build(hb, rawCat)
	out := make([]byte, 0, len(hb)+len(payload)+len(rawCat)+len(tb))
	out = append(out, hb...)
	out = append(out, payload...)
	out = append(out, rawCat...)
	out = append(out, tb...)
	return out
}
