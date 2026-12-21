package main

import (
	"context"

	"engine"
	lawoarch "engine/archive"
	"engine/av"
)

// Thin CustomAV -> lawo/av adapter: it keeps the existing Fawusk engine and
// report schema intact while making lawo and lawo/av part of the CustomAV path.
func customAVLawoVersion() string {
	return engine.Version + "/" + av.PackageVersion
}

func customAVLawoProbe(ctx context.Context, name string, data []byte) (int, string, error) {
	r, err := av.Scan(ctx, av.Input{Name: name, Data: data}, av.Options{})
	if err != nil {
		return 0, "", err
	}
	return r.Score, r.Verdict, nil
}

func customAVLawoScanFAWARC(ctx context.Context, path string) (av.Report, error) {
	return av.ScanFAWARC(ctx, path, av.Options{})
}

func customAVLawoArchiveFormat() string { return lawoarch.FormatName }
