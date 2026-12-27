package faw4

import (
	"context"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFAW4ScryptRFC7914Vectors(t *testing.T) {
	cases := []struct {
		name     string
		password string
		salt     string
		logN     int
		r, p     int
		wantHex  string
	}{
		{
			name: "rfc7914-vector1", password: "", salt: "", logN: 4, r: 1, p: 1,
			wantHex: "77d6576238657b203b19ca42c18a0497f16b4844e3074ae8dfdffa3fede21442fcd0069ded0948f8326a753a0fc81f17e8d3e0fb2e0d3628cf35e20c38d18906",
		},
		{
			name: "rfc7914-vector2", password: "password", salt: "NaCl", logN: 10, r: 8, p: 16,
			wantHex: "fdbabe1c9d3472007856e7190d01e9fe7c6ad7cbc8237830e77376634b3731622eaf30d92e22a3886ff109279d9830dac727afb94a83ee6d8360cbdfa2cc0640",
		},
		{
			name: "rfc7914-vector3", password: "pleaseletmein", salt: "SodiumChloride", logN: 14, r: 8, p: 1,
			wantHex: "7023bdcb3afd7348461c06cd81fd38ebfda8fbba904f8e3ea9b543f6545da1f2d5432955613f0fcf62d49705242a9af9e61e85dc0d651e40dfcf017b45575887",
		},
	}
	for _, tc := range cases {
		got, e := faw4ScryptKey(tc.password, []byte(tc.salt), tc.logN, tc.r, tc.p, 64)
		if e != nil {
			t.Fatalf("%s: %v", tc.name, e)
		}
		if hex.EncodeToString(got) != tc.wantHex {
			t.Fatalf("%s mismatch:\n got %s\nwant %s", tc.name, hex.EncodeToString(got), tc.wantHex)
		}
	}
}

func TestFAW4ScryptHeaderAndCompat(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	os.MkdirAll(src, 0700)
	content := []byte("scrypt-header-test-content")
	os.WriteFile(filepath.Join(src, "a.txt"), content, 0600)

	packOne := func(name string, opts faw4Options) (string, []byte) {
		out := filepath.Join(root, name)
		opts.Codec = "zstd"
		ctx := withFAW4Options(context.Background(), opts)
		if e := packFAW4(ctx, []string{src}, out, 1, nil); e != nil {
			t.Fatalf("%s: %v", name, e)
		}
		raw, e := os.ReadFile(out)
		if e != nil {
			t.Fatal(e)
		}
		return out, raw
	}
	unpackCheck := func(out string, pw string) {
		ctx := withFAW4Options(context.Background(), faw4Options{Password: pw})
		dest := filepath.Join(root, "dest-"+filepath.Base(out))
		if e := unpack(ctx, out, dest, nil); e != nil {
			t.Fatalf("unpack %s: %v", out, e)
		}
		got, e := os.ReadFile(filepath.Join(dest, "src", "a.txt"))
		if e != nil || string(got) != string(content) {
			t.Fatalf("content mismatch: %v %q", e, got)
		}
	}

	outScrypt, rawScrypt := packOne("scrypt.faw", faw4Options{Password: "pw-scrypt"})
	var h faw4Header
	if e := h.parse(rawScrypt[:faw4HeaderSize]); e != nil {
		t.Fatal(e)
	}
	if h.KDF != faw4KDFScrypt || h.ScryptLogN != 15 || h.ScryptR != 8 || h.ScryptP != 1 || h.KDFIterations != 0 {
		t.Fatalf("default scrypt header mismatch: %+v", h)
	}
	unpackCheck(outScrypt, "pw-scrypt")
	wrong := withFAW4Options(context.Background(), faw4Options{Password: "bad"})
	if _, e := scanArchive(wrong, outScrypt, nil); !errors.Is(e, errWrongArchivePassword) {
		t.Fatalf("wrong password: %v", e)
	}
	// Tamper with encrypted block/catalogue bytes.
	bad := append([]byte(nil), rawScrypt...)
	bad[len(bad)-200] ^= 0x55
	badOut := filepath.Join(root, "scrypt-bad.faw")
	os.WriteFile(badOut, bad, 0600)
	if _, e := scanArchive(withFAW4Options(context.Background(), faw4Options{Password: "pw-scrypt"}), badOut, nil); e == nil {
		t.Fatal("tampered scrypt archive scanned successfully")
	}
	outPBK, rawPBK := packOne("pbkdf2.faw", faw4Options{Password: "pw-pbk", KDF: "pbkdf2", NoSync: true})
	if e := h.parse(rawPBK[:faw4HeaderSize]); e != nil {
		t.Fatal(e)
	}
	if h.KDF != faw4KDFPBKDF2 || h.KDFIterations != faw4KDFIterations || h.ScryptLogN != 0 || h.ScryptR != 0 || h.ScryptP != 0 {
		t.Fatalf("explicit pbkdf2 header mismatch: %+v", h)
	}
	unpackCheck(outPBK, "pw-pbk")
	outLegacy, rawLegacy := packOne("legacy.faw", faw4Options{Password: "pw-legacy", KDF: "legacy", NoSync: true})
	if rawLegacy[faw4HeaderKDFOffset] != 0 || rawLegacy[49] != 0 || rawLegacy[50] != 0 || rawLegacy[51] != 0 {
		t.Fatalf("legacy header KDF bytes not zero: % x", rawLegacy[48:52])
	}
	if e := h.parse(rawLegacy[:faw4HeaderSize]); e != nil || h.KDF != faw4KDFLegacy || h.KDFIterations != faw4KDFIterations {
		t.Fatalf("legacy header parse: %+v err=%v", h, e)
	}
	unpackCheck(outLegacy, "pw-legacy")
	if e := packFAW4(withFAW4Options(context.Background(), faw4Options{Password: "x", KDF: "argon2"}), []string{src}, filepath.Join(root, "badkdf.faw"), 1, nil); e == nil {
		t.Fatal("unknown KDF accepted")
	}
	base := faw4Header{Flags: faw4FlagEncrypted, CodecHint: 1, BlockSize: faw4BlockFast, KDF: faw4KDFScrypt,
		ScryptLogN: faw4ScryptLogN, ScryptR: faw4ScryptR, ScryptP: faw4ScryptP}
	base.Salt[0], base.BaseNonce[0] = 1, 2
	if e := h.parse(base.build()); e != nil {
		t.Fatalf("valid scrypt header: %v", e)
	}
	validCases := []func(*faw4Header){
		func(x *faw4Header) {
			x.KDF = faw4KDFPBKDF2
			x.ScryptLogN, x.ScryptR, x.ScryptP = 0, 0, 0
			x.KDFIterations = faw4KDFIterations
		},
		func(x *faw4Header) {
			x.KDF = faw4KDFLegacy
			x.ScryptLogN, x.ScryptR, x.ScryptP = 0, 0, 0
			x.KDFIterations = 1000
		},
		func(x *faw4Header) { x.ScryptLogN = 14 },
	}
	for i, mut := range validCases {
		x := base
		mut(&x)
		if e := h.parse(x.build()); e != nil {
			t.Fatalf("valid header case %d: %v", i, e)
		}
	}
	badCases := []func(*faw4Header){
		func(x *faw4Header) { x.KDF = 3 },
		func(x *faw4Header) { x.ScryptLogN = 9 },
		func(x *faw4Header) { x.ScryptLogN = 21 },
		func(x *faw4Header) { x.ScryptR = 0 },
		func(x *faw4Header) { x.ScryptR = 33 },
		func(x *faw4Header) { x.ScryptP = 0 },
		func(x *faw4Header) { x.ScryptP = 9 },
		func(x *faw4Header) { x.ScryptLogN, x.ScryptR = 20, 2 },
		func(x *faw4Header) { x.ScryptLogN, x.ScryptR, x.ScryptP = 20, 1, 8 },
		func(x *faw4Header) { x.KDFIterations = 1000 },
		func(x *faw4Header) { x.KDF = faw4KDFPBKDF2; x.KDFIterations = 600000 },
		func(x *faw4Header) {
			x.KDF = faw4KDFLegacy
			x.ScryptLogN, x.ScryptR, x.ScryptP = 0, 0, 0
			x.KDFIterations = 999
		},
		func(x *faw4Header) {
			x.KDF = faw4KDFPBKDF2
			x.ScryptLogN = 0
			x.ScryptR = 0
			x.ScryptP = 0
			x.KDFIterations = 600000
			x.Salt = [16]byte{}
		},
		func(x *faw4Header) { x.Flags &^= faw4FlagEncrypted },
	}
	for i, mut := range badCases {
		x := base
		mut(&x)
		if e := h.parse(x.build()); e == nil {
			t.Fatalf("malformed header case %d accepted", i)
		}
	}
}

func TestFAW4DurabilityFsyncAndPublishHooks(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	os.MkdirAll(src, 0700)
	data := make([]byte, 200<<10)
	for i := range data {
		data[i] = byte(i*17 + i>>4)
	}
	os.WriteFile(filepath.Join(src, "data.bin"), data, 0600)
	ctxNo := withFAW4Options(context.Background(), faw4Options{Codec: "zstd", NoSync: true})
	// Default (sync) pack reports archive sync through the hook.
	var kinds []string
	faw4TestSyncHook = func(kind, path string) error { kinds = append(kinds, kind); return nil }
	defer func() { faw4TestSyncHook = nil; faw4TestArchivePublishHook = nil }()
	out := filepath.Join(root, "sync.faw")
	if e := packFAW4(withFAW4Options(context.Background(), faw4Options{Codec: "zstd"}), []string{src}, out, 1, nil); e != nil {
		t.Fatal(e)
	}
	if len(kinds) == 0 || kinds[0] != "archive" {
		t.Fatalf("archive fsync not called: %v", kinds)
	}
	if _, e := os.Stat(out); e != nil {
		t.Fatal("synced output missing")
	}
	// Sync error aborts pack and cleans temp/output.
	boom := errors.New("injected sync failure")
	faw4TestSyncHook = func(kind, path string) error { return boom }
	out2 := filepath.Join(root, "syncerr.faw")
	if e := packFAW4(withFAW4Options(context.Background(), faw4Options{Codec: "zstd"}), []string{src}, out2, 1, nil); !errors.Is(e, boom) {
		t.Fatalf("sync error not propagated: %v", e)
	}
	if _, e := os.Stat(out2); e == nil {
		t.Fatal("output exists after sync error")
	}
	// NoSync bypasses fsync/hook.
	callsBefore := len(kinds)
	if e := packFAW4(ctxNo, []string{src}, filepath.Join(root, "nosync.faw"), 1, nil); e != nil {
		t.Fatalf("NoSync pack with failing sync hook: %v", e)
	}
	if len(kinds) != callsBefore {
		t.Fatal("sync hook was called in NoSync mode")
	}
	// Volume sync error and archive publish error roll back/clean up.
	faw4TestSyncHook = func(kind, path string) error {
		if kind == "volume" {
			return boom
		}
		return nil
	}
	volOut := filepath.Join(root, "vol.faw")
	volCtx := withFAW4Options(context.Background(), faw4Options{Codec: "zstd", VolumeSize: 32 << 10})
	if e := packFAW4(volCtx, []string{src}, volOut, 1, nil); !errors.Is(e, boom) {
		t.Fatalf("volume sync error not propagated: %v", e)
	}
	if m, _ := filepath.Glob(filepath.Join(root, "vol.faw*")); len(m) != 0 {
		t.Fatalf("volume outputs left after sync error: %v", m)
	}
	if m, _ := filepath.Glob(filepath.Join(root, ".fawusk-*")); len(m) != 0 {
		t.Fatalf("temps left after volume sync error: %v", m)
	}
	faw4TestSyncHook = nil
	faw4TestArchivePublishHook = func() error { return boom }
	if e := packFAW4(withFAW4Options(context.Background(), faw4Options{Codec: "zstd"}), []string{src}, filepath.Join(root, "pub.faw"), 1, nil); !errors.Is(e, boom) {
		t.Fatalf("archive publish hook: %v", e)
	}
	if _, e := os.Stat(filepath.Join(root, "pub.faw")); e == nil {
		t.Fatal("output exists after publish error")
	}
	if m, _ := filepath.Glob(filepath.Join(root, ".fawusk-*")); len(m) != 0 {
		t.Fatalf("temps left after publish error: %v", m)
	}
	faw4TestArchivePublishHook = nil
	if e := packFAW4(volCtx, []string{src}, volOut, 1, nil); e != nil {
		t.Fatal(e)
	}
}

func TestFAW4RepairLockAndStaleCleanup(t *testing.T) {
	root := t.TempDir()
	lockPath := filepath.Join(root, "arc.faw.fawusk-repair.lock")
	unlock, e := faw4AcquireFileLock(lockPath, 200*time.Millisecond)
	if e != nil {
		t.Fatal(e)
	}
	if _, e := faw4AcquireFileLock(lockPath, 40*time.Millisecond); !errors.Is(e, errFAW4RepairBusy) {
		t.Fatalf("second lock should be busy, got %v", e)
	}
	unlock()
	unlock2, e := faw4AcquireFileLock(lockPath, 200*time.Millisecond)
	if e != nil {
		t.Fatalf("relock failed: %v", e)
	}
	unlock2()

	old := time.Now().Add(-48 * time.Hour)
	staleStage := filepath.Join(root, ".fawusk-unpack-old")
	freshStage := filepath.Join(root, ".fawusk-unpack-fresh")
	os.MkdirAll(staleStage, 0700)
	os.WriteFile(filepath.Join(staleStage, "junk.bin"), []byte("old"), 0600)
	os.MkdirAll(freshStage, 0700)
	os.WriteFile(filepath.Join(freshStage, "active.bin"), []byte("new"), 0600)
	os.Chtimes(filepath.Join(staleStage, "junk.bin"), old, old)
	os.Chtimes(staleStage, old, old)
	staleTmp := filepath.Join(root, ".fawusk-old.tmp")
	freshTmp := filepath.Join(root, ".fawusk-fresh.tmp")
	os.WriteFile(staleTmp, []byte("x"), 0600)
	os.WriteFile(freshTmp, []byte("y"), 0600)
	os.Chtimes(staleTmp, old, old)
	keepOld := filepath.Join(root, ".fawusk-keep.txt")
	os.WriteFile(keepOld, []byte("k"), 0600)
	os.Chtimes(keepOld, old, old)
	os.Chtimes(lockPath, old, old)
	faw4CleanupStaleTemp(root)
	if _, e := os.Stat(staleStage); e == nil {
		t.Fatal("stale stage not cleaned")
	}
	if _, e := os.Stat(staleTmp); e == nil {
		t.Fatal("stale temp file not cleaned")
	}
	for _, p := range []string{freshStage, freshTmp, keepOld, lockPath} {
		if _, e := os.Stat(p); e != nil {
			t.Fatalf("cleanup removed non-stale/foreign path %s: %v", p, e)
		}
	}
}

func TestFAW4StaleCleanupIntegration(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	os.MkdirAll(src, 0700)
	os.WriteFile(filepath.Join(src, "f.bin"), []byte("data-data-data"), 0600)
	old := time.Now().Add(-48 * time.Hour)
	oldTmp := filepath.Join(root, ".fawusk-ancient.tmp")
	os.WriteFile(oldTmp, []byte("x"), 0600)
	os.Chtimes(oldTmp, old, old)
	out := filepath.Join(root, "a.faw")
	ctx := withFAW4Options(context.Background(), faw4Options{Codec: "zstd", NoSync: true})
	if e := packFAW4(ctx, []string{src}, out, 1, nil); e != nil {
		t.Fatal(e)
	}
	if _, e := os.Stat(oldTmp); e == nil {
		t.Fatal("pack did not clean stale temp")
	}
	oldStage := filepath.Join(root, ".fawusk-unpack-ancient")
	os.MkdirAll(oldStage, 0700)
	os.Chtimes(oldStage, old, old)
	if e := unpack(ctx, out, filepath.Join(root, "dest"), nil); e != nil {
		t.Fatal(e)
	}
	if _, e := os.Stat(oldStage); e == nil {
		t.Fatal("unpack did not clean stale stage")
	}
}
