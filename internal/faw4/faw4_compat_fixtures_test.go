package faw4

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"
)

// FAW 4 v1 compatibility fixtures. The golden archives in testdata/ were
// produced once (see faw4_fixtures_gen_test.go, build tag "faw4fixtures") and
// are pinned by SHA-256 below. Together with the extraction tests they enforce
// the v1 compatibility promise: future versions must keep reading these bytes.
// Do not regenerate them: v1 is frozen (alpha 0.24).
const (
	faw4CompatStamp          int64 = 1767323045 // 2026-01-02T03:04:05Z
	faw4CompatLegacyPassword       = "beta1-legacy-password"
	faw4CompatPBKDF2Password       = "beta1-pbkdf2-password"
	faw4CompatScryptPassword       = "beta1-scrypt-password"
	faw4CompatFixturesDir          = "testdata"
)

type faw4CompatFile struct {
	name string
	data []byte
}

func faw4CompatSourceFiles() []faw4CompatFile {
	line := []byte("FAW 4 v1 deterministic fixture payload.\n")
	return []faw4CompatFile{
		{name: "hello.txt", data: []byte("Hello, FAW 4 v1!\n")},
		{name: "notes.txt", data: bytes.Repeat(line, 24)},
		{name: "sub/data.bin", data: faw4CompatPseudoRandom(0x0f4a4b1, 1024)},
	}
}

func faw4CompatPseudoRandom(seed uint64, n int) []byte {
	out := make([]byte, n)
	x := seed | 1
	for i := range out {
		x ^= x << 13
		x ^= x >> 7
		x ^= x << 17
		out[i] = byte(x >> 24)
	}
	return out
}

func faw4CompatSourcePayload() map[string][]byte {
	want := map[string][]byte{}
	for _, f := range faw4CompatSourceFiles() {
		want["src/"+f.name] = f.data
	}
	return want
}

