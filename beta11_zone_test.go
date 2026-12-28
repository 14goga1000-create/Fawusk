package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestZoneBeta11ELFPhdrOverflowNoPanic(t *testing.T) {
	b := make([]byte, 64)
	copy(b, "\x7fELF")
	b[4] = 2
	b[5] = 1
	b[6] = 1
	binary.LittleEndian.PutUint16(b[16:18], 2)
	binary.LittleEndian.PutUint16(b[18:20], 62)
	binary.LittleEndian.PutUint32(b[20:24], 1)
	binary.LittleEndian.PutUint64(b[32:40], 0xfffffffffffffff0)
	binary.LittleEndian.PutUint16(b[52:54], 64)
	binary.LittleEndian.PutUint16(b[54:56], 56)
	binary.LittleEndian.PutUint16(b[56:58], 1)
	a := newRuntimeAV(context.Background(), nil)
	a.analyze("bad.elf", b, true, 0, nil, nil)
}

func TestZoneBeta11ELFInterpOverflowNoPanic(t *testing.T) {
	b := make([]byte, 128)
	copy(b, "\x7fELF")
	b[4] = 2
	b[5] = 1
	b[6] = 1
	binary.LittleEndian.PutUint16(b[16:18], 2)
	binary.LittleEndian.PutUint16(b[18:20], 62)
	binary.LittleEndian.PutUint32(b[20:24], 1)
	binary.LittleEndian.PutUint64(b[32:40], 64)
	binary.LittleEndian.PutUint16(b[52:54], 64)
	binary.LittleEndian.PutUint16(b[54:56], 56)
	binary.LittleEndian.PutUint16(b[56:58], 1)
	ph := b[64:120]
	binary.LittleEndian.PutUint32(ph[0:4], 3)
	binary.LittleEndian.PutUint64(ph[8:16], 64)
	binary.LittleEndian.PutUint64(ph[32:40], 0xfffffffffffffff0)
	a := newRuntimeAV(context.Background(), nil)
	a.analyze("bad.elf", b, true, 0, nil, nil)
}

func TestZoneBeta11CFBChainBounded(t *testing.T) {
	const ss = 4096
	const sectors = 16
	data := make([]byte, ss*(sectors+1))
	copy(data, []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1})
	binary.LittleEndian.PutUint16(data[30:32], 12)
	binary.LittleEndian.PutUint16(data[32:34], 6)
	binary.LittleEndian.PutUint32(data[44:48], 12)
	binary.LittleEndian.PutUint32(data[48:52], 12)
	binary.LittleEndian.PutUint32(data[56:60], 4096)
	binary.LittleEndian.PutUint32(data[60:64], 0xfffffffe)
	binary.LittleEndian.PutUint32(data[64:68], 0)
	binary.LittleEndian.PutUint32(data[68:72], 0xfffffffe)
	binary.LittleEndian.PutUint32(data[72:76], 0)
	sec := func(id int) []byte {
		off := (id + 1) * ss
		return data[off : off+ss]
	}
	for i := 0; i < 12; i++ {
		binary.LittleEndian.PutUint32(data[76+i*4:80+i*4], uint32(i))
		fat := sec(i)
		for j := 0; j < ss/4; j++ {
			binary.LittleEndian.PutUint32(fat[j*4:j*4+4], 0xfffffffe)
		}
	}
	binary.LittleEndian.PutUint32(sec(0)[13*4:13*4+4], 13)
	dir := sec(12)
	dir[66] = 5
	binary.LittleEndian.PutUint32(dir[116:120], 13)
	binary.LittleEndian.PutUint64(dir[120:128], ^uint64(0))
	c, ok := avV2CFBOpen(data)
	if !ok || c == nil {
		t.Fatal("valid crafted CFB rejected")
	}
	if len(c.miniData) > len(data) {
		t.Fatalf("mini chain expanded to %d bytes from %d-byte input", len(c.miniData), len(data))
	}
}

func TestZoneBeta11PackOutputNameDotfile(t *testing.T) {
	dir := t.TempDir()
	dot := filepath.Join(dir, ".env")
	if e := os.WriteFile(dot, []byte("X=1"), 0600); e != nil {
		t.Fatal(e)
	}
	got := packOutputName([]string{dot}, dot, "faw")
	want := filepath.Join(dir, ".env.faw")
	if got != want {
		t.Fatalf("dotfile output name: got %q want %q", got, want)
	}
}

func TestZoneBeta11FormatChoicesComplete(t *testing.T) {
	want := []string{"faw4", "faw4-zstd", "faw4-lzma2", "faw3", "faw2", "faw1", "zip"}
	if len(archiveFormatChoices) != len(want) {
		t.Fatalf("format choices: got %d want %d", len(archiveFormatChoices), len(want))
	}
	for i, code := range want {
		if archiveFormatChoices[i].code != code {
			t.Fatalf("format %d: got %q want %q", i, archiveFormatChoices[i].code, code)
		}
	}
	labels := archiveFormatLabels()
	if len(labels) != len(archiveFormatChoices) {
		t.Fatalf("labels: got %d want %d", len(labels), len(archiveFormatChoices))
	}
	for i, c := range archiveFormatChoices {
		if labels[i] == "" || labels[i] != tr(c.key) {
			t.Fatalf("label %d mismatch: %q", i, labels[i])
		}
		en, ok := englishText[c.key]
		if !ok || en == "" {
			t.Fatalf("format label %q has no English translation", c.key)
		}
	}
}

func TestZoneBeta11Base64LargeBlobStage(t *testing.T) {
	plain := bytes.Repeat([]byte("alert(1);"), 260000)
	enc := base64.StdEncoding.EncodeToString(plain)
	flags := make([]bool, siCount)
	flags[siBase64] = true
	stages, n, total, _ := avV2ExtractStages([]byte(enc), ".js", flags)
	if n == 0 || len(stages) == 0 {
		t.Fatalf("large base64 blob was dropped: n=%d total=%d", n, total)
	}
	if len(stages[0].text) > avV2MaxStageBytes {
		t.Fatalf("stage exceeds limit: %d", len(stages[0].text))
	}
}
