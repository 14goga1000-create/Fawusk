package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/binary"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
	"github.com/ulikunitz/xz"
)

func extFixture(t *testing.T, dir, name, b64 string) string {
	t.Helper()
	b, e := base64.StdEncoding.DecodeString(b64)
	if e != nil {
		t.Fatal(e)
	}
	p := filepath.Join(dir, name)
	if e = os.WriteFile(p, b, 0600); e != nil {
		t.Fatal(e)
	}
	return p
}

func entryMap(entries []archiveEntry) map[string]archiveEntry {
	m := map[string]archiveEntry{}
	for _, a := range entries {
		m[a.Name] = a
	}
	return m
}

type tarTestEntry struct {
	name string
	data string
	dir  bool
	link byte
}

func buildTarBytes(t *testing.T, entries []tarTestEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	mod := time.Unix(1766000000, 0).UTC()
	for _, e := range entries {
		h := &tar.Header{Name: e.name, ModTime: mod, Mode: 0644}
		if e.dir {
			h.Typeflag = tar.TypeDir
			h.Mode = 0755
		} else if e.link != 0 {
			h.Typeflag = e.link
			h.Linkname = "target"
		} else {
			h.Typeflag = tar.TypeReg
			h.Size = int64(len(e.data))
			if err := tw.WriteHeader(h); err != nil {
				t.Fatal(err)
			}
			if _, err := tw.Write([]byte(e.data)); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func gzipBytes(t *testing.T, b []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	if _, e := w.Write(b); e != nil {
		t.Fatal(e)
	}
	if e := w.Close(); e != nil {
		t.Fatal(e)
	}
	return buf.Bytes()
}

func xzBytes(t *testing.T, b []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	w, e := xz.NewWriter(&buf)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = w.Write(b); e != nil {
		t.Fatal(e)
	}
	if e = w.Close(); e != nil {
		t.Fatal(e)
	}
	return buf.Bytes()
}

func zstdBytes(t *testing.T, b []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	w, e := zstd.NewWriter(&buf, zstd.WithEncoderConcurrency(1))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = w.Write(b); e != nil {
		t.Fatal(e)
	}
	if e = w.Close(); e != nil {
		t.Fatal(e)
	}
	return buf.Bytes()
}

func TestExternalTARAndStreams(t *testing.T) {
	dir := t.TempDir()
	tarData := buildTarBytes(t, []tarTestEntry{
		{name: "docs/", dir: true},
		{name: "docs/notes.txt", data: "ordinary tar note\n"},
		{name: "docs/папка/файл.txt", data: "кириллица"},
		{name: "data.bin", data: "\x00\x01\x02binary"},
	})
	cases := []struct {
		file    string
		bytes   []byte
		kind    int
		format  string
		entries []string
		check   map[string]string
	}{
		{"sample.tar", tarData, archiveTAR, "tar", []string{"docs", "docs/notes.txt", "docs/папка/файл.txt", "data.bin"}, map[string]string{"docs/notes.txt": "ordinary tar note\n", "docs/папка/файл.txt": "кириллица", "data.bin": "\x00\x01\x02binary"}},
		{"sample.tar.gz", gzipBytes(t, tarData), archiveGZ, "gzip", []string{"docs", "docs/notes.txt", "docs/папка/файл.txt", "data.bin"}, map[string]string{"docs/notes.txt": "ordinary tar note\n", "docs/папка/файл.txt": "кириллица", "data.bin": "\x00\x01\x02binary"}},
		{"sample.tar.xz", xzBytes(t, tarData), archiveXZ, "xz", []string{"docs", "docs/notes.txt", "docs/папка/файл.txt", "data.bin"}, map[string]string{"docs/notes.txt": "ordinary tar note\n", "data.bin": "\x00\x01\x02binary"}},
		{"sample.tar.zst", zstdBytes(t, tarData), archiveZST, "zstd", []string{"docs", "docs/notes.txt", "docs/папка/файл.txt", "data.bin"}, map[string]string{"docs/notes.txt": "ordinary tar note\n", "data.bin": "\x00\x01\x02binary"}},
	}
	for _, tc := range cases {
		t.Run(tc.file, func(t *testing.T) {
			p := filepath.Join(dir, tc.file)
			if e := os.WriteFile(p, tc.bytes, 0600); e != nil {
				t.Fatal(e)
			}
			kind, e := archiveVersion(p)
			if e != nil || kind != tc.kind {
				t.Fatalf("kind=%d err=%v want %d", kind, e, tc.kind)
			}
			if got := archiveFormatName(p); got != tc.format {
				t.Fatalf("format=%q want %q", got, tc.format)
			}
			entries, e := scanArchive(context.Background(), p, nil)
			if e != nil {
				t.Fatal(e)
			}
			m := entryMap(entries)
			for _, name := range tc.entries {
				if _, ok := m[name]; !ok {
					t.Fatalf("missing entry %q in %v", name, entries)
				}
			}
			// CustomAV scan must be permitted for ordinary content.
			r := scanSecurity(context.Background(), p, nil)
			if !r.permitted() || r.ContainerFormat != tc.format || r.Verdict == "" {
				t.Fatalf("scan: %+v", r)
			}
			dest := filepath.Join(dir, tc.file+"-out")
			r, e = secureUnpack(context.Background(), p, dest, nil)
			if e != nil || !r.permitted() {
				t.Fatalf("unpack: %v %+v", e, r)
			}
			for name, want := range tc.check {
				got, e := os.ReadFile(filepath.Join(dest, filepath.FromSlash(name)))
				if e != nil || string(got) != want {
					t.Fatalf("%s: got %q err=%v want %q", name, got, e, want)
				}
			}
		})
	}

	// Single-stream compressors: one entry named after the file minus suffix.
	plain := []byte("Fawusk single stream payload\n")
	streams := []struct {
		file   string
		bytes  []byte
		kind   int
		format string
		entry  string
	}{
		{"notes.txt.gz", gzipBytes(t, plain), archiveGZ, "gzip", "notes.txt"},
		{"notes.txt.bz2", mustB64(t, streamBZ2B64), archiveBZ2, "bzip2", "notes.txt"},
		{"notes.txt.xz", xzBytes(t, plain), archiveXZ, "xz", "notes.txt"},
		{"notes.txt.zst", zstdBytes(t, plain), archiveZST, "zstd", "notes.txt"},
	}
	for _, tc := range streams {
		t.Run(tc.file, func(t *testing.T) {
			p := filepath.Join(dir, tc.file)
			if e := os.WriteFile(p, tc.bytes, 0600); e != nil {
				t.Fatal(e)
			}
			if kind, _ := archiveVersion(p); kind != tc.kind {
				t.Fatalf("kind %d want %d", kind, tc.kind)
			}
			entries, e := scanArchive(context.Background(), p, nil)
			if e != nil || len(entries) != 1 || entries[0].Name != tc.entry {
				t.Fatalf("entries %v err %v", entries, e)
			}
			dest := filepath.Join(dir, tc.file+"-out")
			r, e := secureUnpack(context.Background(), p, dest, nil)
			if e != nil || !r.permitted() {
				t.Fatalf("unpack %v %+v", e, r)
			}
			got, e := os.ReadFile(filepath.Join(dest, tc.entry))
			if e != nil {
				t.Fatal(e)
			}
			if tc.kind == archiveGZ || tc.kind == archiveXZ || tc.kind == archiveZST {
				if !bytes.Equal(got, plain) {
					t.Fatalf("content mismatch: %q", got)
				}
			} else if !bytes.HasPrefix(got, []byte("Fawusk bzip2 stream test")) {
				t.Fatalf("bz2 content: %q", got)
			}
		})
	}

	// TAR symlink must be rejected, and traversal names rejected.
	sym := buildTarBytes(t, []tarTestEntry{{name: "link", link: tar.TypeSymlink}})
	sp := filepath.Join(dir, "link.tar")
	os.WriteFile(sp, sym, 0600)
	if _, e := scanArchive(context.Background(), sp, nil); e == nil {
		t.Fatal("tar symlink accepted")
	}
	for _, bad := range []string{"../evil.txt", "/abs.txt", "a/../../b", `..\win.txt`} {
		if _, e := externalName(bad); e == nil {
			t.Fatalf("unsafe name accepted: %q", bad)
		}
	}
	if n, e := externalName("./docs//./note.txt"); e != nil || n != "docs/note.txt" {
		t.Fatalf("normalize: %q %v", n, e)
	}
}

func mustB64(t *testing.T, s string) []byte {
	t.Helper()
	b, e := base64.StdEncoding.DecodeString(s)
	if e != nil {
		t.Fatal(e)
	}
	return b
}

func TestExternalCustomAVBlocksThreatInTarAndGz(t *testing.T) {
	dir := t.TempDir()
	eicar := avEICAR(t)
	tarData := buildTarBytes(t, []tarTestEntry{{name: "notes.txt", data: "clean"}, {name: "eicar.com", data: string(eicar)}})
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"bad.tar", tarData},
		{"bad.tar.gz", gzipBytes(t, tarData)},
		{"eicar.com.gz", gzipBytes(t, eicar)},
	} {
		p := filepath.Join(dir, tc.name)
		os.WriteFile(p, tc.data, 0600)
		r := scanSecurity(context.Background(), p, nil)
		if !r.blocked() || r.permitted() {
			t.Fatalf("%s not blocked: verdict=%s score=%d", tc.name, r.Verdict, r.Score)
		}
		dest := filepath.Join(dir, tc.name+"-out")
		if _, e := secureUnpack(context.Background(), p, dest, nil); e == nil {
			t.Fatalf("%s unpack not blocked", tc.name)
		}
		if _, e := os.Stat(dest); !os.IsNotExist(e) {
			t.Fatalf("%s destination published", tc.name)
		}
	}
}

func TestExternalRAR(t *testing.T) {
	dir := t.TempDir()
	// RAR5 compressed archive with known files.
	p := extFixture(t, dir, "rar5_lz.rar", rar5lzB64)
	entries, e := scanArchive(context.Background(), p, nil)
	if e != nil {
		t.Fatal(e)
	}
	m := entryMap(entries)
	notes := m["notes.txt"]
	if notes.Size != 57 || notes.Directory || !notes.SizeKnown || !notes.DateKnown {
		t.Fatalf("notes metadata: %+v", notes)
	}
	if d := m["docs"]; !d.Directory {
		t.Fatalf("docs dir missing: %+v", entries)
	}
	if _, ok := m["docs/Readme.txt"]; !ok {
		t.Fatalf("docs/Readme.txt missing: %+v", entries)
	}
	r := scanSecurity(context.Background(), p, nil)
	if !r.permitted() || r.ContainerFormat != "rar" || !r.Complete {
		t.Fatalf("scan: verdict=%s format=%s complete=%v score=%d", r.Verdict, r.ContainerFormat, r.Complete, r.Score)
	}
	dest := filepath.Join(dir, "rar5_lz-out")
	r, e = secureUnpack(context.Background(), p, dest, nil)
	if e != nil || !r.permitted() {
		t.Fatalf("unpack: %v %+v", e, r)
	}
	if got, _ := os.ReadFile(filepath.Join(dest, "notes.txt")); string(got) != "Fawusk native RAR reader test.\nSecond line of plain text." {
		t.Fatalf("notes content: %q", got)
	}
	if got, _ := os.ReadFile(filepath.Join(dest, "docs", "Readme.txt")); string(got) != "Subfolder entry: alpha 0.10 archive reader." {
		t.Fatalf("readme content: %q", got)
	}
	b, _ := os.ReadFile(filepath.Join(dest, "data.bin"))
	if len(b) != 256 || b[0] != 0 || b[255] != 255%64 {
		t.Fatalf("data.bin mismatch: len=%d", len(b))
	}

	// Solid RAR5 (entries share one solid stream).
	sp := extFixture(t, dir, "rar5_solid.rar", rar5SolidB64)
	sdest := filepath.Join(dir, "rar5_solid-out")
	if r, e = secureUnpack(context.Background(), sp, sdest, nil); e != nil || !r.permitted() {
		t.Fatalf("solid unpack: %v %+v", e, r)
	}
	if got, _ := os.ReadFile(filepath.Join(sdest, "notes.txt")); len(got) != 57 {
		t.Fatalf("solid notes: %q", got)
	}
	if b, _ := os.ReadFile(filepath.Join(sdest, "data.bin")); len(b) != 256 {
		t.Fatalf("solid data.bin len=%d", len(b))
	}

	// RAR3 (RAR 4.x format) with subdirectories, spaces and Unicode names.
	r3 := extFixture(t, dir, "rar3-subdirs.rar", rar3SubdirsB64)
	r3dest := filepath.Join(dir, "rar3-out")
	if r, e = secureUnpack(context.Background(), r3, r3dest, nil); e != nil || !r.permitted() {
		t.Fatalf("rar3 unpack: %v %+v", e, r)
	}
	for name, want := range map[string]string{
		"sub/dir1/file1.txt":         "file1\n",
		"sub/with space/long fn.txt": "long fn\n",
		"sub/üȵĩöḋè/file.txt":        "file\n",
	} {
		got, e := os.ReadFile(filepath.Join(r3dest, filepath.FromSlash(name)))
		if e != nil || string(got) != want {
			t.Fatalf("rar3 %s: %q %v", name, got, e)
		}
	}

	// Symlinks (RAR5 link flag and RAR3 Unix mode) are rejected.
	for _, tc := range []struct{ name, b64 string }{
		{"evil-link.rar", rar5EvilLinkB64},
		{"unix-link.rar", rar5SymlinkB64},
		{"rar3-link.rar", rar3SymlinkB64},
	} {
		lp := extFixture(t, dir, tc.name, tc.b64)
		if _, e := scanArchive(context.Background(), lp, nil); e == nil {
			t.Fatalf("%s: symlink archive listed without error", tc.name)
		}
	}
	// RAR3 symlink Unix attributes must not be extracted as regular data either.
	r3link := filepath.Join(dir, "rar3-link.rar")
	if r := scanSecurity(context.Background(), r3link, nil); r.permitted() {
		t.Fatalf("rar3 symlink archive permitted: %+v", r)
	}

	// Encrypted RAR (data and headers) is not supported and fails honestly.
	for _, tc := range []struct{ name, b64 string }{
		{"data-enc.rar", rar5EncB64},
		{"header-enc.rar", rar5HEncB64},
	} {
		ep := extFixture(t, dir, tc.name, tc.b64)
		if _, e := scanArchive(context.Background(), ep, nil); e == nil || !strings.Contains(e.Error(), "парол") {
			t.Fatalf("%s: expected password error, got %v", tc.name, e)
		}
		if r := scanSecurity(context.Background(), ep, nil); r.permitted() || r.Complete {
			t.Fatalf("%s scan must be incomplete/blocked: %+v", tc.name, r)
		}
	}

	// Multi-volume RAR5: both volumes present -> readable; second volume alone -> error.
	extFixture(t, dir, "multi.part01.rar", rarMulti1B64)
	extFixture(t, dir, "multi.part02.rar", rarMulti2B64)
	mp := filepath.Join(dir, "multi.part01.rar")
	mentries, e := scanArchive(context.Background(), mp, nil)
	if e != nil || len(mentries) != 1 || mentries[0].Name != "test.txt" || mentries[0].Size != 8895 {
		t.Fatalf("multi-volume list: %v %v", mentries, e)
	}
	mdest := filepath.Join(dir, "multi-out")
	if r, e = secureUnpack(context.Background(), mp, mdest, nil); e != nil || !r.permitted() {
		t.Fatalf("multi-volume unpack: %v %+v", e, r)
	}
	if got, _ := os.ReadFile(filepath.Join(mdest, "test.txt")); len(got) != 8895 {
		t.Fatalf("multi-volume content len=%d", len(got))
	}
	if _, e := scanArchive(context.Background(), filepath.Join(dir, "multi.part02.rar"), nil); e == nil {
		t.Fatal("second volume alone must fail")
	}
}

func TestExternal7z(t *testing.T) {
	dir := t.TempDir()
	// Copy coder: one 21-byte file and one empty file.
	p := extFixture(t, dir, "copy.7z", sevenCopyB64)
	entries, e := scanArchive(context.Background(), p, nil)
	if e != nil || len(entries) != 2 {
		t.Fatalf("entries %v err %v", entries, e)
	}
	m := entryMap(entries)
	if m["large"].Size != 21 || !m["large"].SizeKnown || m["empty"].Size != 0 {
		t.Fatalf("metadata: %+v", entries)
	}
	r := scanSecurity(context.Background(), p, nil)
	if !r.permitted() || r.ContainerFormat != "7z" || !r.Complete {
		t.Fatalf("scan: verdict=%s format=%s complete=%v", r.Verdict, r.ContainerFormat, r.Complete)
	}
	dest := filepath.Join(dir, "copy-out")
	if r, e = secureUnpack(context.Background(), p, dest, nil); e != nil || !r.permitted() {
		t.Fatalf("unpack: %v %+v", e, r)
	}
	if got, _ := os.ReadFile(filepath.Join(dest, "large")); len(got) != 21 {
		t.Fatalf("large len=%d", len(got))
	}
	if got, _ := os.ReadFile(filepath.Join(dest, "empty")); len(got) != 0 {
		t.Fatalf("empty len=%d", len(got))
	}

	// Issue 87: regular + two empty files.
	p87 := extFixture(t, dir, "issue87.7z", sevenIssue87B64)
	entries, e = scanArchive(context.Background(), p87, nil)
	if e != nil || len(entries) != 3 || entryMap(entries)["something.txt"].Size != 4 {
		t.Fatalf("issue87: %v %v", entries, e)
	}

	// Empty archive with directories only.
	pe := extFixture(t, dir, "empty.7z", sevenEmptyB64)
	entries, e = scanArchive(context.Background(), pe, nil)
	if e != nil || len(entries) != 10 {
		t.Fatalf("empty.7z: %d %v", len(entries), e)
	}
	dirs := 0
	for _, a := range entries {
		if a.Directory {
			dirs++
		}
	}
	if dirs != 5 {
		t.Fatalf("empty.7z dirs=%d", dirs)
	}

	// LZMA compressed archive and BCJ (branch filter) archive.
	lp := extFixture(t, dir, "lzma.7z", sevenLZMAB64)
	entries, e = scanArchive(context.Background(), lp, nil)
	if e != nil || len(entries) != 10 {
		t.Fatalf("lzma.7z list: %d %v", len(entries), e)
	}
	ldest := filepath.Join(dir, "lzma.7z-out")
	if r, e = secureUnpack(context.Background(), lp, ldest, nil); e != nil || !r.permitted() {
		t.Fatalf("lzma.7z unpack: %v %+v", e, r)
	}
	for _, a := range entries {
		st, e := os.Stat(filepath.Join(ldest, a.Name))
		if e != nil || uint64(st.Size()) != a.Size {
			t.Fatalf("lzma.7z/%s size mismatch: %v", a.Name, e)
		}
	}
	bp := extFixture(t, dir, "bcj.7z", sevenBCJB64)
	entries, e = scanArchive(context.Background(), bp, nil)
	if e != nil || len(entries) != 1 || entries[0].Name != "bcj" || entries[0].Size != 8549 {
		t.Fatalf("bcj.7z list: %v %v", entries, e)
	}
	bdest := filepath.Join(dir, "bcj.7z-out")
	if r, e = secureUnpack(context.Background(), bp, bdest, nil); e != nil || !r.permitted() {
		t.Fatalf("bcj.7z unpack: %v %+v", e, r)
	}
	if st, e := os.Stat(filepath.Join(bdest, "bcj")); e != nil || st.Size() != 8549 {
		t.Fatalf("bcj.7z/bcj: %v", e)
	}
	// Truncated/corrupt 7z is an honest read error, never a green archive.
	full := mustB64(t, sevenLZMAB64)
	bad := filepath.Join(dir, "bad.7z")
	os.WriteFile(bad, full[:len(full)/2], 0600)
	if r := scanSecurity(context.Background(), bad, nil); r.permitted() || r.Complete {
		t.Fatalf("corrupt 7z permitted: %+v", r)
	}
}

// isoTestFile is a file for the synthetic ISO builder.
type isoTestFile struct {
	path string
	data string
}

func isoBoth16(b []byte, off int, v uint16) {
	binary.LittleEndian.PutUint16(b[off:], v)
	binary.BigEndian.PutUint16(b[off+2:], v)
}

func isoBoth32(b []byte, off int, v uint32) {
	binary.LittleEndian.PutUint32(b[off:], v)
	binary.BigEndian.PutUint32(b[off+4:], v)
}

func isoRec(lba, size uint32, flags byte, ident, su []byte) []byte {
	n := 33 + len(ident)
	if n%2 == 1 {
		n++
	}
	total := n + len(su)
	rec := make([]byte, total)
	rec[0] = byte(total)
	rec[1] = 0
	isoBoth32(rec, 2, lba)
	isoBoth32(rec, 10, size)
	// 2026-12-19 12:00:00 UTC
	rec[18], rec[19], rec[20], rec[21], rec[22], rec[23], rec[24] = 126, 12, 19, 12, 0, 0, 0
	rec[25] = flags
	isoBoth16(rec, 28, 1)
	rec[32] = byte(len(ident))
	copy(rec[33:], ident)
	copy(rec[n:], su)
	return rec
}

type isoNode struct {
	name     string
	ident    []byte
	data     []byte
	dir      bool
	children []*isoNode
	lba      uint32
}

func isoBuildTree(files []isoTestFile) *isoNode {
	root := &isoNode{dir: true}
	for _, f := range files {
		parts := strings.Split(f.path, "/")
		cur := root
		for i, part := range parts {
			var next *isoNode
			for _, k := range cur.children {
				if k.name == part {
					next = k
					break
				}
			}
			if next == nil {
				next = &isoNode{name: part, dir: i < len(parts)-1}
				if !next.dir {
					next.data = []byte(f.data)
				}
				cur.children = append(cur.children, next)
			}
			cur = next
		}
	}
	return root
}

// buildTestISO creates a minimal ISO 9660 image in one of three modes:
// "iso" (plain identifiers), "joliet" (UTF-16 supplementary volume) or
// "rr" (Rock Ridge NM alternate names in the primary volume).
func buildTestISO(t *testing.T, mode string, files []isoTestFile) []byte {
	t.Helper()
	root := isoBuildTree(files)
	fileCounter, dirCounter := 0, 0
	var walk func(n *isoNode, isRoot bool)
	walk = func(n *isoNode, isRoot bool) {
		sort.Slice(n.children, func(i, j int) bool { return n.children[i].name < n.children[j].name })
		for _, c := range n.children {
			switch mode {
			case "iso":
				if c.dir {
					c.ident = []byte(strings.ToUpper(c.name))
				} else {
					c.ident = []byte(strings.ToUpper(c.name) + ";1")
				}
			case "joliet":
				var u []byte
				for _, r := range c.name {
					u = append(u, byte(r>>8), byte(r))
				}
				if !c.dir {
					u = append(u, 0, ';', 0, '1')
				}
				c.ident = u
			case "rr":
				if c.dir {
					dirCounter++
					c.ident = []byte("D" + string(rune('0'+dirCounter)))
				} else {
					fileCounter++
					c.ident = []byte("F" + string(rune('0'+fileCounter)) + ".TXT;1")
				}
			}
			walk(c, false)
		}
	}
	walk(root, true)
	// Assign LBAs: descriptor sectors first, then directories, then file data.
	next := uint32(18)
	if mode == "joliet" {
		next = 19
	}
	var dirs []*isoNode
	var datas []*isoNode
	var collect func(n *isoNode)
	collect = func(n *isoNode) {
		dirs = append(dirs, n)
		for _, c := range n.children {
			if c.dir {
				collect(c)
			} else {
				datas = append(datas, c)
			}
		}
	}
	collect(root)
	for _, d := range dirs {
		d.lba = next
		next++
	}
	for _, f := range datas {
		f.lba = next
		sectors := uint32((len(f.data) + 2047) / 2048)
		if sectors == 0 {
			sectors = 1
		}
		next += sectors
	}
	img := make([]byte, int(next)*2048)
	// Directory sectors.
	for _, d := range dirs {
		var sector []byte
		appendRec := func(rec []byte) {
			if len(sector)+len(rec) > 2048 {
				t.Fatal("test ISO directory sector overflow")
			}
			sector = append(sector, rec...)
		}
		rrSP := mode == "rr"
		rrNM := func(n *isoNode) []byte {
			if mode != "rr" {
				return nil
			}
			e := []byte{'N', 'M', 0, 1, 0}
			e = append(e, []byte(n.name)...)
			e[2] = byte(len(e))
			if len(e)%2 == 1 {
				e = append(e, 0)
			}
			return e
		}
		var dotSU []byte
		if rrSP {
			dotSU = []byte{'S', 'P', 7, 1, 0xBE, 0xEF, 0}
		}
		appendRec(isoRec(d.lba, 2048, 0x02, []byte{0}, dotSU))
		appendRec(isoRec(d.lba, 2048, 0x02, []byte{1}, nil))
		for _, c := range d.children {
			flags := byte(0)
			size := uint32(0)
			if c.dir {
				flags = 0x02
				size = 2048
			} else {
				size = uint32(len(c.data))
			}
			appendRec(isoRec(c.lba, size, flags, c.ident, rrNM(c)))
		}
		copy(img[int(d.lba)*2048:], sector)
	}
	for _, f := range datas {
		copy(img[int(f.lba)*2048:], f.data)
	}
	// Volume descriptors.
	desc := func(kind byte, rootLBA uint32, joliet bool) []byte {
		b := make([]byte, 2048)
		b[0] = kind
		copy(b[1:6], "CD001")
		b[6] = 1
		for i := 40; i < 72; i++ {
			b[i] = ' '
		}
		copy(b[40:], "FAWUSK_TEST")
		if joliet {
			copy(b[88:], "%/E")
		}
		isoBoth16(b, 128, 2048)
		rootRec := isoRec(root.lba, 2048, 0x02, []byte{0}, nil)
		copy(b[156:190], rootRec)
		return b
	}
	copy(img[16*2048:], desc(1, root.lba, false))
	if mode == "joliet" {
		copy(img[17*2048:], desc(2, root.lba, true))
		term := make([]byte, 2048)
		term[0] = 255
		copy(term[1:6], "CD001")
		term[6] = 1
		copy(img[18*2048:], term)
	} else {
		term := make([]byte, 2048)
		term[0] = 255
		copy(term[1:6], "CD001")
		term[6] = 1
		copy(img[17*2048:], term)
	}
	return img
}

func TestExternalISO(t *testing.T) {
	dir := t.TempDir()
	type tc struct {
		mode  string
		file  string
		files []isoTestFile
		want  []string
	}
	cases := []tc{
		{"iso", "plain.iso", []isoTestFile{{"HELLO.TXT", "hello iso"}, {"DOCS/NOTE.TXT", "note inside folder"}, {"EMPTY.TXT", ""}}, []string{"DOCS", "DOCS/NOTE.TXT", "EMPTY.TXT", "HELLO.TXT"}},
		{"joliet", "joliet.iso", []isoTestFile{{"Документы/Отчёт.txt", "joliet unicode"}, {"Readme Long Name.txt", "long names preserved"}}, []string{"Readme Long Name.txt", "Документы", "Документы/Отчёт.txt"}},
		{"rr", "rr.iso", []isoTestFile{{"long-file-name.txt", "rock ridge names"}, {"sub dir/inner file.txt", "nested rr"}}, []string{"long-file-name.txt", "sub dir", "sub dir/inner file.txt"}},
	}
	for _, c := range cases {
		t.Run(c.mode, func(t *testing.T) {
			p := filepath.Join(dir, c.file)
			if e := os.WriteFile(p, buildTestISO(t, c.mode, c.files), 0600); e != nil {
				t.Fatal(e)
			}
			if kind, e := archiveVersion(p); e != nil || kind != archiveISO {
				t.Fatalf("kind=%d err=%v", kind, e)
			}
			entries, e := scanArchive(context.Background(), p, nil)
			if e != nil {
				t.Fatal(e)
			}
			var names []string
			for _, a := range entries {
				names = append(names, a.Name)
			}
			sort.Strings(names)
			if strings.Join(names, "|") != strings.Join(c.want, "|") {
				t.Fatalf("names=%v want %v", names, c.want)
			}
			r := scanSecurity(context.Background(), p, nil)
			if !r.permitted() || r.ContainerFormat != "iso" || !r.Complete {
				t.Fatalf("scan: verdict=%s format=%s complete=%v", r.Verdict, r.ContainerFormat, r.Complete)
			}
			dest := filepath.Join(dir, c.file+"-out")
			r, e = secureUnpack(context.Background(), p, dest, nil)
			if e != nil || !r.permitted() {
				t.Fatalf("unpack: %v %+v", e, r)
			}
			for _, f := range c.files {
				got, e := os.ReadFile(filepath.Join(dest, filepath.FromSlash(f.path)))
				if e != nil || string(got) != f.data {
					t.Fatalf("%s: %q %v want %q", f.path, got, e, f.data)
				}
			}
		})
	}
	// EICAR inside an ISO is blocked by CustomAV and never published.
	badISO := filepath.Join(dir, "bad.iso")
	os.WriteFile(badISO, buildTestISO(t, "iso", []isoTestFile{{"EICAR.COM", string(avEICAR(t))}, {"NOTE.TXT", "clean"}}), 0600)
	if r := scanSecurity(context.Background(), badISO, nil); !r.blocked() || r.permitted() {
		t.Fatalf("EICAR ISO not blocked: %s", r.Verdict)
	}
	if _, e := secureUnpack(context.Background(), badISO, filepath.Join(dir, "bad-out"), nil); e == nil {
		t.Fatal("EICAR ISO unpacked")
	}
	// Truncated / non-ISO data with .iso extension errors honestly.
	bad := filepath.Join(dir, "broken.iso")
	os.WriteFile(bad, []byte("not an iso"), 0600)
	if r := scanSecurity(context.Background(), bad, nil); r.permitted() || r.Complete {
		t.Fatalf("broken iso permitted: %+v", r)
	}
}

func TestExternalPreviewAndSelective(t *testing.T) {
	dir := t.TempDir()
	// Selective extraction from tar.gz: only chosen entry is published.
	tarData := buildTarBytes(t, []tarTestEntry{
		{name: "a.txt", data: "alpha"},
		{name: "b.txt", data: "beta"},
	})
	// gzip stream with a selected preview-like extraction
	p := filepath.Join(dir, "sel.tar.gz")
	os.WriteFile(p, gzipBytes(t, tarData), 0600)
	src := filepath.Join(dir, "src")
	os.Mkdir(src, 0700)
	out := filepath.Join(dir, "only.tar.gz")
	// Build selection context: choose only b.txt.
	ctx := context.WithValue(context.Background(), extractionChoicesKey{}, []extractionChoice{{Name: "b.txt"}})
	_ = src
	_ = out
	// secureUnpackSelected requires the archive to be scanned/permitted; use direct walk for selection.
	selDest := filepath.Join(dir, "sel-out")
	if e := walkExternal(ctx, p, archiveGZ, selDest, nil, nil, false); e != nil {
		t.Fatal(e)
	}
	if _, e := os.Stat(filepath.Join(selDest, "a.txt")); !os.IsNotExist(e) {
		t.Fatal("unselected entry published")
	}
	got, e := os.ReadFile(filepath.Join(selDest, "b.txt"))
	if e != nil || string(got) != "beta" {
		t.Fatalf("selected entry: %q %v", got, e)
	}
	// Selected preview in a RAR and a 7z only extracts the requested name.
	rp := extFixture(t, dir, "rar5_lz.rar", rar5lzB64)
	pctx := context.WithValue(context.Background(), selectionKey{}, "docs/Readme.txt")
	pdest := filepath.Join(dir, "preview-rar")
	if e := walkExternal(pctx, rp, archiveRAR, pdest, nil, nil, false); e != nil {
		t.Fatal(e)
	}
	if _, e := os.Stat(filepath.Join(pdest, "notes.txt")); !os.IsNotExist(e) {
		t.Fatal("non-selected RAR entry written")
	}
	if got, _ := os.ReadFile(filepath.Join(pdest, "docs", "Readme.txt")); string(got) != "Subfolder entry: alpha 0.10 archive reader." {
		t.Fatalf("rar preview: %q", got)
	}
	// Missing selected name is an error.
	miss := context.WithValue(context.Background(), selectionKey{}, "nope.txt")
	if e := walkExternal(miss, rp, archiveRAR, filepath.Join(dir, "missing"), nil, nil, false); e == nil {
		t.Fatal("missing selected entry accepted")
	}
}
