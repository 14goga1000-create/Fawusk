package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
)

func faw4PseudoRandom(seed uint64, n int) []byte {
	b := make([]byte, n)
	x := seed | 1
	for i := range b {
		x ^= x << 13
		x ^= x >> 7
		x ^= x << 17
		b[i] = byte(x >> 32)
	}
	return b
}

func faw4Fixture(t *testing.T, compSize, randSize int) (root, src string, want map[string][]byte) {
	t.Helper()
	root = t.TempDir()
	src = filepath.Join(root, "src")
	if e := os.MkdirAll(filepath.Join(src, "dir", "sub"), 0700); e != nil {
		t.Fatal(e)
	}
	want = map[string][]byte{
		"a.txt":             []byte(strings.Repeat("alpha beta gamma delta\n", compSize/22+1)),
		"dir/b.bin":         faw4PseudoRandom(0x1234567, randSize),
		"dir/sub/empty.txt": {},
		"dir/повтор.txt":    []byte(strings.Repeat("Ж", compSize/2+1)),
	}
	for rel, data := range want {
		if e := os.WriteFile(filepath.Join(src, filepath.FromSlash(rel)), data, 0600); e != nil {
			t.Fatal(e)
		}
	}
	return root, src, want
}

func faw4CheckExtracted(t *testing.T, dest string, want map[string][]byte) {
	t.Helper()
	for rel, data := range want {
		got, e := os.ReadFile(filepath.Join(dest, "src", filepath.FromSlash(rel)))
		if e != nil {
			t.Fatalf("read extracted %s: %v", rel, e)
		}
		if !bytes.Equal(got, data) {
			t.Fatalf("extracted %s differs (%d vs %d bytes)", rel, len(got), len(data))
		}
	}
}

func faw4HeaderAt(t *testing.T, p string) faw4Header {
	t.Helper()
	b, e := os.ReadFile(p)
	if e != nil {
		t.Fatal(e)
	}
	var h faw4Header
	if len(b) < faw4HeaderSize {
		t.Fatalf("%s too short", p)
	}
	if e := h.parse(b[:faw4HeaderSize]); e != nil {
		t.Fatal(e)
	}
	return h
}

func TestFAW4RoundTripCodecs(t *testing.T) {
	cases := []struct {
		level     int
		codec     string
		blockSize uint32
	}{
		{1, "", faw4BlockFast},
		{4, "zstd", faw4BlockFast},
		{5, "", faw4BlockBalanced},
		{6, "auto", faw4BlockBalanced},
		{8, "", faw4BlockMax},
		{9, "lzma2", faw4BlockMax},
		{9, "auto", faw4BlockMax},
	}
	for ci, c := range cases {
		root, src, want := faw4Fixture(t, 64<<10, 180<<10)
		out := filepath.Join(root, fmt.Sprintf("rt-%d.faw", ci))
		ctx := withFAW4Options(context.Background(), faw4Options{Codec: c.codec})
		if e := pack(ctx, []string{src}, out, "faw4", c.level, nil); e != nil {
			t.Fatalf("level %d codec %q: %v", c.level, c.codec, e)
		}
		if v, e := archiveVersion(out); e != nil || v != 4 {
			t.Fatalf("version = %d, %v", v, e)
		}
		h := faw4HeaderAt(t, out)
		if h.BlockSize != c.blockSize {
			t.Fatalf("level %d block size = %d, want %d", c.level, h.BlockSize, c.blockSize)
		}
		listed, e := scanArchive(context.Background(), out, nil)
		if e != nil {
			t.Fatalf("scan: %v", e)
		}
		if len(listed) != 7 {
			t.Fatalf("entries = %d, want 7", len(listed))
		}
		dest := filepath.Join(root, fmt.Sprintf("out-%d", ci))
		if e := unpack(context.Background(), out, dest, nil); e != nil {
			t.Fatalf("unpack: %v", e)
		}
		faw4CheckExtracted(t, dest, want)
	}
}

