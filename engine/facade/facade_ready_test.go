package facade

import (
	"bytes"
	"context"
	"engine/v2/av"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestFacadeReadyEICARArchiveAndConcurrent(t *testing.T) {
	ctx := context.Background()
	eicar := []byte("X5O!P%@AP[4\\PZX54(P^)7CC)7}$EICAR-STANDARD-ANTIVIRUS-TEST-FILE!$H+H*")
	eng := Default()
	r, err := eng.Scan(ctx, av.Input{Name: "eicar.txt", Data: eicar})
	if err != nil || r.State == "clear" || r.Score != 100 || !r.Complete {
		t.Fatalf("facade EICAR scan: %v %+v", err, r)
	}
	dir := t.TempDir()
	plain := filepath.Join(dir, "eicar.txt")
	if err := os.WriteFile(plain, eicar, 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := eng.ScanArchive(ctx, plain)
	if err != nil || rep.State == "clear" || rep.Score != 100 {
		t.Fatalf("facade ScanArchive EICAR: %v %+v", err, rep)
	}
	var buf bytes.Buffer
	if err := eng.Pack(&buf, []string{plain}); err != nil {
		t.Fatal(err)
	}
	arc := filepath.Join(dir, "e.fawarc")
	if err := os.WriteFile(arc, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err = eng.ScanArchive(ctx, arc)
	if err != nil || rep.ContainerFormat != "FAWARC01" || rep.Score != 100 || !rep.Complete {
		t.Fatalf("facade nested FAWARC EICAR: %v %+v", err, rep)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rr, e := eng.Scan(ctx, av.Input{Name: "eicar.txt", Data: eicar})
			if e != nil || rr.Score != 100 {
				errs <- e
			}
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Fatalf("concurrent scan failed: %v", e)
	}
}
