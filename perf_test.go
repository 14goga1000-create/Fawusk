package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"testing"
	"time"
)

// TestPerfReportFAW2FAW3 is an opt-in measurement harness used to produce the
// alpha 0.12 FAW 2 vs FAW 3 comparison (docs/PERFORMANCE.md). It is not run in
// the normal test suite: set FAWUSK_PERF=1 and optionally FAWUSK_PERF_OUT.
func TestPerfReportFAW2FAW3(t *testing.T) {
	if os.Getenv("FAWUSK_PERF") != "1" {
		t.Skip("opt-in performance measurement: set FAWUSK_PERF=1")
	}
	root := t.TempDir()
	type result struct {
		PackSeconds   float64 `json:"pack_seconds"`
		UnpackSeconds float64 `json:"unpack_seconds"`
		ArchiveBytes  int64   `json:"archive_bytes"`
		PackMBs       float64 `json:"pack_mbs"`
		UnpackMBs     float64 `json:"unpack_mbs"`
		SizePercent   float64 `json:"size_percent"`
		Blocks        int     `json:"blocks"`
	}
	type dataset struct {
		Name     string `json:"name"`
		Label    string `json:"label"`
		Root     string `json:"-"`
		Files    int    `json:"files"`
		RawBytes int64  `json:"raw_bytes"`
		FAW2     result `json:"faw2"`
		FAW3     result `json:"faw3"`
	}
	docs := filepath.Join(root, "docs")
	mixed := filepath.Join(root, "mixed")
	genDocs(t, docs, 48<<20)
	genMixed(t, mixed, 64<<20)
	// Optional real source tree (for the notes, not the main chart).
	srcReal := os.Getenv("FAWUSK_PERF_REPO")
	var sets []dataset
	for _, d := range []struct{ name, label, path string }{
		{"documents", "Документы и текстовые данные", docs},
		{"mixed", "Смешанные данные (текст + бинарные файлы)", mixed},
	} {
		files, total := countFiles(t, d.path)
		sets = append(sets, dataset{Name: d.name, Label: d.label, Root: d.path, Files: files, RawBytes: total})
	}
	measure := func(src string, rawBytes int64, format string) result {
		// warm-up (file cache, codec pools), then 3 measured runs, median by pack+unpack time
		work := filepath.Join(root, "work-"+format)
		os.RemoveAll(work)
		os.MkdirAll(work, 0700)
		runs := make([]result, 0, 3)
		for i := 0; i < 4; i++ {
			out := filepath.Join(work, fmt.Sprintf("a%d.faw", i))
			t0 := time.Now()
			if e := pack(context.Background(), []string{src}, out, format, 1, nil); e != nil {
				t.Fatal(e)
			}
			packDur := time.Since(t0)
			dest := filepath.Join(work, fmt.Sprintf("out%d", i))
			t1 := time.Now()
			if e := unpack(context.Background(), out, dest, nil); e != nil {
				t.Fatal(e)
			}
			unpackDur := time.Since(t1)
			st, _ := os.Stat(out)
			res := result{PackSeconds: packDur.Seconds(), UnpackSeconds: unpackDur.Seconds(), ArchiveBytes: st.Size()}
			res.PackMBs = float64(rawBytes) / (1 << 20) / res.PackSeconds
			res.UnpackMBs = float64(rawBytes) / (1 << 20) / res.UnpackSeconds
			res.SizePercent = float64(st.Size()) * 100 / float64(rawBytes)
			if format == "faw2" {
				res.Blocks = int((rawBytes + fawBlockSize - 1) / fawBlockSize)
			} else {
				res.Blocks = int((rawBytes + faw3Window - 1) / faw3Window)
			}
			os.RemoveAll(dest)
			os.Remove(out)
			if i > 0 {
				runs = append(runs, res)
			}
		}
		// median run by pack+unpack time
		sort.Slice(runs, func(i, j int) bool {
			return runs[i].PackSeconds+runs[i].UnpackSeconds < runs[j].PackSeconds+runs[j].UnpackSeconds
		})
		return runs[len(runs)/2]
	}
	for i := range sets {
		sets[i].FAW2 = measure(sets[i].Root, sets[i].RawBytes, "faw2")
		sets[i].FAW3 = measure(sets[i].Root, sets[i].RawBytes, "faw3")
	}
	var real *dataset
	if srcReal != "" {
		files, total := countFiles(t, srcReal)
		d := dataset{Name: "repo", Label: "Исходники Fawusk (репозиторий)", Files: files, RawBytes: total}
		d.FAW2 = measure(srcReal, total, "faw2")
		d.FAW3 = measure(srcReal, total, "faw3")
		real = &d
	}
	report := map[string]any{
		"host":     fmt.Sprintf("%s/%s · %d logical CPUs · GOMAXPROCS=%d · %s", runtime.GOOS, runtime.GOARCH, runtime.NumCPU(), runtime.GOMAXPROCS(0), runtime.Version()),
		"level":    "fast (1) / zstd SpeedFastest",
		"datasets": sets,
		"repo":     real,
		"measured": time.Now().Format(time.RFC3339),
	}
	b, _ := json.MarshalIndent(report, "", "  ")
	outPath := os.Getenv("FAWUSK_PERF_OUT")
	if outPath == "" {
		outPath = filepath.Join(os.TempDir(), "fawusk-perf-012.json")
	}
	os.WriteFile(outPath, b, 0600)
	t.Logf("perf report written to %s", outPath)
	for _, s := range sets {
		t.Logf("%s (%d files, %.1f MB): pack FAW2 %.1f MB/s / FAW3 %.1f MB/s; unpack FAW2 %.1f / FAW3 %.1f MB/s; size FAW2 %.1f%% / FAW3 %.1f%%",
			s.Name, s.Files, float64(s.RawBytes)/(1<<20), s.FAW2.PackMBs, s.FAW3.PackMBs, s.FAW2.UnpackMBs, s.FAW3.UnpackMBs, s.FAW2.SizePercent, s.FAW3.SizePercent)
	}
}