// faw4CompatWriteSource materializes the deterministic fixture source tree in
// dst and pins every file and directory mtime to faw4CompatStamp.
func faw4CompatWriteSource(t *testing.T, dst string, files []faw4CompatFile) {
	t.Helper()
	if e := os.MkdirAll(dst, 0700); e != nil {
		t.Fatal(e)
	}
	for _, f := range files {
		full := filepath.Join(dst, filepath.FromSlash(f.name))
		if e := os.MkdirAll(filepath.Dir(full), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(full, f.data, 0600); e != nil {
			t.Fatal(e)
		}
	}
	stamp := time.Unix(faw4CompatStamp, 0)
	var paths []string
	if e := filepath.WalkDir(dst, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		paths = append(paths, p)
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	// Files first, then directories deepest-first, so setting a directory's
	// timestamp never gets overwritten by a child update.
	isDir := map[string]bool{}
	for _, p := range paths {
		st, e := os.Lstat(p)
		if e != nil {
			t.Fatal(e)
		}
		isDir[p] = st.IsDir()
	}
	for _, p := range paths {
		if isDir[p] {
			continue
		}
		if e := os.Chtimes(p, stamp, stamp); e != nil {
			t.Fatal(e)
		}
	}
	var dirs []string
	for _, p := range paths {
		if isDir[p] {
			dirs = append(dirs, p)
		}
	}
	sort.Slice(dirs, func(i, j int) bool {
		di := strings.Count(filepath.Clean(dirs[i]), string(filepath.Separator))
		dj := strings.Count(filepath.Clean(dirs[j]), string(filepath.Separator))
		if di != dj {
			return di > dj
		}
		return dirs[i] < dirs[j]
	})
	for _, p := range dirs {
		if e := os.Chtimes(p, stamp, stamp); e != nil {
			t.Fatal(e)
		}
	}
}

type faw4CompatPhysical struct {
	name   string
	sha256 string
}

// Pinned SHA-256 of every fixture file (v1 freeze). See docs/FAW4.md.
var faw4CompatManifest = []faw4CompatPhysical{
	{name: "v1_plain_zstd.faw", sha256: "e35ba9cd6e4a037baafa49b25623f26c8a5641c44e278516db864195cddb0141"},
	{name: "v1_plain_lzma2.faw", sha256: "af8bc5a8ae9b527f2673b9909b126404f090a068fbaa3b3a82247c2b0e000e33"},
	{name: "v1_plain_auto.faw", sha256: "4de12914374f6ea8ae6a882911b5a8b9963f840f398029c23834df93eeff893d"},
	{name: "v1_plain_empty.faw", sha256: "1aba15083ff9d377155b8a1edb1159d1efc71a2c2d992f566e2b6a7fc1837a8e"},
	{name: "v1_enc_legacy_pbkdf2.faw", sha256: "ed2b787d9bcb1e8e785f60a38c78ac6851a96c02a23fa9f6b819825818b13e5c"},
	{name: "v1_enc_pbkdf2.faw", sha256: "83e62b045b3e196c29ac111a64ee8bcc6fb27e575bf97380600d01fcf4902fd6"},
	{name: "v1_enc_scrypt.faw", sha256: "f9b5865c9f5e9d688a27a8192ea32787a31c832871155f03e30b34947e88f0bb"},
	{name: "v1_recovery2.faw", sha256: "793fcac8d851d6d5030e3bef0bcd31dbee2a95077fe81ad795db77b66bc064e4"},
	{name: "v1_volumes.faw.001", sha256: "881224ff978d83a371df5848e8cf40a8c8eb9607f4c9c65af30c627956a8bab3"},
	{name: "v1_volumes.faw.002", sha256: "2013fd60eadc55ccf079642cff297624030f4e740897cda20c9de10e25839b51"},
	{name: "v1_volumes.faw.003", sha256: "1edd0c259c78c9b9b08d02f131e868e04aed2beed7b114ed2f7094f62fcd470e"},
	{name: "v1_metadata.faw", sha256: "6625ba8a7a3d94cab8665a7c0e60125bce6889cdcbccee6239e569f1809a2ddd"},
}

func faw4CompatPhysicalNames() map[string]bool {
	m := map[string]bool{}
	for _, f := range faw4CompatManifest {
		m[f.name] = true
	}
	return m
}

// faw4CompatEncodedName reports opaque fixtures (password-protected archives
// and split volumes) that are stored as ".b64" text in testdata/. Keeping them
// base64 makes the repository and source-tarball scans clean for CustomAV
// (encrypted/split containers cannot be inspected without a password or all
// parts), while the decoded bytes stay byte-identical to the pinned SHA-256.
func faw4CompatEncodedName(name string) bool {
	return strings.HasPrefix(name, "v1_enc_") || strings.HasPrefix(name, "v1_volumes.")
}

func faw4CompatRead(t *testing.T, name string) []byte {
	t.Helper()
	enc := faw4CompatEncodedName(name)
	p := filepath.Join(faw4CompatFixturesDir, name)
	if enc {
		p += ".b64"
	}
	raw, e := os.ReadFile(p)
	if e != nil {
		t.Fatalf("fixture %s: %v", name, e)
	}
	if !enc {
		return raw
	}
	clean := strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == ' ' || r == '\t' {
			return -1
		}
		return r
	}, string(raw))
	dec, e := base64.StdEncoding.DecodeString(clean)
	if e != nil {
		t.Fatalf("fixture %s base64: %v", name, e)
	}
	return dec
}

// faw4CompatMaterialize decodes all fixtures into a temporary directory under
// their logical names so archive APIs can open them by path.
func faw4CompatMaterialize(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "v1fixtures")
	if e := os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	for _, f := range faw4CompatManifest {
		if e := os.WriteFile(filepath.Join(dir, f.name), faw4CompatRead(t, f.name), 0600); e != nil {
			t.Fatal(e)
		}
	}
	return dir
}

func TestFAW4CompatFixtureManifestAndSize(t *testing.T) {
	total := int64(0)
	physicalTotal := int64(0)
	for _, f := range faw4CompatManifest {
		p := filepath.Join(faw4CompatFixturesDir, f.name)
		if faw4CompatEncodedName(f.name) {
			p += ".b64"
		}
		raw, e := os.ReadFile(p)
		if e != nil {
			t.Fatalf("fixture %s: %v", f.name, e)
		}
		physicalTotal += int64(len(raw))
		dec := raw
		if faw4CompatEncodedName(f.name) {
			dec = faw4CompatRead(t, f.name)
		}
		sum := sha256.Sum256(dec)
		if got := hex.EncodeToString(sum[:]); got != f.sha256 {
			t.Fatalf("fixture %s changed: sha256=%s want %s", f.name, got, f.sha256)
		}
		total += int64(len(dec))
	}
	if physicalTotal > 200<<10 {
		t.Fatalf("fixtures total %d bytes exceed 200 KiB budget", physicalTotal)
	}
	t.Logf("v1 fixtures: %d files, %d decoded bytes (%d stored bytes)", len(faw4CompatManifest), total, physicalTotal)
}

