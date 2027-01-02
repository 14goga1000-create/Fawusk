package main

// FAW 5 update and archive conversion operations used by the CLI and web UI.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	engarchive "engine/v2/archive"
	"engine/v2/facade"
	"engine/v2/faw5"
)

type faw5UpdateRequest struct {
	Changes []faw5.Change
	Codec   *faw5.Codec
	Level   *faw5.Level
}

func faw5EngineLimits(l extractLimits) engarchive.ExtractLimits {
	l = l.normalized()
	return engarchive.ExtractLimits{
		MaxFiles:      l.MaxFiles,
		MaxTotalBytes: l.MaxTotalBytes,
		MaxEntryBytes: l.MaxEntryBytes,
		MaxDepth:      l.MaxDepth,
	}
}

func faw5ChangeValidate(c faw5.Change) error {
	clean := func(name string) (string, error) {
		name = strings.TrimSpace(name)
		if name == "" {
			return "", errors.New(tr("Пустое имя файла в операции"))
		}
		safe, err := safeName(name)
		if err != nil {
			return "", err
		}
		if strings.TrimSuffix(name, "/") != safe {
			return "", errors.New(tr("Недопустимое имя файла в операции"))
		}
		return safe, nil
	}
	switch c.Kind {
	case faw5.ChangeAdd, faw5.ChangeReplace:
		if strings.TrimSpace(c.Source) == "" {
			return errors.New(tr("Не указан исходный файл для операции"))
		}
		if c.Kind == faw5.ChangeReplace {
			if _, err := clean(c.Path); err != nil {
				return err
			}
		} else if strings.TrimSpace(c.Path) != "" {
			if _, err := clean(c.Path); err != nil {
				return err
			}
		}
		st, err := os.Lstat(c.Source)
		if err != nil {
			return err
		}
		if st.Mode()&os.ModeSymlink != 0 {
			return errors.New(tr("Символические ссылки не поддерживаются"))
		}
		if !st.Mode().IsRegular() && !st.IsDir() {
			return errors.New(tr("Поддерживаются только обычные файлы и папки"))
		}
	case faw5.ChangeDelete:
		if _, err := clean(c.Path); err != nil {
			return err
		}
	case faw5.ChangeRename:
		if _, err := clean(c.Path); err != nil {
			return err
		}
		if _, err := clean(c.NewName); err != nil {
			return err
		}
	default:
		return errors.New(tr("Неизвестная операция изменения архива"))
	}
	return nil
}

// updateFAW5Archive applies the requested changes and atomically replaces the
// archive. Unchanged chunks are reused by the engine; the new image still goes
// through the CustomAV publish gate before it becomes visible.
func updateFAW5Archive(ctx context.Context, archivePath string, req faw5UpdateRequest, progress report) (faw5.UpdateStats, error) {
	var stats faw5.UpdateStats
	if progress == nil {
		progress = func(int, string) {}
	}
	if err := check(ctx); err != nil {
		return stats, err
	}
	abs, err := filepath.Abs(archivePath)
	if err != nil {
		return stats, err
	}
	if len(req.Changes) == 0 {
		return stats, errors.New(tr("Не указаны изменения архива"))
	}
	for i := range req.Changes {
		if err := faw5ChangeValidate(req.Changes[i]); err != nil {
			return stats, err
		}
	}
	volumeBase := abs
	if faw5.IsVolumePath(abs) {
		volumeBase = strings.TrimSuffix(abs, ".001")
	}
	if faw5.VolumeCount(volumeBase) > 0 {
		return updateFAW5VolumeSet(ctx, volumeBase, req, progress)
	}
	info, err := os.Lstat(abs)
	if err != nil {
		return stats, err
	}
	if !info.Mode().IsRegular() {
		return stats, errors.New(tr("Архив не является обычным файлом"))
	}
	arc, err := openFAW5(ctx, abs)
	if err != nil {
		return stats, err
	}
	defer arc.Close()
	progress(0, tr("Обновление FAW 5…"))
	tmp, err := os.CreateTemp(filepath.Dir(abs), ".fawusk-update-*.tmp")
	if err != nil {
		return stats, err
	}
	tmpName := tmp.Name()
	defer func() { tmp.Close(); os.Remove(tmpName) }()
	opts := faw5.UpdateOptions{}
	if req.Codec != nil {
		opts.Codec = *req.Codec
	}
	if req.Level != nil {
		opts.Level = *req.Level
	}
	stats, err = arc.Update(tmp, req.Changes, opts)
	if err != nil {
		return stats, faw5Error(err)
	}
	if err := check(ctx); err != nil {
		return stats, err
	}
	if err := tmp.Sync(); err != nil {
		return stats, err
	}
	if err := tmp.Close(); err != nil {
		return stats, err
	}
	if err := arc.Close(); err != nil {
		return stats, err
	}
	emitWorkProgress(ctx, "save", 0, 0)
	if err := beforeArchivePublish(ctx, tmpName); err != nil {
		return stats, err
	}
	if err := publishReplaceFile(tmpName, abs); err != nil {
		return stats, err
	}
	_ = os.Chmod(abs, info.Mode().Perm())
	progress(100, tr("Готово: ")+abs)
	return stats, nil
}

