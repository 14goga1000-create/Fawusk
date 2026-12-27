package engine_test

import (
	"context"
	"errors"
	"testing"

	"engine/v2"
	"engine/v2/av"
)

func TestRootFacadeAliases(t *testing.T) {
	var eng *engine.Engine = engine.Default()
	if eng == nil {
		t.Fatal("Default returned nil")
	}
	if got, want := engine.DetectFormat([]byte("FAWARC01rest")), engine.KindFAWARC; got.Kind != want || !got.Archive || !got.Container {
		t.Fatalf("DetectFormat = %+v, want kind %s", got, want)
	}
	if got := eng.DetectFormat([]byte("%PDF-1.7")); got.Kind != engine.KindPDF {
		t.Fatalf("method DetectFormat = %+v", got)
	}
	ctx := context.Background()
	rep, err := eng.Scan(ctx, av.Input{Name: "clean.txt", Data: []byte("ordinary clean text\n")})
	if err != nil || !rep.Complete || rep.ReportVersion != 2 {
		t.Fatalf("Scan report = %+v, err = %v", rep, err)
	}
	limited := engine.New(engine.Config{AV: av.Options{MaxBytes: 4}})
	if _, err := limited.Scan(ctx, av.Input{Name: "clean.txt", Data: []byte("ordinary clean text\n")}); !errors.Is(err, av.ErrLimit) {
		t.Fatalf("MaxBytes error = %v, want av.ErrLimit", err)
	}
	if _, err := eng.ScanArchive(ctx, t.TempDir()); !errors.Is(err, engine.ErrNotRegularFile) {
		t.Fatalf("directory ScanArchive error = %v, want ErrNotRegularFile", err)
	}
}

func TestRootFacadeEICAR(t *testing.T) {
	eicar := []byte("X5O!P%@AP[4\\PZX54(P^)7CC)7}$EICAR-STANDARD-ANTIVIRUS-TEST-FILE!$H+H*")
	rep, err := engine.Default().Scan(context.Background(), av.Input{Name: "eicar.txt", Data: eicar})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Score != 100 || rep.Verdict != "TEST SIGNATURE DETECTED" {
		t.Fatalf("EICAR via facade: score=%d verdict=%q", rep.Score, rep.Verdict)
	}
}