type faw4CompatCase struct {
	name       string
	password   string
	codecHint  byte
	recovery   bool
	kdf        byte
	kdfIters   uint32
	logN, r, p byte
	blockSize  uint32
	streamAlso bool
}

func faw4CompatReadHeader(t *testing.T, path string) (faw4Header, int) {
	t.Helper()
	v, e := archiveVersion(path)
	if e != nil {
		t.Fatalf("archiveVersion(%s): %v", path, e)
	}
	p := faw4FirstInputFile(path)
	raw, e := os.ReadFile(p)
	if e != nil {
		t.Fatalf("read %s: %v", p, e)
	}
	if len(raw) < faw4HeaderSize {
		t.Fatalf("%s too short: %d", p, len(raw))
	}
	var h faw4Header
	if e := h.parse(raw[:faw4HeaderSize]); e != nil {
		t.Fatalf("header %s: %v", p, e)
	}
	return h, v
}

func faw4CompatCheckExtracted(t *testing.T, dest string, want map[string][]byte) {
	t.Helper()
	gotFiles := 0
	if e := filepath.WalkDir(dest, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		gotFiles++
		rel, e := filepath.Rel(dest, p)
		if e != nil {
			return e
		}
		rel = filepath.ToSlash(rel)
		w, ok := want[rel]
		if !ok {
			t.Fatalf("unexpected extracted file %q", rel)
		}
		got, e := os.ReadFile(p)
		if e != nil {
			t.Fatalf("read extracted %q: %v", rel, e)
		}
		if !bytes.Equal(got, w) {
			t.Fatalf("extracted %q differs: got %d bytes want %d", rel, len(got), len(w))
		}
		delete(want, rel)
		return nil
	}); e != nil {
		t.Fatalf("walk extracted %s: %v", dest, e)
	}
	if len(want) != 0 {
		t.Fatalf("missing extracted files: %v", want)
	}
	if gotFiles == 0 {
		t.Fatal("no files extracted")
	}
}

