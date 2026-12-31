package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestWebEncryptedZipRead(t *testing.T) {
	for _, name := range []string{"enc_zipcrypto.zip", "enc_aes256.zip"} {
		abs, err := filepath.Abs(filepath.Join("..", "fawusk-cli", "testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		ctx := withFAW4Options(context.Background(), faw4Options{Password: "pw"})
		entries, err := scanArchive(ctx, abs, nil)
		if err != nil {
			t.Fatalf("%s scan: %v", name, err)
		}
		if len(entries) != 1 || entries[0].Name != "secret.txt" {
			t.Fatalf("%s entries = %+v", name, entries)
		}
		dest := filepath.Join(t.TempDir(), "out")
		if err := walkLegacy(ctx, abs, dest, nil, nil); err != nil {
			t.Fatalf("%s extract: %v", name, err)
		}
		got, err := os.ReadFile(filepath.Join(dest, "secret.txt"))
		if err != nil || string(got) != "encrypted zip payload for CLI\n" {
			t.Fatalf("%s content=%q err=%v", name, got, err)
		}
		badCtx := withFAW4Options(context.Background(), faw4Options{Password: "bad"})
		if err := walkLegacy(badCtx, abs, filepath.Join(t.TempDir(), "bad"), nil, nil); err == nil {
			t.Fatalf("%s wrong password succeeded", name)
		}
	}
}