func TestFAW4CodecChoiceZstdLZMA2Auto(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	if e := os.MkdirAll(src, 0700); e != nil {
		t.Fatal(e)
	}
	data := bytes.Repeat([]byte("FAW4 codec selection test string 0123456789\n"), 9000)
	if e := os.WriteFile(filepath.Join(src, "rep.txt"), data, 0600); e != nil {
		t.Fatal(e)
	}
	sizes := map[string]int{}
	for _, codec := range []string{"zstd", "lzma2", "auto"} {
		out := filepath.Join(root, "c-"+codec+".faw")
		ctx := withFAW4Options(context.Background(), faw4Options{Codec: codec})
		if e := packFAW4(ctx, []string{src}, out, 5, nil); e != nil {
			t.Fatalf("%s: %v", codec, e)
		}
		cat, e := readFAW4Catalogue(context.Background(), out)
		if e != nil || len(cat.Blocks) == 0 {
			t.Fatalf("%s catalogue: %v", codec, e)
		}
		switch codec {
		case "zstd":
			if cat.Blocks[0].Codec != faw4CodecZstd {
				t.Fatalf("zstd block codec = %d", cat.Blocks[0].Codec)
			}
		case "lzma2":
			if cat.Blocks[0].Codec != faw4CodecXZ {
				t.Fatalf("lzma2 block codec = %d", cat.Blocks[0].Codec)
			}
		case "auto":
			if cat.Blocks[0].Codec != faw4CodecZstd && cat.Blocks[0].Codec != faw4CodecXZ {
				t.Fatalf("auto block codec = %d", cat.Blocks[0].Codec)
			}
		}
		st, e := os.Stat(out)
		if e != nil {
			t.Fatal(e)
		}
		sizes[codec] = int(st.Size())
		dest := filepath.Join(root, "out-"+codec)
		if e := unpack(context.Background(), out, dest, nil); e != nil {
			t.Fatal(e)
		}
		got, e := os.ReadFile(filepath.Join(dest, "src", "rep.txt"))
		if e != nil || !bytes.Equal(got, data) {
			t.Fatalf("%s roundtrip mismatch: %v", codec, e)
		}
	}
	if sizes["auto"] > sizes["zstd"] || sizes["auto"] > sizes["lzma2"] {
		t.Fatalf("auto size %d is not minimal (zstd %d, lzma2 %d)", sizes["auto"], sizes["zstd"], sizes["lzma2"])
	}
	if e := packFAW4(withFAW4Options(context.Background(), faw4Options{Codec: "nope"}), []string{src}, filepath.Join(root, "bad.faw"), 5, nil); e == nil {
		t.Fatal("invalid codec accepted")
	}
}

func TestFAW4EncryptionHidesNamesAndData(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	if e := os.MkdirAll(filepath.Join(src, "nested"), 0700); e != nil {
		t.Fatal(e)
	}
	secretName := "topsecret-name-8341.txt"
	secretNested := "nested/hidden-документ-771.txt"
	secretA := []byte("CONFIDENTIAL-CONTENT-8341 " + strings.Repeat("xyz", 20000))
	secretB := []byte("SECOND-SECRET-991 " + strings.Repeat("abc", 30000))
	if e := os.WriteFile(filepath.Join(src, secretName), secretA, 0600); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(src, filepath.FromSlash(secretNested)), secretB, 0600); e != nil {
		t.Fatal(e)
	}
	out := filepath.Join(root, "enc.faw")
	pass := "correct horse battery staple"
	ctx := withFAW4Options(context.Background(), faw4Options{Password: pass})
	if e := pack(ctx, []string{src}, out, "faw4", 3, nil); e != nil {
		t.Fatal(e)
	}
	if v, e := archiveVersion(out); e != nil || v != 4 {
		t.Fatalf("version %d %v", v, e)
	}
	if !archiveNeedsPassword(out) {
		t.Fatal("archiveNeedsPassword = false")
	}
	raw, e := os.ReadFile(out)
	if e != nil {
		t.Fatal(e)
	}
	for _, marker := range [][]byte{[]byte(secretName), []byte("hidden-документ-771"), []byte("CONFIDENTIAL-CONTENT-8341"), []byte("SECOND-SECRET-991")} {
		if bytes.Contains(raw, marker) {
			t.Fatalf("plaintext marker leaked into encrypted archive: %q", marker)
		}
	}

	if _, e := scanArchive(context.Background(), out, nil); !errors.Is(e, errArchivePasswordRequired) {
		t.Fatalf("scan without password = %v", e)
	}
	if e := unpack(context.Background(), out, filepath.Join(root, "nopass"), nil); !errors.Is(e, errArchivePasswordRequired) {
		t.Fatalf("unpack without password = %v", e)
	}
	if _, e := secureUnpack(context.Background(), out, filepath.Join(root, "su-nopass"), nil); !errors.Is(e, errArchivePasswordRequired) {
		t.Fatalf("secureUnpack without password = %v", e)
	}
	wrongCtx := withFAW4Options(context.Background(), faw4Options{Password: "wrong password"})
	if _, e := scanArchive(wrongCtx, out, nil); !errors.Is(e, errWrongArchivePassword) {
		t.Fatalf("scan with wrong password = %v", e)
	}
	if e := unpack(wrongCtx, out, filepath.Join(root, "wrong"), nil); !errors.Is(e, errWrongArchivePassword) {
		t.Fatalf("unpack with wrong password = %v", e)
	}
	if _, e := secureUnpack(wrongCtx, out, filepath.Join(root, "su-wrong"), nil); !errors.Is(e, errWrongArchivePassword) {
		t.Fatalf("secureUnpack with wrong password = %v", e)
	}

	entries, e := scanArchive(ctx, out, nil)
	if e != nil {
		t.Fatalf("scan with password: %v", e)
	}
	foundA, foundB := false, false
	for _, a := range entries {
		if a.Name == "src/"+secretName {
			foundA = true
		}
		if a.Name == "src/"+secretNested {
			foundB = true
		}
	}
	if !foundA || !foundB {
		t.Fatalf("encrypted listing missing files: %+v", entries)
	}
	dest := filepath.Join(root, "out")
	if e := unpack(ctx, out, dest, nil); e != nil {
		t.Fatalf("extract with password: %v", e)
	}
	gotA, e := os.ReadFile(filepath.Join(dest, "src", secretName))
	if e != nil || !bytes.Equal(gotA, secretA) {
		t.Fatalf("secret A mismatch: %v", e)
	}
	gotB, e := os.ReadFile(filepath.Join(dest, "src", filepath.FromSlash(secretNested)))
	if e != nil || !bytes.Equal(gotB, secretB) {
		t.Fatalf("secret B mismatch: %v", e)
	}

	r, e := NewFawReader(out)
	if e != nil || r.Version != 4 {
		t.Fatalf("NewFawReader: v=%d err=%v", r.Version, e)
	}
	if _, e := r.List(context.Background()); !errors.Is(e, errArchivePasswordRequired) {
		t.Fatalf("FawReader.List without password = %v", e)
	}
	avEntries, e := r.Entries(ctx)
	if e != nil {
		t.Fatalf("FawReader.Entries: %v", e)
	}
	if len(avEntries) < 4 {
		t.Fatalf("FawReader.Entries returned %d entries", len(avEntries))
	}
	hashA := sha256.Sum256(secretA)
	foundHash := false
	for _, en := range avEntries {
		if en.Path == "src/"+secretName {
			foundHash = en.SHA256 == hex.EncodeToString(hashA[:]) && en.Encrypted
		}
	}
	if !foundHash {
		t.Fatal("FawReader.Entries missing SHA256/encrypted metadata")
	}

	// Unencrypted archive must not claim to need a password.
	plainOut := filepath.Join(root, "plain.faw")
	if e := pack(context.Background(), []string{src}, plainOut, "faw4", 1, nil); e != nil {
		t.Fatal(e)
	}
	if archiveNeedsPassword(plainOut) {
		t.Fatal("plain archive reported encrypted")
	}
	if archiveNeedsPassword(filepath.Join(root, "missing.faw")) {
		t.Fatal("missing archive reported encrypted")
	}
}