func TestFAW4CompatFixtures(t *testing.T) {
	cases := []faw4CompatCase{
		{name: "v1_plain_zstd.faw", codecHint: 1, blockSize: faw4BlockFast, streamAlso: true},
		{name: "v1_plain_lzma2.faw", codecHint: 2, blockSize: faw4BlockFast},
		{name: "v1_plain_auto.faw", codecHint: 0, blockSize: faw4BlockBalanced},
		{name: "v1_enc_legacy_pbkdf2.faw", password: faw4CompatLegacyPassword, codecHint: 1, kdf: faw4KDFLegacy, kdfIters: faw4KDFIterations, blockSize: faw4BlockFast},
		{name: "v1_enc_pbkdf2.faw", password: faw4CompatPBKDF2Password, codecHint: 1, kdf: faw4KDFPBKDF2, kdfIters: faw4KDFIterations, blockSize: faw4BlockFast},
		{name: "v1_enc_scrypt.faw", password: faw4CompatScryptPassword, codecHint: 1, kdf: faw4KDFScrypt, logN: faw4ScryptLogN, r: faw4ScryptR, p: faw4ScryptP, blockSize: faw4BlockFast},
		{name: "v1_recovery2.faw", codecHint: 1, recovery: true, blockSize: faw4BlockFast, streamAlso: true},
		{name: "v1_volumes.faw", codecHint: 1, blockSize: faw4BlockFast, streamAlso: true},
	}
	wantSource := faw4CompatSourcePayload()
	fixtureDir := faw4CompatMaterialize(t)
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			path := filepath.Join(fixtureDir, c.name)
			h, version := faw4CompatReadHeader(t, path)
			if version != faw4Version {
				t.Fatalf("version = %d, want %d", version, faw4Version)
			}
			flags := uint16(0)
			if c.password != "" {
				flags |= faw4FlagEncrypted
			}
			if c.recovery {
				flags |= faw4FlagRecovery
			}
			if h.Flags != flags {
				t.Fatalf("flags = %#x, want %#x", h.Flags, flags)
			}
			if h.CodecHint != c.codecHint || h.BlockSize != c.blockSize {
				t.Fatalf("codecHint=%d blockSize=%d, want %d/%d", h.CodecHint, h.BlockSize, c.codecHint, c.blockSize)
			}
			if h.KDF != c.kdf || h.KDFIterations != c.kdfIters || h.ScryptLogN != c.logN || h.ScryptR != c.r || h.ScryptP != c.p {
				t.Fatalf("KDF mismatch: id=%d iters=%d logN=%d r=%d p=%d", h.KDF, h.KDFIterations, h.ScryptLogN, h.ScryptR, h.ScryptP)
			}
			saltZero := h.Salt == ([16]byte{})
			nonceZero := h.BaseNonce == ([8]byte{})
			if c.password != "" && (saltZero || nonceZero) {
				t.Fatal("encrypted fixture has zero salt/nonce")
			}
			if c.password == "" && (!saltZero || !nonceZero) {
				t.Fatal("plain fixture has non-zero salt/nonce")
			}
			ctx := withFAW4Options(context.Background(), faw4Options{Password: c.password})
			if c.name == "v1_volumes.faw" {
				files := faw4InputFiles(path)
				if len(files) < 2 {
					t.Fatalf("volume fixture resolved to %d files", len(files))
				}
				for i, f := range files {
					if !faw4CompatPhysicalNames()[filepath.Base(f)] {
						t.Fatalf("volume %d %q not in manifest", i, f)
					}
				}
			}
			entries, e := scanArchive(ctx, path, nil)
			if e != nil {
				t.Fatalf("scanArchive: %v", e)
			}
			names := make([]string, 0, len(entries))
			for _, en := range entries {
				names = append(names, en.Name)
			}
			sort.Strings(names)
			wantNames := []string{"src", "src/hello.txt", "src/notes.txt", "src/sub", "src/sub/data.bin"}
			if strings.Join(names, "|") != strings.Join(wantNames, "|") {
				t.Fatalf("entries = %v, want %v", names, wantNames)
			}
			for _, en := range entries {
				if w, ok := wantSource[en.Name]; ok && en.SizeKnown && en.Size != uint64(len(w)) {
					t.Fatalf("entry %s size=%d, want %d", en.Name, en.Size, len(w))
				}
			}
			if c.recovery {
				raw, re := os.ReadFile(path)
				if re != nil {
					t.Fatal(re)
				}
				var tr faw4Trailer
				if re := tr.parse(raw[len(raw)-faw4TrailerSize:]); re != nil {
					t.Fatalf("trailer: %v", re)
				}
				if tr.RecoveryStored == 0 || tr.RecoveryOffset == 0 {
					t.Fatal("recovery fixture has no recovery record")
				}
			}
			dest := filepath.Join(t.TempDir(), "out")
			if e := unpack(ctx, path, dest, nil); e != nil {
				t.Fatalf("unpack: %v", e)
			}
			want := map[string][]byte{}
			for k, v := range wantSource {
				want[k] = v
			}
			faw4CompatCheckExtracted(t, dest, want)
			if c.streamAlso {
				old := faw4ExtractCacheLimit
				faw4ExtractCacheLimit = 1
				sdest := filepath.Join(t.TempDir(), "stream-out")
				err := unpack(ctx, path, sdest, nil)
				faw4ExtractCacheLimit = old
				if err != nil {
					t.Fatalf("streaming unpack: %v", err)
				}
				wantS := map[string][]byte{}
				for k, v := range wantSource {
					wantS[k] = v
				}
				faw4CompatCheckExtracted(t, sdest, wantS)
			}
			if c.password != "" {
				badCtx := withFAW4Options(context.Background(), faw4Options{Password: c.password + "-wrong"})
				if _, e := scanArchive(badCtx, path, nil); !errors.Is(e, errWrongArchivePassword) {
					t.Fatalf("wrong password scan error = %v", e)
				}
				badDest := filepath.Join(t.TempDir(), "bad-out")
				if e := unpack(badCtx, path, badDest, nil); !errors.Is(e, errWrongArchivePassword) {
					t.Fatalf("wrong password unpack error = %v", e)
				}
				if _, e := os.Stat(badDest); !os.IsNotExist(e) {
					t.Fatalf("wrong password created destination: %v", e)
				}
			}
		})
	}
}

func TestFAW4CompatFixturePlainEmpty(t *testing.T) {
	path := filepath.Join(faw4CompatMaterialize(t), "v1_plain_empty.faw")
	h, version := faw4CompatReadHeader(t, path)
	if version != faw4Version || h.Flags != 0 || h.CodecHint != 1 || h.BlockSize != faw4BlockFast {
		t.Fatalf("header = %+v version=%d", h, version)
	}
	ctx := context.Background()
	entries, e := scanArchive(ctx, path, nil)
	if e != nil || len(entries) != 2 {
		t.Fatalf("scan: %d entries, %v", len(entries), e)
	}
	dest := filepath.Join(t.TempDir(), "out")
	if e := unpack(ctx, path, dest, nil); e != nil {
		t.Fatalf("unpack: %v", e)
	}
	got, e := os.ReadFile(filepath.Join(dest, "src", "empty.txt"))
	if e != nil || len(got) != 0 {
		t.Fatalf("empty.txt: len=%d err=%v", len(got), e)
	}
}

