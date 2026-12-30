package main

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"
)

func zzBenchScan(b *testing.B, name string, data, db []byte) {
	b.Helper()
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		a := newAVRun(context.Background(), db, nil)
		w, e := a.file(name, 0)
		if e != nil {
			b.Fatal(e)
		}
		if _, e = w.Write(data); e != nil {
			b.Fatal(e)
		}
		if e = w.Close(); e != nil {
			b.Fatal(e)
		}
		r := a.finish()
		if r.Verdict == "" {
			b.Fatal("empty verdict")
		}
	}
}

func zzStressDB() []byte {
	var sb strings.Builder
	sb.WriteString(`{"version":1,"signatures":[`)
	for i := 0; i < 100; i++ {
		if i > 0 {
			sb.WriteByte(',')
		}
		fmt.Fprintf(&sb, `{"id":"Z%03d","type":"contains","pattern":"unlikely-marker-%03d-xyz","classification":"malware","description":"stress"}`, i, i)
	}
	sb.WriteString(`]}`)
	return []byte(sb.String())
}

func BenchmarkCustomAVCleanText64MiB(b *testing.B) {
	line := []byte("ordinary documentation line with no suspicious command or links at all\n")
	data := bytes.Repeat(line, (64<<20)/len(line)+1)[:64<<20]
	zzBenchScan(b, "clean.txt", data, nil)
}

func BenchmarkCustomAVCleanData64MiB(b *testing.B) {
	data := make([]byte, 64<<20)
	for i := range data {
		data[i] = byte(i*31 + 7)
	}
	data[0] = 0
	zzBenchScan(b, "clean.bin", data, nil)
}

func BenchmarkCustomAVCleanScript64MiB(b *testing.B) {
	line := []byte("echo building project $(date) && make all && echo done\n")
	data := bytes.Repeat(line, (64<<20)/len(line)+1)[:64<<20]
	zzBenchScan(b, "clean.sh", data, nil)
}

func BenchmarkCustomAVStressDBText64MiB(b *testing.B) {
	line := []byte("ordinary documentation line with no suspicious command or links at all\n")
	data := bytes.Repeat(line, (64<<20)/len(line)+1)[:64<<20]
	zzBenchScan(b, "clean.txt", data, zzStressDB())
}

func BenchmarkCustomAVSmallText(b *testing.B) {
	line := []byte("ordinary documentation line with no suspicious command or links at all\n")
	data := bytes.Repeat(line, 4096)
	zzScanSmall := func(b *testing.B) {
		b.SetBytes(int64(len(data)))
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			a := newAVRun(context.Background(), nil, nil)
			w, _ := a.file("clean.txt", 0)
			_, _ = w.Write(data)
			_ = w.Close()
			_ = a.finish()
		}
	}
	zzScanSmall(b)
}