func TestFAW4RecoveryRepair(t *testing.T) {
	// Small RS unit test on a full 128-slice stripe with capacity 7 parity.
	k, m, ss := 128, 7, 512
	data := make([][]byte, k)
	for i := range data {
		data[i] = faw4PseudoRandom(uint64(1000+i), ss)
	}
	parity := faw4RSEncodeStripe(data, k, m, ss)
	badD := []int{0, 5, 63, 127}
	badP := []int{1, 4, 6}
	gotD := make([][]byte, k)
	for i := range data {
		gotD[i] = append([]byte(nil), data[i]...)
	}
	gotP := make([][]byte, m)
	for j := range parity {
		gotP[j] = append([]byte(nil), parity[j]...)
	}
	for _, i := range badD {
		for x := range gotD[i] {
			gotD[i][x] ^= 0x5a
		}
	}
	for _, j := range badP {
		for x := range gotP[j] {
			gotP[j][x] ^= 0xa5
		}
	}
	if e := faw4RSReconstruct(k, m, ss, gotD, gotP, badD, badP); e != nil {
		t.Fatal(e)
	}
	for i := range data {
		if !bytes.Equal(gotD[i], data[i]) {
			t.Fatalf("data slice %d not reconstructed", i)
		}
	}
	for j := range parity {
		if !bytes.Equal(gotP[j], parity[j]) {
			t.Fatalf("parity slice %d not reconstructed", j)
		}
	}
	if e := faw4RSReconstruct(k, 2, ss, gotD, gotP[:2], []int{0, 1, 2}, nil); e == nil {
		t.Fatal("too many erasures accepted")
	}

	// Archive-level recovery: ~1.5 MiB incompressible data gives ~24 data
	// slices; 5% redundancy = 2 parity slices, so two corrupted slices heal.
	root, src, want := faw4Fixture(t, 8<<10, 1500<<10)
	out := filepath.Join(root, "rec.faw")
	ctx := withFAW4Options(context.Background(), faw4Options{Codec: "zstd", RecoveryPercent: 5})
	if e := packFAW4(ctx, []string{src}, out, 1, nil); e != nil {
		t.Fatal(e)
	}
	original, e := os.ReadFile(out)
	if e != nil {
		t.Fatal(e)
	}
	var tr faw4Trailer
	if e := tr.parse(original[len(original)-faw4TrailerSize:]); e != nil {
		t.Fatal(e)
	}
	if tr.RecoveryOffset == 0 || tr.RecoveryStored == 0 {
		t.Fatal("recovery record not written")
	}
	// Corrupt two different 64 KiB slices inside the protected region.
	corrupt := append([]byte(nil), original...)
	off1 := faw4HeaderSize + 4000
	off2 := faw4HeaderSize + 18*65536 + 777
	if off2 >= int(tr.RecoveryOffset) {
		off2 = int(tr.RecoveryOffset) - 100
	}
	corrupt[off1] ^= 0xff
	corrupt[off2] ^= 0x55
	if e := os.WriteFile(out, corrupt, 0600); e != nil {
		t.Fatal(e)
	}
	if e := faw4Repair(out); e != nil {
		t.Fatalf("faw4Repair: %v", e)
	}
	repaired, e := os.ReadFile(out)
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(repaired, original) {
		t.Fatal("repaired archive differs from original")
	}
	dest := filepath.Join(root, "out-repaired")
	if e := unpack(context.Background(), out, dest, nil); e != nil {
		t.Fatalf("unpack after repair: %v", e)
	}
	faw4CheckExtracted(t, dest, want)

	// Auto-repair while reading: corrupt two slices again, then just unpack.
	if e := os.WriteFile(out, corrupt, 0600); e != nil {
		t.Fatal(e)
	}
	dest2 := filepath.Join(root, "out-auto")
	if e := unpack(context.Background(), out, dest2, nil); e != nil {
		t.Fatalf("auto-repair unpack: %v", e)
	}
	faw4CheckExtracted(t, dest2, want)
	autoFixed, _ := os.ReadFile(out)
	if !bytes.Equal(autoFixed, original) {
		t.Fatal("auto-repair did not restore archive bytes")
	}

	// Auto-repair on a damaged catalogue (before trailer) as well.
	catDamage := append([]byte(nil), original...)
	catDamage[int(tr.CatalogueOffset)+3] ^= 0xff
	if e := os.WriteFile(out, catDamage, 0600); e != nil {
		t.Fatal(e)
	}
	dest3 := filepath.Join(root, "out-cat-auto")
	if e := unpack(context.Background(), out, dest3, nil); e != nil {
		t.Fatalf("auto-repair catalogue unpack: %v", e)
	}
	faw4CheckExtracted(t, dest3, want)
	if b, _ := os.ReadFile(out); !bytes.Equal(b, original) {
		t.Fatal("catalogue auto-repair did not restore archive bytes")
	}

	// Auto-repair of a damaged header (protected by slice 0 parity).
	hdrDamage := append([]byte(nil), original...)
	hdrDamage[16] ^= 0xff
	if e := os.WriteFile(out, hdrDamage, 0600); e != nil {
		t.Fatal(e)
	}
	destHdr := filepath.Join(root, "out-hdr-auto")
	if e := unpack(context.Background(), out, destHdr, nil); e != nil {
		t.Fatalf("auto-repair header unpack: %v", e)
	}
	faw4CheckExtracted(t, destHdr, want)
	if b, _ := os.ReadFile(out); !bytes.Equal(b, original) {
		t.Fatal("header auto-repair did not restore archive")
	}

	// Three bad slices exceed two parity slices.
	tooMany := append([]byte(nil), original...)
	tooMany[faw4HeaderSize+100] ^= 1
	tooMany[faw4HeaderSize+65536+200] ^= 2
	tooMany[faw4HeaderSize+2*65536+300] ^= 3
	if e := os.WriteFile(out, tooMany, 0600); e != nil {
		t.Fatal(e)
	}
	if e := faw4Repair(out); e == nil {
		t.Fatal("repair succeeded beyond redundancy")
	}

	// Archive without recovery record.
	noRec := filepath.Join(root, "norec.faw")
	if e := packFAW4(context.Background(), []string{src}, noRec, 1, nil); e != nil {
		t.Fatal(e)
	}
	if e := faw4Repair(noRec); e == nil {
		t.Fatal("repair succeeded without recovery record")
	}
	if e := packFAW4(withFAW4Options(context.Background(), faw4Options{RecoveryPercent: 6}), []string{src}, filepath.Join(root, "badrec.faw"), 1, nil); e == nil {
		t.Fatal("invalid recovery percent accepted")
	}
}

