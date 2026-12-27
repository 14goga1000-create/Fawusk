package facade

import (
	"bytes"
	"context"
	"engine/v2/archive"
	"engine/v2/av"
	faweng "engine/v2/internal/faweng"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestDetectFormat(t *testing.T) {
	cases := []struct {
		name string
		data []byte
		kind Kind
		cont bool
		arch bool
	}{
		{"fawarc", []byte("FAWARC01rest"), KindFAWARC, true, true},
		{"faweng", []byte("FAWENG01rest"), KindFAWENG, true, false},
		{"elf", []byte("\x7fELFxxxx"), KindELF, false, false},
		{"pdf", []byte("%PDF-1.7\n"), KindPDF, false, false},
		{"pe", []byte("MZ\x90\x00"), KindPE, false, false},
		{"ole2", []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1, 0}, KindOLE2, false, false},
		{"zip", []byte{'P', 'K', 3, 4, 0}, KindZIP, false, false},
		{"zipempty", []byte{'P', 'K', 5, 6, 0}, KindZIP, false, false},
		{"gzip", []byte{0x1f, 0x8b, 8, 0}, KindGZIP, false, false},
		{"text", []byte("hello world\n\t\f\b"), KindText, false, false},
		{"binary", []byte{0x00, 1, 2, 3}, KindBinary, false, false},
		{"ctrl", []byte{'a', 0x01, 'b'}, KindBinary, false, false},
		{"empty", nil, KindUnknown, false, false},
	}
	for _, tc := range cases {
		got := DetectFormat(tc.data)
		if got.Kind != tc.kind || got.Container != tc.cont || got.Archive != tc.arch || got.Name == "" {
			t.Fatalf("%s: got %+v want kind=%s container=%v archive=%v", tc.name, got, tc.kind, tc.cont, tc.arch)
		}
		if got.String() != got.Name {
			t.Fatalf("%s: String mismatch", tc.name)
		}
	}
}

func TestScanAndOptions(t *testing.T) {
	ctx := context.Background()
	eng := Default()
	in := av.Input{Name: "notes.txt", Data: []byte("ordinary clean text\n")}
	rep, err := eng.Scan(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if rep.ReportVersion != 2 || !rep.Complete {
		t.Fatalf("unexpected report: %+v", rep)
	}
	rep2, err := eng.ScanReader(ctx, av.InputReader{Name: "notes.txt", Reader: bytes.NewReader(in.Data), Size: int64(len(in.Data))})
	if err != nil {
		t.Fatal(err)
	}
	if rep2.State != rep.State || rep2.Complete != rep.Complete {
		t.Fatalf("ScanReader mismatch: %+v vs %+v", rep2, rep)
	}
	if eng.Config().AV.MaxBytes != 0 || eng.DetectFormat([]byte("hello")).Kind != KindText {
		t.Fatalf("config/detect mismatch")
	}
	limited := New(Config{AV: av.Options{MaxBytes: 4}})
	if _, err := limited.Scan(ctx, in); !errors.Is(err, av.ErrLimit) {
		t.Fatalf("MaxBytes error = %v, want ErrLimit", err)
	}
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := eng.Scan(cctx, in); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled Scan error = %v", err)
	}
	var nilEng *Engine
	if nilEng.Config().AV.MaxBytes != 0 {
		t.Fatalf("nil Config mismatch")
	}
}

func TestPackScanExtractFAWARC(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	src := filepath.Join(dir, "tree")
	if err := os.MkdirAll(filepath.Join(src, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	want := []byte("hello from facade archive\n")
	if err := os.WriteFile(filepath.Join(src, "sub", "hello.txt"), want, 0o644); err != nil {
		t.Fatal(err)
	}
	eng := Default()
	var buf bytes.Buffer
	if err := eng.Pack(&buf, []string{src}); err != nil {
		t.Fatal(err)
	}
	if info := DetectFormat(buf.Bytes()); info.Kind != KindFAWARC || !info.Container || !info.Archive {
		t.Fatalf("packed format = %+v", info)
	}
	archPath := filepath.Join(dir, "bundle.fawarc")
	if err := os.WriteFile(archPath, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := eng.ScanFAWARC(ctx, archPath)
	if err != nil {
		t.Fatal(err)
	}
	if rep.ContainerFormat != "FAWARC01" || !rep.Complete || rep.ReportVersion != 2 {
		t.Fatalf("ScanFAWARC report: %+v", rep)
	}
	repAuto, err := eng.ScanArchive(ctx, archPath)
	if err != nil {
		t.Fatal(err)
	}
	if repAuto.ContainerFormat != "FAWARC01" || !repAuto.Complete {
		t.Fatalf("ScanArchive dispatch report: %+v", repAuto)
	}
	dst := filepath.Join(dir, "out")
	if err := eng.Extract(ctx, archPath, dst, archive.ExtractOptions{}); err != nil {
		t.Fatal(err)
	}
	found := false
	err = filepath.Walk(dst, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if info.IsDir() || info.Name() != "hello.txt" {
			return nil
		}
		got, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("extracted mismatch: %q", got)
		}
		found = true
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !found {
		t.Fatalf("hello.txt not extracted under %s", dst)
	}
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if err := eng.Extract(cctx, archPath, filepath.Join(dir, "out2"), archive.ExtractOptions{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled Extract error = %v", err)
	}
}

func TestScanArchiveFAWENGAndRegular(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	var buf bytes.Buffer
	w, err := faweng.NewWriter(&buf, faweng.Options{Workers: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("clean container payload text\n")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if info := DetectFormat(buf.Bytes()); info.Kind != KindFAWENG || !info.Container || info.Archive {
		t.Fatalf("faweng format = %+v", info)
	}
	engPath := filepath.Join(dir, "payload.faweng")
	if err := os.WriteFile(engPath, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	eng := Default()
	rep, err := eng.ScanArchive(ctx, engPath)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Complete || rep.ReportVersion != 2 || rep.ContainerFormat == "" {
		t.Fatalf("ScanArchive FAWENG report: %+v", rep)
	}
	repDirect, err := eng.ScanFAWENG(ctx, engPath)
	if err != nil {
		t.Fatal(err)
	}
	if repDirect.ContainerFormat != rep.ContainerFormat || !repDirect.Complete {
		t.Fatalf("ScanFAWENG mismatch: %+v vs %+v", repDirect, rep)
	}
	plain := filepath.Join(dir, "plain.txt")
	if err := os.WriteFile(plain, []byte("plain clean text\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	repPlain, err := eng.ScanArchive(ctx, plain)
	if err != nil {
		t.Fatal(err)
	}
	if !repPlain.Complete || repPlain.ReportVersion != 2 {
		t.Fatalf("plain ScanArchive report: %+v", repPlain)
	}
	if _, err := eng.ScanArchive(ctx, dir); !errors.Is(err, ErrNotRegularFile) {
		t.Fatalf("directory ScanArchive error = %v", err)
	}
	if err := eng.Extract(ctx, dir, filepath.Join(dir, "x"), archive.ExtractOptions{}); !errors.Is(err, ErrNotRegularFile) {
		t.Fatalf("directory Extract error = %v", err)
	}
	if err := eng.Pack(nil, nil); err == nil {
		t.Fatalf("expected nil writer error")
	}
}
