package sevenzip

import (
	"io"
	"path/filepath"
	"testing"
)

func TestSevenZipAESFixtures(t *testing.T) {
	for _, name := range []string{"7z_aes.7z", "7z_aes_headers.7z"} {
		path := filepath.Join("..", "..", "testdata", "encrypted", name)
		rc, err := OpenReaderOptions(path, Options{Password: "FawuskTest123"})
		if err != nil {
			t.Fatalf("%s open: %v", name, err)
		}
		if len(rc.File) != 1 || rc.File[0].Name != "hello.txt" {
			t.Fatalf("%s files=%+v", name, rc.File)
		}
		r, err := rc.File[0].Open()
		if err != nil {
			t.Fatalf("%s open file: %v", name, err)
		}
		got, err := io.ReadAll(r)
		r.Close()
		rc.Close()
		if err != nil || string(got) != "hello fawusk 7z aes fixture" {
			t.Fatalf("%s got=%q err=%v", name, got, err)
		}
		if _, err := OpenReaderOptions(path, Options{Password: "bad"}); err == nil {
			if rc2, _ := OpenReaderOptions(path, Options{Password: "bad"}); rc2 != nil {
				_, ferr := rc2.File[0].Open()
				rc2.Close()
				if ferr == nil {
					t.Fatalf("%s wrong password accepted", name)
				}
			}
		}
	}
}
