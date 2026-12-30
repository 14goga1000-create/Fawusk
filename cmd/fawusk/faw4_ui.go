package main

import (
	"context"
	"errors"
)

// faw4FormatToken maps UI format choices to the base archive format and the
// FAW 4 codec selection ("zstd", "lzma2" or "auto").
func faw4FormatToken(format string) (base string, codec string) {
	switch format {
	case "faw4", "faw4-zstd", "faw4-lzma2":
		switch format {
		case "faw4-zstd":
			return "faw4", "zstd"
		case "faw4-lzma2":
			return "faw4", "lzma2"
		default:
			return "faw4", "auto"
		}
	}
	return format, ""
}

// withPackFormat injects FAW 4 packing options into ctx for pack entry points.
func withPackFormat(ctx context.Context, format, password string, recoveryPercent, volumeMB int) context.Context {
	base, codec := faw4FormatToken(format)
	if base == "faw5" {
		return withFAW5PackOptions(ctx, password, recoveryPercent, volumeMB)
	}
	if base != "faw4" {
		return ctx
	}
	return withFAW4Options(ctx, faw4Options{
		Codec:           codec,
		RecoveryPercent: recoveryPercent,
		VolumeSize:      int64(volumeMB) << 20,
		Password:        password,
	})
}

// archiveErrorCode classifies FAW 4 password errors for the web UI and
// native GUI retry prompts.
func archiveErrorCode(e error) string {
	if e == nil {
		return ""
	}
	if errors.Is(e, errArchivePasswordRequired) {
		return "password_required"
	}
	if errors.Is(e, errWrongArchivePassword) {
		return "wrong_password"
	}
	return ""
}
