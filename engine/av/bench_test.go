package av

import (
	"context"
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
