package facade

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"engine/v2/faw5"
	"engine/v2/internal/contextx"
)

func convertToFaw5Volumes(ctx contextx.Context, st *ConvertStats, base string, roots []string, opts ConvertOptions) (ConvertStats, error) {
	if err := ctx.Err(); err != nil {
		return *st, err
	}
	dir := filepath.Dir(base)
	placeholder, err := os.CreateTemp(dir, ".fawusk-convert-vol-*")
	if err != nil {
		return *st, err
	}
	tmpBase := placeholder.Name()
	placeholder.Close()
	os.Remove(tmpBase)
	fo := opts.Faw5
	fo.Password = opts.OutputPassword
	_, parts, err := faw5.PackVolumes(tmpBase, roots, fo)
	if err != nil {
		return *st, err
	}
	defer func() {
		for _, p := range parts {
			os.Remove(p)
		}
	}()
	if err := ctx.Err(); err != nil {
		return *st, err
	}
	final, err := installConvertedVolumes(base, parts, opts.Overwrite)
	if err != nil {
		return *st, err
	}
	st.OutputPaths = final
	var total uint64
	for _, p := range final {
		info, ierr := os.Stat(p)
		if ierr != nil {
			return *st, ierr
		}
		total += uint64(info.Size())
	}
	st.OutputBytes = total
	return *st, nil
}

func installConvertedVolumes(base string, parts []string, overwrite bool) ([]string, error) {
	if len(parts) == 0 {
		return nil, errors.New("facade: convert produced no volume parts")
	}
	finals := faw5.VolumePaths(base, len(parts))
	var existing []string
	for i := 1; i <= faw5.MaxVolumes; i++ {
		p := fmt.Sprintf("%s.%03d", base, i)
		_, err := os.Lstat(p)
		if err == nil {
			existing = append(existing, p)
			continue
		}
		if errors.Is(err, fs.ErrNotExist) {
			break
		}
		return nil, err
	}
	if len(existing) > 0 && !overwrite {
		return nil, fmt.Errorf("%w: %s", fs.ErrExist, existing[0])
	}
	dir := filepath.Dir(base)
	type backup struct{ orig, bak string }
	var backups []backup
	restore := func() {
		for _, b := range backups {
			os.Rename(b.bak, b.orig)
		}
	}
	for _, p := range existing {
		f, err := os.CreateTemp(dir, ".fawusk-oldvol-*")
		if err != nil {
			restore()
			return nil, err
		}
		bak := f.Name()
		f.Close()
		os.Remove(bak)
		if err := os.Rename(p, bak); err != nil {
			restore()
			return nil, err
		}
		backups = append(backups, backup{orig: p, bak: bak})
	}
	var installed []string
	for i, src := range parts {
		if err := os.Rename(src, finals[i]); err != nil {
			for _, p := range installed {
				os.Remove(p)
			}
			restore()
			return nil, err
		}
		installed = append(installed, finals[i])
	}
	for _, b := range backups {
		os.Remove(b.bak)
	}
	return finals, nil
}