func TestFAW4EncryptedWithRecoveryAndAutoRepair(t *testing.T) {
	root, src, want := faw4Fixture(t, 8<<10, 220<<10)
	out := filepath.Join(root, "encrec.faw")
	pass := "s3cret-pass"
	o := faw4Options{Codec: "zstd", RecoveryPercent: 4, Password: pass}
	ctx := withFAW4Options(context.Background(), o)
	if e := packFAW4(ctx, []string{src}, out, 1, nil); e != nil {
		t.Fatal(e)
	}
	if !archiveNeedsPassword(out) {
		t.Fatal("archiveNeedsPassword = false")
	}
	wrong := withFAW4Options(context.Background(), faw4Options{Password: "not-it"})
	if _, e := scanArchive(wrong, out, nil); !errors.Is(e, errWrongArchivePassword) {
		t.Fatalf("wrong password with recovery = %v", e)
	}
	if _, e := scanArchive(context.Background(), out, nil); !errors.Is(e, errArchivePasswordRequired) {
		t.Fatalf("missing password with recovery = %v", e)
	}
	original, _ := os.ReadFile(out)
	corrupt := append([]byte(nil), original...)
	corrupt[faw4HeaderSize+100] ^= 0x7e
	if e := os.WriteFile(out, corrupt, 0600); e != nil {
		t.Fatal(e)
	}
	dest := filepath.Join(root, "out")
	if e := unpack(ctx, out, dest, nil); e != nil {
		t.Fatalf("encrypted auto-repair unpack: %v", e)
	}
	faw4CheckExtracted(t, dest, want)
	if b, _ := os.ReadFile(out); !bytes.Equal(b, original) {
		t.Fatal("encrypted auto-repair did not restore archive")
	}
}