func TestFAW4CompatFixtureRecoveryRepair(t *testing.T) {
	original := faw4CompatRead(t, "v1_recovery2.faw")
	damaged := append([]byte(nil), original...)
	if len(damaged) < faw4HeaderSize+1024 {
		t.Fatalf("recovery fixture unexpectedly small: %d", len(damaged))
	}
	damaged[faw4HeaderSize+3] ^= 0x5a
	copyPath := filepath.Join(t.TempDir(), "repair.faw")
	if e := os.WriteFile(copyPath, damaged, 0600); e != nil {
		t.Fatal(e)
	}
	// Auto-repair while reading restores the archive bytes and extracts data.
	dest := filepath.Join(t.TempDir(), "out")
	ctx := context.Background()
	if e := unpack(ctx, copyPath, dest, nil); e != nil {
		t.Fatalf("auto-repair unpack: %v", e)
	}
	want := map[string][]byte{}
	for k, v := range faw4CompatSourcePayload() {
		want[k] = v
	}
	faw4CompatCheckExtracted(t, dest, want)
	repaired, e := os.ReadFile(copyPath)
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(repaired, original) {
		t.Fatal("auto-repair did not restore the frozen fixture bytes")
	}
}

func TestFAW4CompatPlainPackDeterministic(t *testing.T) {
	cases := []struct {
		name  string
		opts  faw4Options
		level int
	}{
		{"zstd", faw4Options{Codec: "zstd"}, 3},
		{"lzma2", faw4Options{Codec: "lzma2"}, 3},
		{"auto", faw4Options{Codec: "auto"}, 5},
		{"recovery2", faw4Options{Codec: "zstd", RecoveryPercent: 2}, 3},
		{"volumes", faw4Options{Codec: "zstd", VolumeSize: 768}, 3},
	}
	packOnce := func(t *testing.T, opts faw4Options, level int, base string) map[string][]byte {
		t.Helper()
		root := t.TempDir()
		src := filepath.Join(root, "src")
		faw4CompatWriteSource(t, src, faw4CompatSourceFiles())
		outDir := filepath.Join(root, "out")
		if e := os.MkdirAll(outDir, 0700); e != nil {
			t.Fatal(e)
		}
		opts.NoSync = true
		ctx := withFAW4Options(context.Background(), opts)
		out := filepath.Join(outDir, base)
		if e := packFAW4(ctx, []string{src}, out, level, nil); e != nil {
			t.Fatalf("pack %s: %v", base, e)
		}
		ents, e := os.ReadDir(outDir)
		if e != nil {
			t.Fatal(e)
		}
		res := map[string][]byte{}
		for _, en := range ents {
			if !strings.HasPrefix(en.Name(), base) {
				continue
			}
			raw, e := os.ReadFile(filepath.Join(outDir, en.Name()))
			if e != nil {
				t.Fatal(e)
			}
			res[en.Name()] = raw
		}
		if len(res) == 0 {
			t.Fatalf("pack %s produced no files", base)
		}
		return res
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			base := "det_" + c.name + ".faw"
			a := packOnce(t, c.opts, c.level, base)
			b := packOnce(t, c.opts, c.level, base)
			if len(a) != len(b) {
				t.Fatalf("file count differs: %d vs %d", len(a), len(b))
			}
			for name, want := range a {
				got, ok := b[name]
				if !ok || !bytes.Equal(got, want) {
					t.Fatalf("%s differs between two identical plain packs", name)
				}
			}
		})
	}
}

