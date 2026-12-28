package facade

import (
	"context"
	"path/filepath"
	"testing"

	"engine/v2/archive"
)

func TestBeta11FacadeNilContext(t *testing.T) {
	e := Default()
	missing := filepath.Join(t.TempDir(), "missing.bin")
	var ctx context.Context
	if _, err := e.ScanArchive(ctx, missing); err == nil {
		t.Fatal("ScanArchive(nil ctx, missing) succeeded")
	}
	if err := e.Extract(ctx, missing, t.TempDir(), archive.ExtractOptions{}); err == nil {
		t.Fatal("Extract(nil ctx, missing) succeeded")
	}
}
