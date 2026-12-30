package main

import (
	"bytes"
	"testing"
)

func TestCustomAVFAWVolumeExtensionNotMismatch(t *testing.T) {
	if !avFAWVolumeName("internal/faw4/testdata/v1_volumes.faw.001") || !avFAWVolumeName("a/b/archive.FAW.00012") {
		t.Fatal("valid FAW volume names must be recognized")
	}
	for _, bad := range []string{"archive.faw", "archive.faw.01", "archive.faw.abc", "archive.001", "archive.zip.001"} {
		if avFAWVolumeName(bad) {
			t.Fatalf("%q must not count as FAW volume name", bad)
		}
	}
	hasMismatch := func(name string) bool {
		b := append(append([]byte{}, fawMagic[:]...), bytes.Repeat([]byte{0}, 256)...)
		r := avScanBytes(t, name, b, nil)
		for _, f := range r.Findings {
			if f.Rule == "FORMAT_EXTENSION_MISMATCH" {
				return true
			}
		}
		return false
	}
	if hasMismatch("v1_volumes.faw.001") {
		t.Fatal("FAW volume .faw.001 must not raise FORMAT_EXTENSION_MISMATCH")
	}
	if !hasMismatch("renamed.faw.txt") {
		t.Fatal("FAW content with unrelated extension must still raise FORMAT_EXTENSION_MISMATCH")
	}
}
