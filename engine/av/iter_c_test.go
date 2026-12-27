package av

import (
	"bytes"
	"context"
	"math/rand"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"engine/v2/archive"
)

func TestIterCFAWARCScan(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "tree")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	eicar := []byte("X5O!P%@AP[4\\PZX54(P^)7CC)7}$EICAR-STANDARD-ANTIVIRUS-TEST-FILE!$H+H*")
	if err := os.WriteFile(filepath.Join(root, "e.txt"), eicar, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "ok.txt"), []byte("safe\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := archive.Pack(&buf, []string{root}, archive.Options{}); err != nil {
		t.Fatal(err)
	}
	arcPath := filepath.Join(dir, "a.fawarc")
	if err := os.WriteFile(arcPath, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := ScanFAWARC(context.Background(), arcPath, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if r.ContainerFormat != "FAWARC01" || !r.Complete || r.Coverage.FilesTotal != 2 || r.Coverage.FilesFull != 2 || r.Score != 100 || r.Verdict != "TEST SIGNATURE DETECTED" || len(r.Findings) != 1 || r.Findings[0].Path != "tree/e.txt" {
		t.Fatalf("bad FAWARC scan: %+v", r)
	}
	if err := os.WriteFile(arcPath, buf.Bytes()[:len(buf.Bytes())/2], 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ScanFAWARC(context.Background(), arcPath, Options{}); err == nil {
		t.Fatalf("corrupt FAWARC accepted")
	}
}

func TestCorruptParsersBoundedNoPanic(t *testing.T) {
	rng := rand.New(rand.NewSource(20261219))
	names := []string{"x.pdf", "x.docm", "x.doc", "x.ps1", "x.exe", "x.elf"}
	for i := 0; i < 36; i++ {
		n := rng.Intn(2048)
		data := make([]byte, n)
		_, _ = rng.Read(data)
		name := names[i%len(names)]
		if i%3 == 0 && n >= 8 {
			switch name {
			case "x.pdf":
				copy(data, "%PDF-1.7\n")
			case "x.docm":
				copy(data, "PK\x03\x04")
			case "x.doc":
				copy(data, []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1})
			case "x.exe":
				copy(data, "MZ")
			case "x.elf":
				copy(data, "\x7fELF")
			case "x.ps1":
				copy(data, "iex ([Convert]::FromBase64String('")
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		r, err := Scan(ctx, Input{Name: name, Data: data}, Options{})
		cancel()
		if err != nil {
			t.Fatalf("iter %d (%s): %v", i, name, err)
		}
		if r.ReportVersion != 2 || !r.Complete || len(r.Files) != 1 || r.Stats == nil {
			t.Fatalf("iter %d (%s): malformed report %+v", i, name, r)
		}
	}
}

func TestIterCParallelAndPooledSamples(t *testing.T) {
	eicar := []byte("X5O!P%@AP[4\\PZX54(P^)7CC)7}$EICAR-STANDARD-ANTIVIRUS-TEST-FILE!$H+H*")
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 6; i++ {
				name := "small.txt"
				data := []byte("safe text line\n")
				want := 0
				if (g+i)%2 == 0 {
					name, data, want = "e.txt", eicar, 100
				}
				r, err := Scan(context.Background(), Input{Name: name, Data: data}, Options{})
				if err != nil || r.Score != want || r.Files[0].SHA256 == "" {
					t.Errorf("parallel small scan g=%d i=%d: err=%v score=%d want=%d", g, i, err, r.Score, want)
					return
				}
			}
		}(g)
	}
	wg.Wait()
	big := bytes.Repeat([]byte("safe line\n"), (17<<20)/10)
	for g := 0; g < 2; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, err := Scan(context.Background(), Input{Name: "big.txt", Data: big}, Options{})
			if err != nil || r.Score != 0 || r.Coverage.BytesAnalyzed != uint64(len(big)) || portMissing(r) {
				t.Errorf("parallel large scan: err=%v score=%d cov=%+v", err, r.Score, r.Coverage)
			}
		}()
	}
	wg.Wait()
}

func portMissing(r Report) bool { return r.Stats == nil || !r.Complete }
