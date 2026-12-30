package faw5

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestRecoveryDuplicateHeaderMetaCorruptionRejected(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "a.txt"), bytes.Repeat([]byte("recovery-check"), 4096), 0o644); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if _, err := Pack(&buf, []string{src}, Options{Codec: CodecStore, RecoveryPercent: 5}); err != nil {
		t.Fatal(err)
	}
	good := append([]byte(nil), buf.Bytes()...)
	f := good[len(good)-recoveryFooterSize:]
	if string(f[:8]) != string(recoveryFooterMagic[:]) {
		t.Fatalf("missing recovery footer")
	}
	mainSize := binary.LittleEndian.Uint64(f[12:20])
	dupHdrOff := binary.LittleEndian.Uint64(f[20:28])
	dupMetaOff := binary.LittleEndian.Uint64(f[28:36])
	recStart := int64(len(good)-recoveryFooterSize) - int64(mainSize)
	cases := []struct {
		name string
		off  int64
	}{
		{"duplicate header", recStart + int64(dupHdrOff) + 12},
		{"duplicate metadata", recStart + int64(dupMetaOff) + 7},
	}
	for _, tc := range cases {
		bad := append([]byte(nil), good...)
		bad[tc.off] ^= 0xff
		if _, err := OpenReaderAt(bytes.NewReader(bad), int64(len(bad)), OpenOptions{}); !errors.Is(err, ErrCorrupt) {
			t.Fatalf("%s corruption: err=%v, want ErrCorrupt", tc.name, err)
		}
	}
	a, err := OpenReaderAt(bytes.NewReader(good), int64(len(good)), OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Verify(); err != nil {
		t.Fatal(err)
	}
	a.Close()
}
