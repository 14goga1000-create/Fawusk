package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"engine"
	"engine/archive"
)

func parseLevel(s string) (engine.Level, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "fast":
		return engine.LevelFast, nil
	case "balanced", "":
		return engine.LevelBalanced, nil
	case "best":
		return engine.LevelBest, nil
	default:
		return 0, fmt.Errorf("%w: unknown level %q", archive.ErrInvalidOption, s)
	}
}

func pathInsideRoot(out string, roots []string) bool {
	ao, err := filepath.Abs(out)
	if err != nil {
		return false
	}
	for _, r := range roots {
		ar, err := filepath.Abs(r)
		if err != nil {
			continue
		}
		fi, err := os.Stat(ar)
		if err == nil && !fi.IsDir() {
			if samePath(ao, ar) {
				return true
			}
			continue
		}
		rel, err := filepath.Rel(ar, ao)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel) {
			return true
		}
	}
	return false
}

func samePath(a, b string) bool {
	if ae := filepath.Clean(a); strings.EqualFold(ae, filepath.Clean(b)) {
		return true
	}
	return false
}

func cmdPack(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("pack", flag.ContinueOnError)
	fs.SetOutput(stderr)
	levelStr := fs.String("level", "balanced", "compression level: fast|balanced|best")
	blockSize := fs.Int("block-size", 0, "engine block size in bytes (0=default)")
	workers := fs.Int("workers", 0, "engine worker count (0=default)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	pos := fs.Args()
	if len(pos) < 2 {
		fmt.Fprintln(stderr, "fawarc: usage: pack [options] <archive> <path>...")
		return 2
	}
	level, err := parseLevel(*levelStr)
	if err != nil {
		return fail(stderr, err)
	}
	out := pos[0]
	roots := pos[1:]
	if pathInsideRoot(out, roots) {
		return fail(stderr, errors.New("archive path must not be inside a packed directory or equal to a packed file"))
	}
	opts := archive.Options{Engine: engine.Options{BlockSize: *blockSize, Workers: *workers, Level: level}}
	dir := filepath.Dir(out)
	if dir == "" {
		dir = "."
	}
	tmp, err := os.CreateTemp(dir, ".fawarc-*.tmp")
	if err != nil {
		return fail(stderr, err)
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if err := archive.Pack(tmp, roots, opts); err != nil {
		cleanup()
		return fail(stderr, err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return fail(stderr, err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fail(stderr, err)
	}
	if err := os.Rename(tmpName, out); err != nil {
		_ = os.Remove(tmpName)
		return fail(stderr, err)
	}
	if fi, err := os.Stat(out); err == nil {
		fmt.Fprintf(stdout, "packed %d bytes -> %s (FAWARC01)\n", fi.Size(), out)
	} else {
		fmt.Fprintf(stdout, "packed -> %s (FAWARC01)\n", out)
	}
	return 0
}
