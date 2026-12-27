package archive

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	faweng "engine/v2/internal/faweng"
)

func TestTruncationAndCorruption(t *testing.T) {
	root := testTree(t)
	opts := Options{Engine: faweng.Options{BlockSize: 64 << 10, Workers: 2, Level: faweng.LevelFast}}
	data := packTestArchive(t, []string{root}, opts)
	ap := filepath.Join(t.TempDir(), "a.faw")
	if err := os.WriteFile(ap, data, 0o644); err != nil {
		t.Fatal(err)
	}
	a, err := Open(ap)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Verify(); err != nil {
		t.Fatalf("Verify: %v", err)
	}
	_ = a.Close()
	for _, n := range []int{0, 1, 31, 32, len(data) / 2, len(data) - 56, len(data) - 1} {
		if n <= 0 || n >= len(data) {
			continue
		}
		if _, err := OpenReaderAt(bytes.NewReader(data[:n]), int64(n)); err == nil {
			t.Fatalf("truncation %d accepted", n)
		}
	}
	fb := data[len(data)-FooterSize:]
	ft, err := parseFooter(fb)
	if err != nil {
		t.Fatal(err)
	}
	payloadFlip := HeaderSize + 20
	if ft.payloadLength <= 21 {
		payloadFlip = HeaderSize
	}
	indexFlip := int(ft.indexOffset) + int(ft.indexLength)/2
	for _, pos := range []int{0, HeaderSize - 1, indexFlip, int(ft.indexOffset), len(data) - FooterSize, len(data) - 1} {
		bad := append([]byte(nil), data...)
		bad[pos] ^= 0x5a
		if _, err := OpenReaderAt(bytes.NewReader(bad), int64(len(bad))); err == nil {
			t.Fatalf("corruption at %d accepted", pos)
		}
	}
	bad := append([]byte(nil), data...)
	bad[payloadFlip] ^= 0x5a
	pa, err := OpenReaderAt(bytes.NewReader(bad), int64(len(bad)))
	if err == nil {
		if verr := pa.Verify(); verr == nil {
			t.Fatalf("payload corruption not detected by Verify")
		}
	}
}