func TestFAW4CompatFixtureVolumesBoundary(t *testing.T) {
	base := filepath.Join(faw4CompatMaterialize(t), "v1_volumes.faw")
	if _, e := os.Stat(base); e == nil {
		t.Fatal("volume fixture must not have a base file")
	}
	files := faw4InputFiles(base)
	if len(files) < 3 {
		t.Fatalf("expected at least 3 volumes, got %v", files)
	}
	// A gap in the volume set (missing .002) must be rejected, not silently
	// read as a shorter archive.
	dir := t.TempDir()
	for _, src := range files {
		raw, e := os.ReadFile(src)
		if e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(filepath.Join(dir, filepath.Base(src)), raw, 0600); e != nil {
			t.Fatal(e)
		}
	}
	broken := filepath.Join(dir, "v1_volumes.faw.002")
	if e := os.Remove(broken); e != nil {
		t.Fatal(e)
	}
	if e := unpack(context.Background(), filepath.Join(dir, "v1_volumes.faw"), filepath.Join(dir, "out"), nil); e == nil {
		t.Fatal("unpack with missing middle volume succeeded")
	}
}

func TestFAW4CompatFixtureMetadata(t *testing.T) {
	path := filepath.Join(faw4CompatMaterialize(t), "v1_metadata.faw")
	h, version := faw4CompatReadHeader(t, path)
	if version != faw4Version || h.Flags != 0 || h.KDF != 0 || h.KDFIterations != 0 || h.BlockSize != faw4BlockFast {
		t.Fatalf("header = %+v version=%d", h, version)
	}
	type wantEntry struct {
		dir     bool
		symlink bool
		link    string
		size    uint64
		mode    uint32
	}
	wantEntries := map[string]wantEntry{
		"hello.txt":      {size: 15, mode: 0644},
		"mode.sh":        {size: 18, mode: 0751},
		"dir":            {dir: true, mode: 0710},
		"dir/nested.txt": {size: 7, mode: 0600},
		"link":           {symlink: true, link: "hello.txt", mode: 0777},
	}
	ctx := context.Background()
	entries, e := scanArchive(ctx, path, nil)
	if e != nil {
		t.Fatalf("scan: %v", e)
	}
	if len(entries) != len(wantEntries) {
		t.Fatalf("entries = %d, want %d", len(entries), len(wantEntries))
	}
	for _, en := range entries {
		w, ok := wantEntries[en.Name]
		if !ok {
			t.Fatalf("unexpected entry %q", en.Name)
		}
		if en.Directory != w.dir || en.Symlink != w.symlink || en.Mode != w.mode {
			t.Fatalf("entry %q = dir:%v symlink:%v mode:%o, want %+v", en.Name, en.Directory, en.Symlink, en.Mode, w)
		}
		if !en.DateKnown || en.Modified != faw4CompatStamp {
			t.Fatalf("entry %q timestamp = %d known=%v", en.Name, en.Modified, en.DateKnown)
		}
		if w.symlink {
			if en.Link != w.link {
				t.Fatalf("symlink %q target = %q, want %q", en.Name, en.Link, w.link)
			}
		} else if !w.dir && en.Size != w.size {
			t.Fatalf("entry %q size = %d, want %d", en.Name, en.Size, w.size)
		}
	}
	dest := filepath.Join(t.TempDir(), "out")
	if e := unpack(ctx, path, dest, nil); e != nil {
		t.Fatalf("unpack: %v", e)
	}
	for name, data := range map[string]string{
		"hello.txt":      "hello metadata\n",
		"mode.sh":        "#!/bin/sh\necho hi\n",
		"dir/nested.txt": "nested\n",
	} {
		got, e := os.ReadFile(filepath.Join(dest, filepath.FromSlash(name)))
		if e != nil || string(got) != data {
			t.Fatalf("%s: %q %v", name, got, e)
		}
	}
	if runtime.GOOS != "windows" {
		checkMode := func(name string, want os.FileMode) {
			t.Helper()
			st, e := os.Stat(filepath.Join(dest, filepath.FromSlash(name)))
			if e != nil {
				t.Fatalf("stat %s: %v", name, e)
			}
			if st.Mode().Perm() != want {
				t.Fatalf("%s mode = %o, want %o", name, st.Mode().Perm(), want)
			}
		}
		checkMode("hello.txt", 0644)
		checkMode("mode.sh", 0751)
		checkMode("dir", 0710)
		checkMode("dir/nested.txt", 0600)
		li, e := os.Lstat(filepath.Join(dest, "link"))
		if e != nil || li.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("link not extracted as symlink: %v %v", li, e)
		}
		if target, e := os.Readlink(filepath.Join(dest, "link")); e != nil || target != "hello.txt" {
			t.Fatalf("link target = %q, %v", target, e)
		}
	} else {
		// Windows extraction must skip symlinks safely.
		if _, e := os.Lstat(filepath.Join(dest, "link")); !os.IsNotExist(e) {
			t.Fatalf("windows symlink should not be created: %v", e)
		}
	}
}
