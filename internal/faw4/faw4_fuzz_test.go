package faw4

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func faw4FuzzArchiveSeed(tb testing.TB) []byte {
	dir, e := os.MkdirTemp("", "faw4-fuzz-seed-")
	if e != nil {
		tb.Fatal(e)
	}
	defer os.RemoveAll(dir)
	src := filepath.Join(dir, "src")
	os.MkdirAll(filepath.Join(src, "d"), 0700)
	os.WriteFile(filepath.Join(src, "a.txt"), []byte(strings.Repeat("faw4 fuzz seed text\n", 40)), 0600)
	os.WriteFile(filepath.Join(src, "d", "b.bin"), []byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 250, 251, 252, 253, 254, 255}, 0600)
	out := filepath.Join(dir, "seed.faw")
	ctx := withFAW4Options(context.Background(), faw4Options{Codec: "zstd", NoSync: true})
	if e := packFAW4(ctx, []string{src}, out, 1, nil); e != nil {
		tb.Fatal(e)
	}
	data, e := os.ReadFile(out)
	if e != nil {
		tb.Fatal(e)
	}
	return data
}

func faw4FuzzCatalogue() *faw4Catalogue {
	return &faw4Catalogue{
		Total:  10,
		Blocks: []faw4Block{{Stored: 10, Raw: 10, Codec: faw4CodecRaw}},
		Entries: []faw4Entry{{
			archiveEntry: archiveEntry{Name: "a.txt", Size: 10, SizeKnown: true, Modified: 1, DateKnown: true, Mode: 0644},
		}},
	}
}

func FuzzFAW4Catalogue(f *testing.F) {
	raw, e := encodeFAW4Catalogue(faw4FuzzCatalogue())
	if e != nil {
		f.Fatal(e)
	}
	f.Add(raw)
	f.Add(raw[:len(raw)/2])
	f.Add([]byte{})
	f.Add([]byte("FAW4CAT\x00"))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 2<<20 {
			t.Skip()
		}
		for _, bs := range []uint32{faw4BlockFast, faw4BlockMax} {
			for _, enc := range []bool{false, true} {
				cat, e := decodeFAW4Catalogue(data, bs, enc)
				if e == nil && cat != nil {
					var sum uint64
					for _, b := range cat.Blocks {
						if b.Raw > maxTotal-sum {
							t.Fatal("block raw sum overflow")
						}
						sum += b.Raw
					}
					if sum != cat.Total {
						t.Fatalf("decoded catalogue raw sum %d != total %d", sum, cat.Total)
					}
				}
			}
		}
	})
}

func FuzzFAW4Password(f *testing.F) {
	for _, s := range []string{"", "password", "пароль-🔒", strings.Repeat("x", faw4MaxPasswordLen)} {
		f.Add(s)
	}
	fh := faw4Header{Flags: faw4FlagEncrypted, BlockSize: faw4BlockFast, KDF: faw4KDFScrypt, ScryptLogN: 10, ScryptR: 1, ScryptP: 1}
	fh.Salt[0] = 1
	fh.BaseNonce[0] = 2
	raw := fh.build()
	f.Fuzz(func(t *testing.T, password string) {
		var h faw4Header
		if e := h.parse(raw); e != nil {
			t.Fatal(e)
		}
		c, e := newFAW4HeaderCipher(password, &h, h.BaseNonce)
		if e != nil {
			if len(password) == 0 || len(password) > faw4MaxPasswordLen {
				return
			}
			t.Fatalf("unexpected KDF error: %v", e)
		}
		sealed, e := c.sealFrame(raw, faw4FrameCatalogue, faw4CatalogueCounter, []byte("x"))
		if e != nil {
			t.Fatal(e)
		}
		plain, e := c.openFrame(raw, faw4FrameCatalogue, faw4CatalogueCounter, sealed)
		if e != nil || string(plain) != "x" {
			t.Fatalf("seal/open mismatch: %v", e)
		}
	})
}

func FuzzFAW4ReadArchive(f *testing.F) {
	seed := faw4FuzzArchiveSeed(f)
	f.Add(seed)
	f.Add(seed[:len(seed)/2])
	f.Add([]byte{})
	f.Add([]byte("FAWUSK\r\n\x04\x00\x10"))
	dir, _ := os.MkdirTemp("", "faw4-fuzz-")
	defer os.RemoveAll(dir)
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) < 8 || len(data) > 2<<20 {
			t.Skip()
		}
		p := filepath.Join(dir, "f.faw")
		if e := os.WriteFile(p, data, 0600); e != nil {
			t.Skip()
		}
		ctx := context.Background()
		_ = archiveNeedsPassword(p)
		_, _ = scanArchive(ctx, p, nil)
		src, e := openFAW4Source(p)
		if e != nil {
			return
		}
		pr, pe := readFAW4Parsed(ctx, src, "")
		src.Close()
		if pe != nil || pr == nil || len(data) > 64<<10 {
			return
		}
		out := filepath.Join(dir, "out")
		_ = walkFAW4(ctx, p, out, nil, nil)
		_ = os.RemoveAll(out)
	})
}