func copyVolumePart(ctx context.Context, src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	ok := false
	defer func() {
		if !ok {
			_ = out.Close()
			_ = os.Remove(dst)
		}
	}()
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	if err := check(ctx); err != nil {
		return err
	}
	if err := out.Sync(); err != nil {
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	ok = true
	return nil
}

func publishVolumeSetUpdate(base string, oldParts, newParts []string, perm os.FileMode) error {
	backupDir, err := os.MkdirTemp(filepath.Dir(base), ".fawusk-update-bak-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(backupDir)
	backups := make([]string, len(oldParts))
	restore := func() {
		for i := range backups {
			if backups[i] != "" {
				_ = os.Rename(backups[i], oldParts[i])
			}
		}
	}
	for i, old := range oldParts {
		bak := filepath.Join(backupDir, filepath.Base(old))
		if err := os.Rename(old, bak); err != nil {
			restore()
			return err
		}
		backups[i] = bak
	}
	finals := faw5.VolumePaths(base, len(newParts))
	for i, src := range newParts {
		if err := publishReplaceFile(src, finals[i]); err != nil {
			for j := 0; j < i; j++ {
				_ = os.Remove(finals[j])
			}
			restore()
			return err
		}
		_ = os.Chmod(finals[i], perm)
	}
	return nil
}

func updateFAW5VolumeSet(ctx context.Context, base string, req faw5UpdateRequest, progress report) (faw5.UpdateStats, error) {
	var stats faw5.UpdateStats
	count := faw5.VolumeCount(base)
	if count <= 0 {
		return stats, errors.New(tr("Архив не является обычным файлом"))
	}
	oldParts := faw5.VolumePaths(base, count)
	var perm os.FileMode
	for i, part := range oldParts {
		info, err := os.Lstat(part)
		if err != nil {
			return stats, err
		}
		if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
			return stats, errors.New("FAW 5 volume part is not a regular file")
		}
		if i == 0 {
			perm = info.Mode().Perm()
		}
	}
	openOpts := faw5.OpenOptions{Password: []byte(faw5SettingsFrom(ctx).password)}
	arc, err := faw5.Open(oldParts[0], openOpts)
	if err != nil {
		return stats, faw5Error(err)
	}
	if err := arc.Close(); err != nil {
		return stats, err
	}
	progress(0, tr("Обновление FAW 5…"))
	workDir, err := os.MkdirTemp(filepath.Dir(base), ".fawusk-update-vol-*")
	if err != nil {
		return stats, err
	}
	defer os.RemoveAll(workDir)
	tempBase := filepath.Join(workDir, filepath.Base(base))
	tempParts := faw5.VolumePaths(tempBase, count)
	for i := range oldParts {
		if err := check(ctx); err != nil {
			return stats, err
		}
		if err := copyVolumePart(ctx, oldParts[i], tempParts[i]); err != nil {
			return stats, err
		}
	}
	opts := faw5.UpdateOptions{}
	if req.Codec != nil {
		opts.Codec = *req.Codec
	}
	if req.Level != nil {
		opts.Level = *req.Level
	}
	stats, err = faw5.UpdateFile(tempParts[0], req.Changes, openOpts, opts)
	if err != nil {
		return stats, faw5Error(err)
	}
	if err := check(ctx); err != nil {
		return stats, err
	}
	newCount := faw5.VolumeCount(tempBase)
	if newCount <= 0 {
		return stats, errors.New(tr("Не удалось создать тома архива"))
	}
	newParts := faw5.VolumePaths(tempBase, newCount)
	emitWorkProgress(ctx, "save", 0, 0)
	if err := beforeArchivePublish(ctx, newParts[0]); err != nil {
		return stats, err
	}
	if err := publishVolumeSetUpdate(base, oldParts, newParts, perm); err != nil {
		return stats, err
	}
	progress(100, tr("Готово: ")+faw5.VolumePaths(base, newCount)[0])
	return stats, nil
}

func convertFormatFromExt(dst string) string {
	switch strings.ToLower(filepath.Ext(dst)) {
	case ".zip":
		return "zip"
	case ".fawarc":
		return "fawarc"
	case ".faw5":
		return "faw5"
	case ".faw", ".faw4":
		return "faw4"
	default:
		return ""
	}
}

func normalizeConvertTarget(format, dst string) (string, error) {
	f := strings.ToLower(strings.TrimSpace(format))
	f = strings.TrimPrefix(f, ".")
	if f == "" {
		f = convertFormatFromExt(dst)
	}
	switch f {
	case "zip", "fawarc", "faw5", "faw4", "faw":
		if f == "faw" {
			f = "faw4"
		}
		return f, nil
	}
	return "", fmt.Errorf(tr("Неподдерживаемый формат назначения: %s"), format)
}

func fileMagicEquals(path string, magic []byte) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	buf := make([]byte, len(magic))
	n, _ := io.ReadFull(f, buf)
	return n == len(magic) && string(buf) == string(magic)
}

