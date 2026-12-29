package faw5

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func recoveryTree(t *testing.T) (string, []byte) {
	t.Helper()
	root := t.TempDir()
	data := testData(12000)
	writeTestFile(t, root, "bin.dat", data, 0644, time.Unix(1700000000, 0).UTC())
	return root, data
}

func packRecovery(t *testing.T, root string, pct int, password []byte) []byte {
	t.Helper()
	opts := DefaultOptions()
	opts.ChunkMin, opts.ChunkAvg, opts.ChunkMax = 256, 512, 1024
	opts.Codec = CodecStore
	opts.RecoveryPercent = pct
	opts.Password = password
	var buf bytes.Buffer
	if _, err := Pack(&buf, []string{root}, opts); err != nil {
		t.Fatalf("pack: %v", err)
	}
	return buf.Bytes()
}

func TestRecoveryRepairsOneChunk(t *testing.T) {
	root, data := recoveryTree(t)
	raw := packRecovery(t, root, 5, nil)
	a := openBytes(t, raw, OpenOptions{})
	if !a.HasRecovery() || a.RecoveryPercent() != 5 || len(a.chunks) < 2 {
		t.Fatalf("recovery=%v pct=%d chunks=%d", a.HasRecovery(), a.RecoveryPercent(), len(a.chunks))
	}
	bad := append([]byte(nil), raw...)
	off := a.payloadBase + int64(a.chunks[0].offset)
	bad[off+3] ^= 0x5a
	corrupt := openBytes(t, bad, OpenOptions{})
	if err := corrupt.Verify(); err == nil {
		t.Fatal("corrupted archive verified")
	}
	var out bytes.Buffer
	st, err := corrupt.Recover(&out)
	if err != nil {
		t.Fatalf("recover: %v", err)
	}
	if st.RepairedChunks != 1 || st.ParityBlocksUsed != 1 || st.MetadataRecovered {
		t.Fatalf("stats: %+v", st)
	}
	fixed := openBytes(t, out.Bytes(), OpenOptions{})
	if err := fixed.Verify(); err != nil {
		t.Fatalf("verify fixed: %v", err)
	}
	if !bytes.Equal(readEntry(t, fixed, filepath.Base(root)+"/bin.dat"), data) {
		t.Fatal("repaired content mismatch")
	}
}

func TestRecoveryTwoBadChunksFails(t *testing.T) {
	root, _ := recoveryTree(t)
	raw := packRecovery(t, root, 5, nil)
	a := openBytes(t, raw, OpenOptions{})
	bad := append([]byte(nil), raw...)
	bad[a.payloadBase+int64(a.chunks[0].offset)+1] ^= 1
	bad[a.payloadBase+int64(a.chunks[1].offset)+1] ^= 1
	corrupt := openBytes(t, bad, OpenOptions{})
	if _, err := corrupt.Recover(&bytes.Buffer{}); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("want ErrCorrupt, got %v", err)
	}
}

func TestRecoveryNoRecords(t *testing.T) {
	root, _ := recoveryTree(t)
	raw := packRecovery(t, root, 0, nil)
	a := openBytes(t, raw, OpenOptions{})
	if a.HasRecovery() || a.RecoveryPercent() != 0 {
		t.Fatal("unexpected recovery")
	}
	if _, err := a.Recover(&bytes.Buffer{}); !errors.Is(err, ErrNoRecovery) {
		t.Fatalf("want ErrNoRecovery, got %v", err)
	}
	p := filepath.Join(t.TempDir(), "plain.faw5")
	if err := os.WriteFile(p, raw, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := RecoverFile(p); !errors.Is(err, ErrNoRecovery) {
		t.Fatalf("RecoverFile: %v", err)
	}
}

func TestRecoveryMetadataFallbackFile(t *testing.T) {
	root, data := recoveryTree(t)
	raw := packRecovery(t, root, 5, nil)
	raw[0] ^= 0xff
	p := filepath.Join(t.TempDir(), "meta.faw5")
	if err := os.WriteFile(p, raw, 0644); err != nil {
		t.Fatal(err)
	}
	st, err := RecoverFile(p)
	if err != nil {
		t.Fatalf("RecoverFile: %v", err)
	}
	if !st.MetadataRecovered {
		t.Fatalf("stats: %+v", st)
	}
	a, err := Open(p, OpenOptions{})
	if err != nil {
		t.Fatalf("open fixed: %v", err)
	}
	defer a.Close()
	if err := a.Verify(); err != nil {
		t.Fatalf("verify fixed: %v", err)
	}
	if !bytes.Equal(readEntry(t, a, filepath.Base(root)+"/bin.dat"), data) {
		t.Fatal("content mismatch")
	}
}