func countFiles(t *testing.T, root string) (int, int64) {
	t.Helper()
	n := 0
	var total int64
	filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err == nil && info != nil && info.Mode().IsRegular() {
			n++
			total += info.Size()
		}
		return nil
	})
	return n, total
}

// genDocs writes deterministic text-like files (README/log/JSON style) with
// realistic redundancy and varied content.
func genDocs(t *testing.T, dir string, target int64) {
	t.Helper()
	os.MkdirAll(dir, 0700)
	rng := rand.New(rand.NewSource(12012))
	words := []string{"archive", "fawusk", "security", "scan", "report", "coverage", "stream", "window", "header", "entry", "catalog", "verify", "customav", "python", "github", "memory", "buffer", "compress", "group", "index", "release", "installer", "linux", "windows", "checksum", "manifest", "backup", "document", "project", "version", "данные", "файл", "архив", "проверка", "отчёт", "версия", "папка", "список", "обновление", "ошибка"}
	var written int64
	for i := 0; written < target; i++ {
		var b bytes.Buffer
		sub := fmt.Sprintf("pack%02d", i%12)
		os.MkdirAll(filepath.Join(dir, sub), 0700)
		name := fmt.Sprintf("%s/note-%04d.txt", sub, i)
		lines := 1200 + rng.Intn(2600)
		for l := 0; l < lines; l++ {
			switch l % 7 {
			case 0:
				fmt.Fprintf(&b, "2026-12-%02d %02d:%02d:%02d INFO [%s] %s %s=%d state=ok\n", 1+rng.Intn(18), rng.Intn(24), rng.Intn(60), rng.Intn(60), sub, words[rng.Intn(len(words))], words[rng.Intn(len(words))], rng.Intn(100000))
			case 3:
				fmt.Fprintf(&b, "  {\"id\": %d, \"kind\": \"%s\", \"size\": %d, \"flags\": [\"%s\", \"%s\"]},\n", i*1000+l, words[rng.Intn(len(words))], rng.Intn(1<<20), words[rng.Intn(len(words))], words[rng.Intn(len(words))])
			default:
				for w := 0; w < 8+rng.Intn(9); w++ {
					if w > 0 {
						b.WriteByte(' ')
					}
					b.WriteString(words[rng.Intn(len(words))])
				}
				b.WriteString(".\n")
			}
		}
		if e := os.WriteFile(filepath.Join(dir, name), b.Bytes(), 0600); e != nil {
			t.Fatal(e)
		}
		written += int64(b.Len())
		if i > 5000 {
			break
		}
	}
}

// genMixed writes larger files mixing text, repeated blocks, zero runs and
// incompressible random binary data.
func genMixed(t *testing.T, dir string, target int64) {
	t.Helper()
	os.MkdirAll(dir, 0700)
	rng := rand.New(rand.NewSource(13012))
	textChunk := bytes.Repeat([]byte("Fawusk mixed dataset line with a few repeated words and numbers 1234567890.\n"), 64)
	bin := make([]byte, 512<<10)
	rng.Read(bin)
	var written int64
	for i := 0; written < target; i++ {
		name := fmt.Sprintf("blob-%03d.bin", i)
		var b bytes.Buffer
		size := (2 << 20) + rng.Intn(2<<20)
		for b.Len() < size {
			switch rng.Intn(5) {
			case 0, 1:
				b.Write(textChunk[:min(len(textChunk), 32<<10+rng.Intn(96<<10))])
			case 2:
				off := rng.Intn(len(bin) - 64<<10)
				end := off + 64<<10 + rng.Intn(64<<10)
				if end > len(bin) {
					end = len(bin)
				}
				b.Write(bin[off:end])
			case 3:
				b.Write(make([]byte, 16<<10+rng.Intn(48<<10)))
			default:
				b.Write(textChunk[:min(len(textChunk), 64<<10)])
			}
		}
		if e := os.WriteFile(filepath.Join(dir, name), b.Bytes(), 0600); e != nil {
			t.Fatal(e)
		}
		written += int64(b.Len())
	}
}
