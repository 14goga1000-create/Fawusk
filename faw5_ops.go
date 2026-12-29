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
	info, err := os.Lstat(abs)
	if err != nil {
		return stats, err
	}
	if !info.Mode().IsRegular() {
		return stats, errors.New(tr("Архив не является обычным файлом"))
	}
	if len(req.Changes) == 0 {
		return stats, errors.New(tr("Не указаны изменения архива"))
	}
	for i := range req.Changes {
		if err := faw5ChangeValidate(req.Changes[i]); err != nil {
			return stats, err
		}
	}
	if faw5SettingsFrom(ctx).password != "" {
		// checked again by openFAW5 below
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
	if _, err := os.Stat(srcAbs); err != nil {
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
	if direct && target != "faw4" {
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
		st, err = facade.Convert(ctx, srcAbs, tmp, opts)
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
		pctx := withFAW5Password(ctx, string(opts.OutputPassword))
		if opts.Faw5.Codec != 0 {
			pctx = withFAW5Settings(pctx, faw5Settings{password: string(opts.OutputPassword), codec: opts.Faw5.Codec})
		}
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