func TestFAW4VolumesSplitJoinRepair(t *testing.T) {
	root, src, want := faw4Fixture(t, 64<<10, 260<<10)
	out := filepath.Join(root, "vol.faw")
	volSize := int64(64 << 10)
	ctx := withFAW4Options(context.Background(), faw4Options{Codec: "zstd", RecoveryPercent: 3, VolumeSize: volSize})
	if e := packFAW4(ctx, []string{src}, out, 1, nil); e != nil {
		t.Fatal(e)
	}
	if _, e := os.Lstat(out); !os.IsNotExist(e) {
		t.Fatalf("base archive should not exist in volume mode: %v", e)
	}
	matches, _ := filepath.Glob(out + ".[0-9][0-9][0-9]")
	sort.Strings(matches)
	if len(matches) < 2 {
		t.Fatalf("expected multiple volumes, got %v", matches)
	}
	var total int64
	origVols := make([][]byte, len(matches))
	for i, p := range matches {
		st, e := os.Stat(p)
		if e != nil {
			t.Fatal(e)
		}
		if i < len(matches)-1 && st.Size() != volSize {
			t.Fatalf("volume %d size = %d, want %d", i+1, st.Size(), volSize)
		}
		if i == len(matches)-1 && (st.Size() <= 0 || st.Size() > volSize) {
			t.Fatalf("last volume size = %d", st.Size())
		}
		origVols[i], _ = os.ReadFile(p)
		total += st.Size()
	}
	if v, e := archiveVersion(out); e != nil || v != 4 {
		t.Fatalf("archiveVersion(base) = %d, %v", v, e)
	}
	if v, e := archiveVersion(matches[0]); e != nil || v != 4 {
		t.Fatalf("archiveVersion(.001) = %d, %v", v, e)
	}
	for _, p := range []string{out, matches[0]} {
		listed, e := scanArchive(context.Background(), p, nil)
		if e != nil || len(listed) != 7 {
			t.Fatalf("scanArchive(%s): %d entries, %v", p, len(listed), e)
		}
	}
	for i, p := range []string{out, matches[0]} {
		dest := filepath.Join(root, fmt.Sprintf("volout-%d", i))
		if e := unpack(context.Background(), p, dest, nil); e != nil {
			t.Fatalf("unpack(%s): %v", p, e)
		}
		faw4CheckExtracted(t, dest, want)
	}
	// FawReader on the base path transparently joins the volumes.
	r, e := NewFawReader(out)
	if e != nil || r.Version != 4 {
		t.Fatalf("NewFawReader(base) = %v, %v", r, e)
	}
	if ents, e := r.List(context.Background()); e != nil || len(ents) != 7 {
		t.Fatalf("FawReader.List volumes: %d, %v", len(ents), e)
	}
	h, n, e := hashArchive(context.Background(), out)
	if e != nil || n != total || len(h) != 64 {
		t.Fatalf("hashArchive volumes: %s %d %v", h, n, e)
	}

	// Existing volume target must not be overwritten.
	if e := packFAW4(ctx, []string{src}, out, 1, nil); e == nil {
		t.Fatal("volume set overwritten")
	}
	if _, e := os.Lstat(out + ".001"); e != nil {
		t.Fatal("existing volumes damaged by failed pack")
	}

	// Repair across volume boundaries: corrupt one byte in volume 2, repair
	// in place, all volumes must match the originals again.
	damaged := append([]byte(nil), origVols[1]...)
	pos := int64(1000)
	if pos >= int64(len(damaged)) {
		pos = int64(len(damaged)) - 1
	}
	damaged[pos] ^= 0xff
	if e := os.WriteFile(matches[1], damaged, 0600); e != nil {
		t.Fatal(e)
	}
	if e := faw4Repair(out); e != nil {
		t.Fatalf("faw4Repair volumes: %v", e)
	}
	for i, p := range matches {
		b, e := os.ReadFile(p)
		if e != nil || !bytes.Equal(b, origVols[i]) {
			t.Fatalf("volume %d not restored (%v)", i+1, e)
		}
	}
	destRep := filepath.Join(root, "vol-repaired")
	if e := unpack(context.Background(), out, destRep, nil); e != nil {
		t.Fatal(e)
	}
	faw4CheckExtracted(t, destRep, want)

	// Tiny volume split with encryption: no plaintext names in any volume.
	encOut := filepath.Join(root, "encvol.faw")
	pass := "volume-pass"
	octx := withFAW4Options(context.Background(), faw4Options{Password: pass, VolumeSize: 32 << 10})
	if e := packFAW4(octx, []string{src}, encOut, 1, nil); e != nil {
		t.Fatal(e)
	}
	encVols, _ := filepath.Glob(encOut + ".[0-9][0-9][0-9]")
	if len(encVols) < 2 {
		t.Fatalf("encrypted volumes: %v", encVols)
	}
	for _, vp := range encVols {
		b, _ := os.ReadFile(vp)
		if bytes.Contains(b, []byte("повтор.txt")) || bytes.Contains(b, []byte("a.txt")) {
			t.Fatalf("plaintext name leaked in volume %s", vp)
		}
	}
	if _, e := scanArchive(context.Background(), encOut, nil); !errors.Is(e, errArchivePasswordRequired) {
		t.Fatalf("encrypted volumes without password = %v", e)
	}
	wctx := withFAW4Options(context.Background(), faw4Options{Password: "bad"})
	if _, e := scanArchive(wctx, encOut, nil); !errors.Is(e, errWrongArchivePassword) {
		t.Fatalf("encrypted volumes wrong password = %v", e)
	}
	destEnc := filepath.Join(root, "encvol-out")
	if e := unpack(octx, encOut, destEnc, nil); e != nil {
		t.Fatalf("encrypted volumes unpack: %v", e)
	}
	faw4CheckExtracted(t, destEnc, want)
}

