package facade

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"engine/v2/archive"
	"engine/v2/faw5"
	"engine/v2/internal/contextx"
	"engine/v2/internal/zip"
)

func stageFawarc(ctx contextx.Context, src, stage string, lim archive.ExtractLimits) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	a, err := archive.OpenReaderAtContext(ctx, f, info.Size())
	if err != nil {
		return err
	}
	defer a.Close()
	err = a.ExtractTo(stage, archive.ExtractOptions{Overwrite: true, Limits: lim})
	if errors.Is(err, archive.ErrNotFound) && len(a.Entries()) == 0 {
		return nil
	}
	return err
}

func stageFaw5(ctx contextx.Context, src, stage string, password []byte, lim archive.ExtractLimits) error {
	a, err := faw5.Open(src, faw5.OpenOptions{Password: password})
	if err != nil {
		return err
	}
	defer a.Close()
	if err := ctx.Err(); err != nil {
		return err
	}
	return a.ExtractTo(stage, faw5.ExtractOptions{Overwrite: true, Limits: faw5.ExtractLimits(lim)})
}

func stageZip(ctx contextx.Context, src, stage string, lim archive.ExtractLimits) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	zr, err := zip.NewReader(f, info.Size())
	if err != nil {
		return err
	}
	lim = lim.Normalize()
	var count, total uint64
	var dirTimes []stageDirTime
	for _, zf := range zr.Files {
		if err := ctx.Err(); err != nil {
			return err
		}
		if zf.Encrypted {
			return fmt.Errorf("facade: zip entry %q is encrypted", zf.Name)
		}
		if zf.Unsupported {
			return fmt.Errorf("facade: zip entry %q uses an unsupported method", zf.Name)
		}
		clean := strings.TrimSuffix(zf.Name, "/")
		if err := archive.ValidatePath(clean); err != nil {
			return err
		}
		count++
		if lim.MaxFiles > 0 && count > uint64(lim.MaxFiles) {
			return fmt.Errorf("%w: too many entries", archive.ErrLimit)
		}
		if lim.MaxDepth > 0 && strings.Count(clean, "/")+1 > lim.MaxDepth {
			return fmt.Errorf("%w: path too deep", archive.ErrLimit)
		}
		target := filepath.Join(stage, filepath.FromSlash(clean))
		if zf.IsDir {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			dirTimes = append(dirTimes, stageDirTime{target, zf.Modified})
			continue
		}
		if err := stageZipFile(zf, target, &total, lim); err != nil {
			return err
		}
	}
	for i := len(dirTimes) - 1; i >= 0; i-- {
		if !dirTimes[i].mod.IsZero() {
			_ = os.Chtimes(dirTimes[i].path, dirTimes[i].mod, dirTimes[i].mod)
		}
	}
	return nil
}

type stageDirTime struct {
	path string
	mod  time.Time
}

func stageZipFile(zf *zip.File, target string, total *uint64, lim archive.ExtractLimits) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	rc, err := zf.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	capBytes := uint64(1<<63 - 1)
	if lim.MaxEntryBytes > 0 {
		capBytes = lim.MaxEntryBytes
	}
	if lim.MaxTotalBytes > 0 {
		remain := lim.MaxTotalBytes - *total
		if capBytes > remain {
			capBytes = remain
		}
	}
	n, copyErr := io.Copy(out, io.LimitReader(rc, int64(capBytes)+1))
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(target)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(target)
		return closeErr
	}
	if n > int64(capBytes) {
		_ = os.Remove(target)
		return fmt.Errorf("%w: entry %q too large", archive.ErrLimit, zf.Name)
	}
	*total += uint64(n)
	if !zf.Modified.IsZero() {
		_ = os.Chtimes(target, zf.Modified, zf.Modified)
	}
	_ = os.Chmod(target, 0o644)
	return nil
}

func packConvertedZip(ctx contextx.Context, dst *os.File, stage string) error {
	zw := zip.NewWriterOptions(dst, zip.WriterOptions{})
	walkErr := filepath.WalkDir(stage, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if path == stage {
			return nil
		}
		rel, err := filepath.Rel(stage, path)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		if d.IsDir() {
			fw, err := zw.Create(name+"/", 0, info.ModTime())
			if err != nil {
				return err
			}
			return fw.Close()
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("facade: unsupported file %q", name)
		}
		fw, err := zw.Create(name, 8, info.ModTime())
		if err != nil {
			return err
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(convertCtxWriter{w: fw, ctx: ctx}, in)
		in.Close()
		closeErr := fw.Close()
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	})
	closeErr := zw.Close()
	if walkErr != nil {
		return walkErr
	}
	return closeErr
}

type convertCtxWriter struct {
	w   io.Writer
	ctx contextx.Context
}

func (c convertCtxWriter) Write(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.w.Write(p)
}
