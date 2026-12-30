package main

import (
	"math/rand"
	"testing"
)

func TestV2ParsersDeterministicNoPanic(t *testing.T) {
	rng := rand.New(rand.NewSource(20261219))
	names := []string{"f.pdf", "f.docm", "f.doc", "f.exe", "f.elf", "f.ps1", "f.js", "f.sh"}
	for i := 0; i < 48; i++ {
		n := rng.Intn(4096)
		b := make([]byte, n)
		_, _ = rng.Read(b)
		name := names[i%len(names)]
		if i%4 == 0 && n >= 8 {
			switch name {
			case "f.pdf":
				copy(b, "%PDF-1.4\n")
			case "f.docm":
				copy(b, "PK\x03\x04")
			case "f.doc":
				copy(b, []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1})
			case "f.exe":
				copy(b, "MZ")
			case "f.elf":
				copy(b, "\x7fELF")
			case "f.ps1":
				copy(b, "iex ([Convert]::FromBase64String('")
			}
		}
		r := avScanBytes(t, name, b, nil)
		if len(r.Files) != 1 || r.Stats == nil || r.ReportVersion != 2 {
			t.Fatalf("iteration %d (%s): malformed v2 report %+v", i, name, r)
		}
	}
}