func TestFAW4ModesSymlinksAndValidation(t *testing.T) {
	if e := validateFAW4SymlinkTarget("link", "hello.txt"); e != nil {
		t.Fatal(e)
	}
	if e := validateFAW4SymlinkTarget("dir/link", "../hello.txt"); e != nil {
		t.Fatal(e)
	}
	if e := validateFAW4SymlinkTarget("dir/link", "sub/x"); e != nil {
		t.Fatal(e)
	}
	for _, target := range []string{"../escape", "/etc/passwd", "C:/Windows", `..\escape`, "", "a\x00b", "dir/../../escape"} {
		if e := validateFAW4SymlinkTarget("link", target); e == nil {
			t.Fatalf("unsafe target %q accepted", target)
		}
	}
	if e := validateFAW4SymlinkTarget("dir/link", "../../escape"); e == nil {
		t.Fatal("escape from dir accepted")
	}
	if norm, e := normalizeFAW4LinkTarget(`sub\file`); e != nil || norm != "sub/file" {
		t.Fatalf("windows separator normalization: %q %v", norm, e)
	}
	if _, e := normalizeFAW4LinkTarget(`C:\Windows\x`); e == nil {
		t.Fatal("absolute windows target accepted")
	}

	root := t.TempDir()
	src := filepath.Join(root, "src")
	if e := os.MkdirAll(filepath.Join(src, "sub"), 0700); e != nil {
		t.Fatal(e)
	}
	hello := []byte("hello symlink target\n")
	if e := os.WriteFile(filepath.Join(src, "hello.txt"), hello, 0600); e != nil {
		t.Fatal(e)
	}
	script := filepath.Join(src, "mode.sh")
	if e := os.WriteFile(script, []byte("#!/bin/sh\necho hi\n"), 0600); e != nil {
		t.Fatal(e)
	}
	if runtime.GOOS != "windows" {
		if e := os.Chmod(script, 0751); e != nil {
			t.Fatal(e)
		}
		if e := os.Chmod(filepath.Join(src, "sub"), 0710); e != nil {
			t.Fatal(e)
		}
	}
	stScript, _ := os.Lstat(script)
	stDir, _ := os.Lstat(filepath.Join(src, "sub"))
	stHello, _ := os.Lstat(filepath.Join(src, "hello.txt"))
	hasSymlink := false
	linkPath := filepath.Join(src, "link.txt")
	if e := os.Symlink("hello.txt", linkPath); e == nil {
		hasSymlink = true
	} else {
		t.Logf("os.Symlink unavailable, metadata symlink test will use synthetic archive: %v", e)
	}

	out := filepath.Join(root, "meta.faw")
	if e := pack(context.Background(), []string{src}, out, "faw4", 3, nil); e != nil {
		t.Fatal(e)
	}
	entries, e := scanArchive(context.Background(), out, nil)
	if e != nil {
		t.Fatal(e)
	}
	var modeEntry, dirEntry, linkEntry *archiveEntry
	for i := range entries {
		switch entries[i].Name {
		case "src/mode.sh":
			modeEntry = &entries[i]
		case "src/sub":
			dirEntry = &entries[i]
		case "src/link.txt":
			linkEntry = &entries[i]
		}
	}
	if modeEntry == nil || modeEntry.Mode != faw4UnixMode(stScript.Mode()) {
		t.Fatalf("mode metadata for script = %+v, want %o", modeEntry, faw4UnixMode(stScript.Mode()))
	}
	if dirEntry == nil || dirEntry.Mode != faw4UnixMode(stDir.Mode()) || !dirEntry.Directory {
		t.Fatalf("mode metadata for dir = %+v", dirEntry)
	}
	if helloEntry := func() *archiveEntry {
		for i := range entries {
			if entries[i].Name == "src/hello.txt" {
				return &entries[i]
			}
		}
		return nil
	}(); helloEntry == nil || helloEntry.Mode != faw4UnixMode(stHello.Mode()) {
		t.Fatalf("mode metadata for hello = %+v", helloEntry)
	}
	if hasSymlink {
		if linkEntry == nil || !linkEntry.Symlink || linkEntry.Link != "hello.txt" {
			t.Fatalf("symlink metadata = %+v", linkEntry)
		}
	}
	dest := filepath.Join(root, "out")
	if e := unpack(context.Background(), out, dest, nil); e != nil {
		t.Fatalf("unpack metadata archive: %v", e)
	}
	gotHello, e := os.ReadFile(filepath.Join(dest, "src", "hello.txt"))
	if e != nil || !bytes.Equal(gotHello, hello) {
		t.Fatalf("hello mismatch: %v", e)
	}
	if runtime.GOOS != "windows" {
		st, e := os.Stat(filepath.Join(dest, "src", "mode.sh"))
		if e != nil || st.Mode().Perm() != 0751 {
			t.Fatalf("extracted script mode = %v, %v", st, e)
		}
		dst, e := os.Stat(filepath.Join(dest, "src", "sub"))
		if e != nil || dst.Mode().Perm() != 0710 {
			t.Fatalf("extracted dir mode = %v, %v", dst, e)
		}
		if hasSymlink {
			li, e := os.Lstat(filepath.Join(dest, "src", "link.txt"))
			if e != nil || li.Mode()&os.ModeSymlink == 0 {
				t.Fatalf("extracted symlink missing: %v %v", li, e)
			}
			if target, e := os.Readlink(filepath.Join(dest, "src", "link.txt")); e != nil || target != "hello.txt" {
				t.Fatalf("extracted symlink target = %q, %v", target, e)
			}
		}
	} else if hasSymlink {
		// On Windows extraction must skip symlink creation safely.
		if _, e := os.Lstat(filepath.Join(dest, "src", "link.txt")); !os.IsNotExist(e) {
			t.Fatalf("windows symlink extraction should skip safely, got %v", e)
		}
	}

	// Synthetic archive with a symlink entry always exercises the extraction
	// path, even when the test account cannot create source symlinks.
	synth := filepath.Join(root, "synth-link.faw")
	hdr := faw4Header{BlockSize: faw4BlockFast}
	hb := hdr.build()
	cat := faw4Catalogue{Entries: []faw4Entry{{archiveEntry: archiveEntry{
		Name: "link", Directory: false, SizeKnown: false, Modified: 1700000000, DateKnown: true, Mode: 0777, Symlink: true, Link: "target.txt",
	}}}}
	rawCat, e := encodeFAW4Catalogue(&cat)
	if e != nil {
		t.Fatal(e)
	}
	tr := faw4Trailer{CatalogueOffset: faw4HeaderSize, CatalogueStored: uint64(len(rawCat)), CatalogueCodec: 0}
	tb := tr.build(hb, rawCat)
	var fb bytes.Buffer
	fb.Write(hb)
	fb.Write(rawCat)
	fb.Write(tb)
	if e := os.WriteFile(synth, fb.Bytes(), 0600); e != nil {
		t.Fatal(e)
	}
	if v, e := archiveVersion(synth); e != nil || v != 4 {
		t.Fatalf("synthetic version %d %v", v, e)
	}
	sDest := filepath.Join(root, "synth-out")
	if e := unpack(context.Background(), synth, sDest, nil); e != nil {
		t.Fatalf("synthetic symlink unpack: %v", e)
	}
	if runtime.GOOS == "windows" {
		if _, e := os.Lstat(filepath.Join(sDest, "link")); !os.IsNotExist(e) {
			t.Fatalf("synthetic windows symlink should be skipped: %v", e)
		}
	} else {
		if target, e := os.Readlink(filepath.Join(sDest, "link")); e != nil || target != "target.txt" {
			t.Fatalf("synthetic symlink = %q %v", target, e)
		}
	}

	// A catalogue with an escaping symlink target must be rejected.
	badCat := faw4Catalogue{Entries: []faw4Entry{{archiveEntry: archiveEntry{
		Name: "link", SizeKnown: false, Symlink: true, Link: "../escape",
	}}}}
	badRaw, _ := encodeFAW4Catalogue(&badCat)
	if _, e := decodeFAW4Catalogue(badRaw, faw4BlockFast, false); e == nil {
		t.Fatal("catalogue with escaping symlink accepted")
	}
}

