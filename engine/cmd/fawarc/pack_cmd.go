package main

import (
	"engine/v2/internal/clix"
	"engine/v2/internal/errcore"
	"engine/v2/internal/fmtx"
	"engine/v2/internal/iox"
	"engine/v2/internal/pathx"
	"engine/v2/internal/strx"
	"engine/v2/internal/sys"

	"engine/v2/archive"
	faweng "engine/v2/internal/faweng"
)

func parseLevel(s string) (faweng.Level, error) {
	switch strx.ToLower(strx.TrimSpace(s)) {
	case "fast":
		return faweng.LevelFast, nil
	case "balanced", "":
		return faweng.LevelBalanced, nil
	case "best":
		return faweng.LevelBest, nil
	default:
		return 0, fmtx.Errorf("%w: unknown level %q", archive.ErrInvalidOption, s)
	}
}

func pathInsideRoot(out string, roots []string) bool {
	ao, err := pathx.Abs(out)
	if err != nil {
		return false
	}
	for _, r := range roots {
		ar, err := pathx.Abs(r)
		if err != nil {
			continue
		}
		fi, err := sys.Stat(ar)
		if err == nil && !fi.IsDir() {
			if samePath(ao, ar) {
				return true
			}
			continue
		}
		rel, err := pathx.Rel(ar, ao)
		if err == nil && rel != ".." && !strx.HasPrefix(rel, ".."+string(pathx.Separator)) && !pathx.IsAbs(rel) {
			return true
		}
	}
	return false
}

func samePath(a, b string) bool {
	if ae := pathx.Clean(a); strx.EqualFold(ae, pathx.Clean(b)) {
		return true
	}
	return false
}

func cmdPack(args []string, stdout, stderr iox.Writer) int {
	fs := clix.NewFlagSet("pack", clix.ContinueOnError)
	fs.SetOutput(stderr)
	levelStr := fs.String("level", "balanced", "compression level: fast|balanced|best")
	blockSize := fs.Int("block-size", 0, "engine block size in bytes (0=default)")
	workers := fs.Int("workers", 0, "engine worker count (0=default)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	pos := fs.Args()
	if len(pos) < 2 {
		fmtx.Fprintln(stderr, "fawarc: usage: pack [options] <archive> <path>...")
		return 2
	}
	level, err := parseLevel(*levelStr)
	if err != nil {
		return fail(stderr, err)
	}
	out := pos[0]
	roots := pos[1:]
	if pathInsideRoot(out, roots) {
		return fail(stderr, errcore.New("archive path must not be inside a packed directory or equal to a packed file"))
	}
	opts := archive.Options{Engine: faweng.Options{BlockSize: *blockSize, Workers: *workers, Level: level}}
	dir := pathx.Dir(out)
	if dir == "" {
		dir = "."
	}
	tmp, err := sys.CreateTemp(dir, ".fawarc-*.tmp")
	if err != nil {
		return fail(stderr, err)
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = sys.Remove(tmpName)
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
		_ = sys.Remove(tmpName)
		return fail(stderr, err)
	}
	if err := sys.Rename(tmpName, out); err != nil {
		_ = sys.Remove(tmpName)
		return fail(stderr, err)
	}
	if fi, err := sys.Stat(out); err == nil {
		fmtx.Fprintf(stdout, "packed %d bytes -> %s (FAWARC01)\n", fi.Size(), out)
	} else {
		fmtx.Fprintf(stdout, "packed -> %s (FAWARC01)\n", out)
	}
	return 0
}
