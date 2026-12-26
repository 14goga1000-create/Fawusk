package av

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
)

func BenchmarkScanCleanText64MiB(b *testing.B) {
	b.StopTimer()
	line := "ordinary documentation line 0123456789\n"
	data := []byte(strings.Repeat(line, (64<<20)/len(line)))
	b.StartTimer()
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	ctx := context.Background()
	for i := 0; i < b.N; i++ {
		if _, err := Scan(ctx, Input{Name: "doc.txt", Data: data}, Options{}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkScanStreamCleanText64MiB(b *testing.B) {
	b.StopTimer()
	line := "ordinary documentation line 0123456789\n"
	data := []byte(strings.Repeat(line, (64<<20)/len(line)))
	b.StartTimer()
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	ctx := context.Background()
	eng := NewEngine(Options{})
	for i := 0; i < b.N; i++ {
		rd := &avBenchReader{data: data}
		if _, err := eng.ScanReader(ctx, InputReader{Name: "doc.txt", Reader: rd, Size: int64(len(data))}); err != nil {
			b.Fatal(err)
		}
	}
}

type avBenchReader struct {
	data []byte
	pos  int
}

func (r *avBenchReader) Read(p []byte) (int, error) {
	if r.pos >= len(r.data) {
		return 0, io.EOF
	}
	n := copy(p, r.data[r.pos:])
	r.pos += n
	return n, nil
}

func BenchmarkScanSuspiciousLNK(b *testing.B) {
	lnk := avTestSuspiciousLNK()
	b.ReportAllocs()
	b.SetBytes(int64(len(lnk)))
	ctx := context.Background()
	for i := 0; i < b.N; i++ {
		if _, err := Scan(ctx, Input{Name: "cmd.lnk", Data: lnk}, Options{}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkScanCleanDocx(b *testing.B) {
	b.StopTimer()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("word/document.xml")
	_, _ = w.Write([]byte(`<w:document><w:body><w:p><w:r><w:t>clean</w:t></w:r></w:p></w:body></w:document>`))
	_ = zw.Close()
	data := buf.Bytes()
	b.StartTimer()
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	ctx := context.Background()
	for i := 0; i < b.N; i++ {
		if _, err := Scan(ctx, Input{Name: "letter.docx", Data: data}, Options{}); err != nil {
			b.Fatal(err)
		}
	}
}