type faw4TestBufWC struct{ bytes.Buffer }

func (*faw4TestBufWC) Close() error { return nil }

func TestFAW4ReaderReadAllAndPreview(t *testing.T) {
	root, src, want := faw4Fixture(t, 16<<10, 70<<10)
	out := filepath.Join(root, "reader.faw")
	pass := "reader-pass"
	o := faw4Options{Password: pass, VolumeSize: 24 << 10, RecoveryPercent: 2}
	ctx := withFAW4Options(context.Background(), o)
	if e := packFAW4(ctx, []string{src}, out, 2, nil); e != nil {
		t.Fatal(e)
	}
	vols, _ := filepath.Glob(out + ".[0-9][0-9][0-9]")
	if len(vols) < 2 {
		t.Fatalf("volumes: %v", vols)
	}
	if !archiveNeedsPassword(out) || !archiveNeedsPassword(vols[0]) {
		t.Fatal("archiveNeedsPassword failed for encrypted volumes")
	}

	r, e := NewFawReader(out)
	if e != nil || r.Version != 4 {
		t.Fatalf("NewFawReader: %v %v", r, e)
	}
	got := map[string][]byte{}
	e = r.ReadAll(ctx, func(a archiveEntry) (io.WriteCloser, error) {
		w := &faw4TestBufWC{}
		got[a.Name] = nil
		return &faw4CollectWC{w: w, name: a.Name, dst: got}, nil
	}, nil)
	if e != nil {
		t.Fatalf("ReadAll: %v", e)
	}
	for rel, data := range want {
		if !bytes.Equal(got["src/"+rel], data) {
			t.Fatalf("ReadAll %s differs (%d vs %d)", rel, len(got["src/"+rel]), len(data))
		}
	}
	if e := r.ReadAll(context.Background(), func(a archiveEntry) (io.WriteCloser, error) {
		return &faw4TestBufWC{}, nil
	}, nil); !errors.Is(e, errArchivePasswordRequired) {
		t.Fatalf("ReadAll without password = %v", e)
	}

	rc, e := r.OpenEntry(ctx, "src/a.txt")
	if e != nil {
		t.Fatalf("OpenEntry: %v", e)
	}
	selected, e := io.ReadAll(rc)
	rc.Close()
	if e != nil || !bytes.Equal(selected, want["a.txt"]) {
		t.Fatalf("OpenEntry data: %v", e)
	}

	// Single-file preview extraction path.
	tempRoot := filepath.Join(root, "preview")
	if e := os.MkdirAll(tempRoot, 0700); e != nil {
		t.Fatal(e)
	}
	p, e := extractSelected(ctx, out, "src/a.txt", tempRoot, nil)
	if e != nil {
		t.Fatalf("extractSelected: %v", e)
	}
	gotPreview, e := os.ReadFile(p)
	if e != nil || !bytes.Equal(gotPreview, want["a.txt"]) {
		t.Fatalf("preview content: %v", e)
	}
	if _, e := extractSelected(ctx, out, "src/missing.txt", filepath.Join(root, "preview2"), nil); e == nil {
		t.Fatal("preview of missing file succeeded")
	}
	if _, e := extractSelected(context.Background(), out, "src/a.txt", filepath.Join(root, "preview3"), nil); !errors.Is(e, errArchivePasswordRequired) {
		t.Fatalf("preview without password = %v", e)
	}
}

