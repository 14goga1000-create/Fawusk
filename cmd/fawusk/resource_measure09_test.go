package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"
)

// Opt-in reproducible measurement, deliberately not a normal test workload.
// Fixtures/logs/JSON remain outside the source distribution.
func TestResourceMeasurements09(t *testing.T) {
	root := os.Getenv("FAWUSK_BENCH_ROOT")
	if root == "" {
		t.Skip("resource measurement opt-in")
	}
	cpu, _ := strconv.Atoi(os.Getenv("FAWUSK_BENCH_CPU"))
	memory, _ := strconv.Atoi(os.Getenv("FAWUSK_BENCH_MEMORY"))
	dataset := os.Getenv("FAWUSK_BENCH_DATASET")
	s := defaultSettings()
	s.CPU = cpu
	s.MemoryMiB = memory
	applySettings(s)
	input := filepath.Join(root, dataset)
	output := filepath.Join(root, "out-"+dataset+"-"+strconv.Itoa(cpu)+"-"+strconv.Itoa(memory)+".faw")
	type record struct{ Pack, Catalogue, Scan, Extract float64 }
	var records []record
	for trial := 0; trial < 2; trial++ {
		os.Remove(output)
		dest := output + "-unpacked"
		os.RemoveAll(dest)
		ctx := context.Background()
		r := record{}
		start := time.Now()
		e := pack(ctx, []string{input}, output, "faw3", 1, nil)
		r.Pack = time.Since(start).Seconds()
		if e != nil {
			t.Fatal(e)
		}
		start = time.Now()
		_, e = scanArchive(ctx, output, nil)
		r.Catalogue = time.Since(start).Seconds()
		if e != nil {
			t.Fatal(e)
		}
		start = time.Now()
		scan := scanSecurity(ctx, output, nil)
		r.Scan = time.Since(start).Seconds()
		if !scan.permitted() {
			t.Fatal(scan.summary())
		}
		start = time.Now()
		_, e = secureUnpack(ctx, output, dest, nil)
		r.Extract = time.Since(start).Seconds()
		if e != nil {
			t.Fatal(e)
		}
		records = append(records, r)
		os.RemoveAll(dest)
	}
	b, e := json.Marshal(map[string]any{"dataset": dataset, "requested_cpu": cpu, "effective_gomaxprocs": runtime.GOMAXPROCS(0), "memory_mib": memory, "records": records})
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(os.Getenv("FAWUSK_BENCH_OUTPUT"), b, 0600); e != nil {
		t.Fatal(e)
	}
}