func engineSourceFormat(path string) (string, bool) {
	if fileMagicEquals(path, []byte("FAWARC01")) {
		return "fawarc", true
	}
	v, err := archiveVersion(path)
	if err != nil {
		return "", false
	}
	switch v {
	case 5:
		return "faw5", true
	case archiveZIP:
		return "zip", true
	}
	return "", false
}

func reserveTempPath(dir, pattern string) (string, error) {
	f, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return "", err
	}
	name := f.Name()
	f.Close()
	if err := os.Remove(name); err != nil {
		return "", err
	}
	return name, nil
}

func convertHasDestination(dst string, overwrite bool) error {
	if st, err := os.Lstat(dst); err == nil {
		if st.IsDir() {
			return errors.New(tr("Файл назначения является папкой"))
		}
		if !overwrite {
			return errors.New(tr("Файл назначения уже существует; выберите другое имя"))
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	return nil
}

func countConvertTree(root string) (files, dirs int, raw uint64, err error) {
	var walk func(dir string, top bool) error
	walk = func(dir string, top bool) error {
		if !top {
			dirs++
		}
		ents, e := os.ReadDir(dir)
		if e != nil {
			return e
		}
		for _, ent := range ents {
			p := filepath.Join(dir, ent.Name())
			fi, e := os.Lstat(p)
			if e != nil {
				return e
			}
			if fi.Mode()&os.ModeSymlink != 0 {
				return errors.New(tr("Символические ссылки не поддерживаются"))
			}
			if fi.IsDir() {
				if e := walk(p, false); e != nil {
					return e
				}
				continue
			}
			if !fi.Mode().IsRegular() {
				return errors.New(tr("Поддерживаются только обычные файлы и папки"))
			}
			files++
			raw += uint64(fi.Size())
		}
		return nil
	}
	if err := walk(root, true); err != nil {
		return 0, 0, 0, err
	}
	return files, dirs, raw, nil
}

func stageConvertSource(ctx context.Context, src, stage string, password string, lim extractLimits) (string, error) {
	version, verr := archiveVersion(src)
	if verr == nil && version != 0 {
		uctx := withFAW4Options(withExtractLimits(ctx, lim), faw4Options{Password: password})
		if _, err := secureUnpack(uctx, src, stage, nil); err != nil {
			return "", err
		}
		if version == 5 {
			return "faw5", nil
		}
		if version == archiveZIP {
			return "zip", nil
		}
		return fmt.Sprintf("faw%d", version), nil
	}
	if fileMagicEquals(src, []byte("FAWARC01")) {
		tmpDir, err := os.MkdirTemp("", "fawusk-convert-zip-*")
		if err != nil {
			return "", err
		}
		defer os.RemoveAll(tmpDir)
		zipPath := filepath.Join(tmpDir, "source.zip")
		f5 := faw5.DefaultOptions()
		_, err = facade.Convert(ctx, src, zipPath, facade.ConvertOptions{
			Format:    "zip",
			Overwrite: true,
			Password:  []byte(password),
			Limits:    faw5EngineLimits(lim),
			Faw5:      f5,
		})
		if err != nil {
			return "", faw5Error(err)
		}
		if _, err := secureUnpack(withExtractLimits(ctx, lim), zipPath, stage, nil); err != nil {
			return "", err
		}
		return "fawarc", nil
	}
	return "", errors.New(tr("Неподдерживаемый формат исходного архива"))
}

func convertArchive(ctx context.Context, src, dst string, opts facade.ConvertOptions, progress report) (facade.ConvertStats, error) {
	var st facade.ConvertStats
	if progress == nil {
		progress = func(int, string) {}
	}
	if err := check(ctx); err != nil {
		return st, err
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
		return st, errors.New(tr("Исходный и конечный файл совпадают"))
	}
	if _, err := os.Stat(faw4FirstInputFile(srcAbs)); err != nil {
		return st, err
	}
	target, err := normalizeConvertTarget(opts.Format, dstAbs)
	if err != nil {
		return st, err
	}
	opts.Format = target
	if err := convertHasDestination(dstAbs, opts.Overwrite); err != nil {
		return st, err
	}
	lim := extractLimitsFrom(ctx)
	limits := opts.Limits
	if limits == (engarchive.ExtractLimits{}) {
		limits = faw5EngineLimits(lim)
	}
	opts.Limits = limits
	srcFmt, direct := engineSourceFormat(srcAbs)
	needsFaw5Staging := target == "faw5" && (opts.Faw5.VolumeSize > 0 || opts.Faw5.RecoveryPercent > 0)
	if direct && target != "faw4" && !needsFaw5Staging {
		tmp, err := reserveTempPath(filepath.Dir(dstAbs), ".fawusk-convert-*."+target)
		if err != nil {
			return st, err
		}
		defer os.Remove(tmp)
		f5 := faw5.DefaultOptions()
		if opts.Faw5.Codec != 0 {
			f5.Codec = opts.Faw5.Codec
		}
		if opts.Faw5.Level != 0 {
			f5.Level = opts.Faw5.Level
		}
		opts.Faw5 = f5
		progress(5, tr("Преобразование архива…"))
		st, err = facade.Convert(ctx, faw4FirstInputFile(srcAbs), tmp, opts)
		if err != nil {
			return st, faw5Error(err)
		}
		if target != "fawarc" {
			if err := beforeArchivePublish(ctx, tmp); err != nil {
				return st, err
			}
		}
		if err := publishReplaceFile(tmp, dstAbs); err != nil {
			return st, err
		}
		progress(100, tr("Готово: ")+dstAbs)
		return st, nil
	}
	// FAW 1-4 and other readable archive sources are staged through the safe
	// extraction path, checked by CustomAV, then repacked into the target.
	tmpDir, err := os.MkdirTemp("", "fawusk-convert-stage-*")
	if err != nil {
		return st, err
	}
	defer os.RemoveAll(tmpDir)
	content := filepath.Join(tmpDir, "content")
	progress(5, tr("Распаковка исходного архива…"))
	srcFmt, err = stageConvertSource(ctx, srcAbs, content, string(opts.Password), lim)
	if err != nil {
		return st, err
	}
	entries, err := os.ReadDir(content)
	if err != nil {
		return st, err
	}
	roots := make([]string, 0, len(entries))
	for _, ent := range entries {
		roots = append(roots, filepath.Join(content, ent.Name()))
	}
	files, dirs, raw, err := countConvertTree(content)
	if err != nil {
		return st, err
	}
	st = facade.ConvertStats{SourceFormat: srcFmt, TargetFormat: target, Files: files, Dirs: dirs, RawBytes: raw}
	if target == "fawarc" && len(roots) == 0 {
		return st, errors.New(tr("Нельзя преобразовать пустой архив в FAWARC"))
	}
	if target != "zip" && target != "fawarc" && len(roots) == 0 {
		return st, errors.New(tr("Архив пуст"))
	}
	ext := "." + target
	if target == "faw4" || target == "faw5" {
		ext = ".faw"
	}
	tmpTarget, err := reserveTempPath(filepath.Dir(dstAbs), ".fawusk-convert-*"+ext)
	if err != nil {
		return st, err
	}
	defer os.Remove(tmpTarget)
	progress(35, tr("Упаковка нового архива…"))
	switch target {
	case "faw5":
		pctx := withFAW5Settings(ctx, faw5Settings{
			password:        string(opts.OutputPassword),
			codec:           opts.Faw5.Codec,
			recoveryPercent: opts.Faw5.RecoveryPercent,
			volumeMB:        int(opts.Faw5.VolumeSize >> 20),
		})
		level := 6
		switch opts.Faw5.Level {
		case faw5.LevelFast:
			level = 1
		case faw5.LevelBest:
			level = 9
		}
		if err := packFAW5(pctx, roots, tmpTarget, level, nil); err != nil {
			return st, err
		}
		if n := faw5.VolumeCount(tmpTarget); n > 0 {
			parts := faw5.VolumePaths(tmpTarget, n)
			defer func() {
				for _, p := range parts {
					os.Remove(p)
				}
			}()
			finals := faw5.VolumePaths(dstAbs, n)
			if !opts.Overwrite {
				for _, p := range finals {
					if _, err := os.Lstat(p); err == nil {
						return st, errors.New(tr("Файл назначения уже существует; выберите другое имя"))
					}
				}
			}
			published := make([]string, 0, n)
			for i := range parts {
				if err := publishReplaceFile(parts[i], finals[i]); err != nil {
					for _, p := range published {
						os.Remove(p)
					}
					return st, err
				}
				published = append(published, finals[i])
				if info, err := os.Stat(finals[i]); err == nil {
					st.OutputBytes += uint64(info.Size())
				}
			}
			if oldN := faw5.VolumeCount(dstAbs); opts.Overwrite && oldN > n {
				oldParts := faw5.VolumePaths(dstAbs, oldN)
				for _, p := range oldParts[n:] {
					os.Remove(p)
				}
			}
			if opts.Overwrite {
				os.Remove(dstAbs)
			}
			progress(100, tr("Готово: ")+finals[0])
			return st, nil
		}
	case "faw4":
		pctx := withFAW4Options(ctx, faw4Options{Password: string(opts.OutputPassword)})
		if err := pack(pctx, roots, tmpTarget, "faw4", 6, nil); err != nil {
			return st, err
		}
	case "zip":
		if err := pack(ctx, roots, tmpTarget, "zip", 6, nil); err != nil {
			return st, err
		}
	case "fawarc":
		tmpZip, err := reserveTempPath(filepath.Dir(dstAbs), ".fawusk-convert-*.zip")
		if err != nil {
			return st, err
		}
		defer os.Remove(tmpZip)
		if err := pack(ctx, roots, tmpZip, "zip", 6, nil); err != nil {
			return st, err
		}
		_, err = facade.Convert(ctx, tmpZip, tmpTarget, facade.ConvertOptions{Format: "fawarc", Overwrite: true})
		if err != nil {
			return st, faw5Error(err)
		}
	}
	if err := publishReplaceFile(tmpTarget, dstAbs); err != nil {
		return st, err
	}
	if out, err := os.Stat(dstAbs); err == nil {
		st.OutputBytes = uint64(out.Size())
	}
	progress(100, tr("Готово: ")+dstAbs)
	return st, nil
}