type faw4CollectWC struct {
	w    *faw4TestBufWC
	name string
	dst  map[string][]byte
}

func (c *faw4CollectWC) Write(b []byte) (int, error) { return c.w.Write(b) }
func (c *faw4CollectWC) Close() error {
	c.dst[c.name] = append([]byte(nil), c.w.Bytes()...)
	return nil
}

func TestFAW4LegacyFAW3StillWorks(t *testing.T) {
	root, src, want := faw4Fixture(t, 16<<10, 40<<10)
	out3 := filepath.Join(root, "legacy.faw")
	if e := pack(context.Background(), []string{src}, out3, "faw3", 3, nil); e != nil {
		t.Fatal(e)
	}
	raw, _ := os.ReadFile(out3)
	if binary.LittleEndian.Uint16(raw[8:10]) != 3 {
		t.Fatalf("format faw3 wrote version %d", binary.LittleEndian.Uint16(raw[8:10]))
	}
	if _, e := readCatalogue(context.Background(), out3); e != nil {
		t.Fatalf("FAW3 catalogue: %v", e)
	}
	dest3 := filepath.Join(root, "out3")
	if e := unpack(context.Background(), out3, dest3, nil); e != nil {
		t.Fatalf("FAW3 unpack: %v", e)
	}
	faw4CheckExtracted(t, dest3, want)

	outDefault := filepath.Join(root, "default.faw")
	if e := pack(context.Background(), []string{src}, outDefault, "faw", 3, nil); e != nil {
		t.Fatal(e)
	}
	rawDefault, _ := os.ReadFile(outDefault)
	if binary.LittleEndian.Uint16(rawDefault[8:10]) != 4 {
		t.Fatalf("format faw wrote version %d, want 4", binary.LittleEndian.Uint16(rawDefault[8:10]))
	}
	dest4 := filepath.Join(root, "out4")
	if e := unpack(context.Background(), outDefault, dest4, nil); e != nil {
		t.Fatalf("FAW4 default unpack: %v", e)
	}
	faw4CheckExtracted(t, dest4, want)
}