func TestFAW4FuzzSeeds(t *testing.T) {
	if len(faw4FuzzArchiveSeed(t)) == 0 {
		t.Fatal("empty archive seed")
	}
	if len(faw4FuzzRecoveryArchiveSeed(t)) == 0 {
		t.Fatal("empty recovery seed")
	}
	raw, e := encodeFAW4Catalogue(faw4FuzzCatalogue())
	if e != nil {
		t.Fatal(e)
	}
	if _, e := decodeFAW4Catalogue(raw, faw4BlockFast, false); e != nil {
		t.Fatal(e)
	}
}

func FuzzFAW4RecoveryRecord(f *testing.F) {
	seed := faw4FuzzRecoveryArchiveSeed(f)
	f.Add(seed)
	f.Add(seed[:len(seed)/2])
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) < faw4HeaderSize+faw4TrailerSize || len(data) > 2<<20 {
			t.Skip()
		}
		var tr faw4Trailer
		if e := tr.parse(data[len(data)-faw4TrailerSize:]); e != nil {
			return
		}
		total := uint64(len(data))
		if tr.RecoveryStored == 0 || tr.RecoveryOffset == 0 {
			return
		}
		if tr.RecoveryOffset > total || tr.RecoveryStored > total || tr.RecoveryOffset+tr.RecoveryStored != total-faw4TrailerSize {
			return
		}
		info, e := parseFAW4Recovery(bytes.NewReader(data), tr.RecoveryOffset, tr.RecoveryStored, total)
		if e == nil && info != nil {
			if len(info.Stripes) == 0 {
				t.Fatal("recovery parsed with zero stripes")
			}
		}
	})
}

func FuzzFAW4NamesPaths(f *testing.F) {
	for _, s := range [][2]string{{"a.txt", ""}, {"dir/file", "sub/target"}, {"../x", "/etc/passwd"}, {"CON", `a\b`}, {"a.faw.001", ".."}} {
		f.Add(s[0], s[1])
	}
	f.Fuzz(func(t *testing.T, name, target string) {
		if len(name) > 4096 || len(target) > 8192 {
			t.Skip()
		}
		_, _ = safeName(name)
		if nt, e := normalizeFAW4LinkTarget(target); e == nil {
			_ = validateFAW4SymlinkTarget(name, nt)
		}
		_, _, _ = faw4VolumeSuffix(name)
	})
}

func FuzzFAW4KDFParams(f *testing.F) {
	f.Add(byte(15), byte(8), byte(1), byte(0))
	f.Add(byte(10), byte(1), byte(1), byte(0))
	f.Add(byte(20), byte(32), byte(8), byte(32))
	f.Fuzz(func(t *testing.T, logN, r, p, extra byte) {
		_ = faw4ValidateScryptParams(logN, r, p)
		lg := 4 + int(logN)%7
		rr := 1 + int(r)%2
		pp := 1 + int(p)%2
		dk := 16 + int(extra)%49
		key, e := faw4ScryptKey("fuzz-password", []byte("fuzz-salt"), lg, rr, pp, dk)
		if e != nil || len(key) != dk {
			t.Fatalf("scrypt lg=%d r=%d p=%d dk=%d: len=%d err=%v", lg, rr, pp, dk, len(key), e)
		}
	})
}

func faw4FuzzRecoveryArchiveSeed(tb testing.TB) []byte {
	dir, e := os.MkdirTemp("", "faw4-fuzz-rec-")
	if e != nil {
		tb.Fatal(e)
	}
	defer os.RemoveAll(dir)
	src := filepath.Join(dir, "src")
	os.MkdirAll(src, 0700)
	os.WriteFile(filepath.Join(src, "r.bin"), []byte(strings.Repeat("recovery fuzz seed\n", 40)), 0600)
	out := filepath.Join(dir, "rec.faw")
	ctx := withFAW4Options(context.Background(), faw4Options{Codec: "zstd", RecoveryPercent: 5, NoSync: true})
	if e := packFAW4(ctx, []string{src}, out, 1, nil); e != nil {
		tb.Fatal(e)
	}
	data, e := os.ReadFile(out)
	if e != nil {
		tb.Fatal(e)
	}
	return data
}
