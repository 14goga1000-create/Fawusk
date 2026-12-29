package facade

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"engine/v2/archive"
	"engine/v2/faw5"
	"engine/v2/internal/contextx"
)

// Convert repacks src (ZIP, FAWARC01 or FAW 5) into dst. The source is staged
// through a private temporary directory so path validation and extraction
// limits apply to every input format. The destination is written atomically.
func Convert(ctx contextx.Context, src, dst string, opts ConvertOptions) (ConvertStats, error) {
	var st ConvertStats
	if ctx == nil {
		ctx = contextx.Background()
	}
	if strings.TrimSpace(src) == "" || strings.TrimSpace(dst) == "" {
		return st, errors.New("facade: convert paths must not be empty")
	}
	srcAbs, err := filepath.Abs(src)
	if err != nil {
		return st, err
	}
	dstAbs, err := filepath.Abs(dst)
	if err != nil {
		return st, err
	}
	if strings.EqualFold(filepath.Clean(srcAbs), filepath.Clean(dstAbs)) {
		return st, fmt.Errorf("%w: source and destination are the same file", fs.ErrExist)
	}
	if err := ctx.Err(); err != nil {
		return st, err
	}
	srcFile := srcAbs
	info, err := os.Stat(srcFile)
	if err != nil && errors.Is(err, fs.ErrNotExist) {
		if vi, verr := os.Stat(srcAbs + ".001"); verr == nil {
			srcFile = srcAbs + ".001"
			info, err = vi, nil
		}
	}
	if err != nil {
		return st, err
	}
	if !info.Mode().IsRegular() {
		return st, ErrNotRegularFile
	}
	if strings.EqualFold(filepath.Clean(srcFile), filepath.Clean(dstAbs)) {
		return st, fmt.Errorf("%w: source and destination are the same file", fs.ErrExist)
	}
	format, err := convertTargetFormat(opts.Format, dstAbs)
	if err != nil {
		return st, err
	}
	volOut := format == "faw5" && opts.Faw5.VolumeSize > 0
	volBase := dstAbs
	if volOut && strings.EqualFold(filepath.Ext(volBase), ".001") {
		volBase = volBase[:len(volBase)-len(".001")]
	}
	if d, derr := os.Lstat(dstAbs); derr == nil {
		if d.IsDir() {
			return st, fmt.Errorf("%w: destination is a directory", fs.ErrExist)
		}
		if !opts.Overwrite {
			return st, fmt.Errorf("%w: %s", fs.ErrExist, dstAbs)
		}
	} else if !errors.Is(derr, fs.ErrNotExist) {
		return st, derr
	}
	if volOut {
		if d, derr := os.Lstat(volBase); derr == nil && d.IsDir() {
			return st, fmt.Errorf("%w: destination is a directory", fs.ErrExist)
		}
		if n := faw5.VolumeCount(volBase); n > 0 && !opts.Overwrite {
			return st, fmt.Errorf("%w: %s", fs.ErrExist, faw5.VolumePaths(volBase, 1)[0])
		}
		if strings.EqualFold(filepath.Clean(srcFile), filepath.Clean(volBase+".001")) {
			return st, fmt.Errorf("%w: source and destination are the same file", fs.ErrExist)
		}
	}
	srcFormat, err := detectConvertSource(srcFile)
	if err != nil {
		return st, err
	}
	st.SourceFormat = srcFormat
	st.TargetFormat = format
	lim := opts.Limits.Normalize()
	stage, err := os.MkdirTemp("", "fawusk-convert-stage-*")
	if err != nil {
		return st, err
	}
	defer os.RemoveAll(stage)
	switch srcFormat {
	case "faw5":
		err = stageFaw5(ctx, srcFile, stage, opts.Password, lim)
	case "fawarc":
		err = stageFawarc(ctx, srcFile, stage, lim)
	default:
		err = stageZip(ctx, srcFile, stage, lim)
	}
	if err != nil {
		return st, err
	}
	if err := ctx.Err(); err != nil {
		return st, err
	}
	files, dirs, raw, err := convertStageCounts(stage)
	if err != nil {
		return st, err
	}
	st.Files, st.Dirs, st.RawBytes = files, dirs, raw
	roots, err := convertStageRoots(stage)
	if err != nil {
		return st, err
	}
	if format == "fawarc" && len(roots) == 0 {
		return st, errors.New("facade: cannot convert an empty archive to fawarc")
	}
	if volOut {
		return convertToFaw5Volumes(ctx, &st, volBase, roots, opts)
	}
	tmp, err := os.CreateTemp(filepath.Dir(dstAbs), ".fawusk-convert-*")
	if err != nil {
		return st, err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	switch format {
	case "zip":
		err = packConvertedZip(ctx, tmp, stage)
	case "fawarc":
		err = packConvertedFawarc(tmp, roots)
	default:
		err = packConvertedFaw5(tmp, roots, opts)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return st, err
	}
	outInfo, err := os.Stat(tmpName)
	if err != nil {
		return st, err
	}
	st.OutputBytes = uint64(outInfo.Size())
	if err := ctx.Err(); err != nil {
		return st, err
	}
	if err := os.Rename(tmpName, dstAbs); err != nil {
		return st, err
	}
	return st, nil
}

func convertTargetFormat(format, dst string) (string, error) {
	f := strings.ToLower(strings.TrimSpace(format))
	f = strings.TrimPrefix(f, ".")
	if f == "" {
		ext := strings.ToLower(filepath.Ext(dst))
		if ext == ".001" {
			base := dst[:len(dst)-len(".001")]
			ext = strings.ToLower(filepath.Ext(base))
		}
		switch ext {
		case ".zip":
			f = "zip"
		case ".fawarc":
			f = "fawarc"
		case ".faw5", ".faw":
			f = "faw5"
		default:
			return "", fmt.Errorf("facade: cannot infer output format from %q", filepath.Ext(dst))
		}
	}
	switch f {
	case "zip", "fawarc", "faw5":
		return f, nil
	default:
		return "", fmt.Errorf("facade: unsupported output format %q", format)
	}
}

func detectConvertSource(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	var magic [8]byte
	n, rerr := f.ReadAt(magic[:], 0)
	if rerr != nil && n == 0 {
		return "", fmt.Errorf("facade: empty or unreadable source: %w", rerr)
	}
	head := magic[:n]
	switch {
	case len(head) >= 8 && string(head[:8]) == "FAWUSK\r\n":
		return "faw5", nil
	case len(head) >= 8 && string(head[:8]) == archive.FormatName:
		return "fawarc", nil
	case len(head) >= 4 && string(head[:2]) == "PK" && (head[2] == 3 && head[3] == 4 || head[2] == 5 && head[3] == 6):
		return "zip", nil
	default:
		return "", errors.New("facade: unsupported source archive format")
	}
}

func convertStageRoots(stage string) ([]string, error) {
	ents, err := os.ReadDir(stage)
	if err != nil {
		return nil, err
	}
	roots := make([]string, 0, len(ents))
	for _, e := range ents {
		roots = append(roots, filepath.Join(stage, e.Name()))
	}
	sort.Strings(roots)
	return roots, nil
}

func convertStageCounts(stage string) (files, dirs int, raw uint64, err error) {
	err = filepath.WalkDir(stage, func(path string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if path == stage {
			return nil
		}
		if d.IsDir() {
			dirs++
			return nil
		}
		info, ierr := d.Info()
		if ierr != nil {
			return ierr
		}
		files++
		raw += uint64(info.Size())
		return nil
	})
	return
}

func packConvertedFawarc(w *os.File, roots []string) error {
	return archive.Pack(w, roots, archive.Options{})
}

func packConvertedFaw5(w *os.File, roots []string, opts ConvertOptions) error {
	fo := opts.Faw5
	fo.Password = opts.OutputPassword
	_, err := faw5.Pack(w, roots, fo)
	return err
}
