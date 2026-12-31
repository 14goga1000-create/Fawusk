package zip

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"testing"
)

func patchAESCompressedSize(t *testing.T, data []byte, size uint32) {
	t.Helper()
	binary.LittleEndian.PutUint32(data[18:22], size)
	cd := bytes.Index(data, []byte{0x50, 0x4b, 0x01, 0x02})
	if cd < 0 {
		t.Fatal("central directory header not found")
	}
	binary.LittleEndian.PutUint32(data[cd+20:cd+24], size)
}

func TestAESZipHugeCompressedSizeRejected(t *testing.T) {
	data := encZipStore(t, "one.txt", []byte("x"), "pw", true, 3)
	patchAESCompressedSize(t, data, 0xF0000000)
	if _, err := OpenBytesOptions(data, Options{}); !errors.Is(err, ErrEntryTooLarge) {
		t.Fatalf("huge compressed size err=%v, want ErrEntryTooLarge", err)
	}
	data2 := encZipStore(t, "one.txt", []byte("x"), "pw", true, 3)
	patchAESCompressedSize(t, data2, 2<<20)
	if _, err := OpenBytesOptions(data2, Options{MaxEntrySize: 1}); !errors.Is(err, ErrEntryTooLarge) {
		t.Fatalf("small MaxEntrySize compressed size err=%v, want ErrEntryTooLarge", err)
	}
}

func TestAESZipStreamingRoundTrip(t *testing.T) {
	plain := make([]byte, 100<<10)
	for i := range plain {
		plain[i] = byte(i*7 + i/251)
	}
	for _, strength := range []byte{1, 2, 3} {
		data := encZipStore(t, "big.bin", plain, "pw", true, strength)
		r, err := NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			t.Fatalf("strength %d: open: %v", strength, err)
		}
		rc, err := r.Files[0].OpenPassword("pw")
		if err != nil {
			t.Fatalf("strength %d: OpenPassword: %v", strength, err)
		}
		got, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatalf("strength %d: read: %v", strength, err)
		}
		if !bytes.Equal(got, plain) {
			t.Fatalf("strength %d: decrypted data mismatch", strength)
		}
	}
}
