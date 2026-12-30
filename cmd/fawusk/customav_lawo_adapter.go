package main

import (
	"context"

	"engine/v2"
	lawoarch "engine/v2/archive"
	"engine/v2/av"
)

// Thin CustomAV -> engine facade adapter: Fawusk talks to the unified
// engine.Engine while keeping the existing report schema intact.
var customAVLawoEngine = engine.Default()

func customAVLawoVersion() string {
	return engine.Version + "/" + av.PackageVersion
}

func customAVLawoProbe(ctx context.Context, name string, data []byte) (int, string, error) {
	r, err := customAVLawoEngine.Scan(ctx, av.Input{Name: name, Data: data})
	if err != nil {
		return 0, "", err
	}
	return r.Score, r.Verdict, nil
}

func customAVLawoScanFAWARC(ctx context.Context, path string) (av.Report, error) {
	return customAVLawoEngine.ScanFAWARC(ctx, path)
}

func customAVLawoArchiveFormat() string { return lawoarch.FormatName }
