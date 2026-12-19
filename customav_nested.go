package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// 1 GiB raw nested-container spool cap (var so tests can lower it). The
// declared decoded-nested budget (avNestedLimit) and all other CustomAV quotas
// stay unchanged; this only bounds the inert container bytes spooled to a
// private Temp file when a nested container itself exceeds the 16 MiB sample.
var avNestedSpoolLimit uint64 = 1 << 30

// avNestedSpool is the private Temp file holding only the inert bytes of a
// nested container larger than the 16 MiB in-memory sample. Decoded entries
// never touch disk here: they stream through avWriter/scan callbacks.
type avNestedSpool struct {
	root, path string
	file       *os.File
	size       uint64
	format     string
	kind       int
	external   bool
	zip        bool
	faw        bool
}

// avNestedInfo tells analyze() which nested container handling applies to the
// current file and where its source lives (<=16 MiB sample bytes, or the
// bounded private-Temp spool file above 16 MiB).
type avNestedInfo struct {
	format   string
	kind     int
	external bool
	zip      bool
	faw      bool
	file     *os.File
	path     string
	size     uint64
	over     bool
	tempErr  error
}

// avNestedFormat detects external nested containers (RAR/7z/ISO/TAR/compressed
// streams) through nestedKind, and ZIP/FAW through their own magic. head is up
// to 32774 sample bytes so ISO CD001@32769 and TAR headers are visible.
func avNestedFormat(name string, sample []byte) (format string, kind int, external, zipF, fawF bool) {
	head := sample
	if len(head) > 32774 {
		head = head[:32774]
	}
	if k, ok := nestedKind(name, head); ok {
		if fn := nestedFormatName(k); fn != "" {
			return fn, k, true, false, false
		}
	}
	switch avMagic(sample) {
	case "zip":
		return "zip", 0, false, true, false
	case "faw":
		return "faw", 0, false, false, true
	// Truncated/short magic that nestedKind requires more bytes for (for
	// example a 6-byte "Rar!\x1a\x07" or 2-byte gzip prefix) is still a
	// claimed external container: let walkNestedArchive report parse_error
	// instead of treating it as ordinary data.
	case "rar":
		return "rar", archiveRAR, true, false, false
	case "7z":
		return "7z", archive7z, true, false, false
	case "gzip":
		return "gzip", archiveGZ, true, false, false
	case "bzip2":
		return "bzip2", archiveBZ2, true, false, false
	case "xz":
		return "xz", archiveXZ, true, false, false
	case "zstd":
		return "zstd", archiveZST, true, false, false
	}
	return "", 0, false, false, false
}

func avWriteFull(f *os.File, b []byte) error {
	for len(b) > 0 {
		n, e := f.Write(b)
		if n > 0 {
			b = b[n:]
		}
		if e != nil {
			return e
		}
		if n == 0 {
			return io.ErrShortWrite
		}
	}
	return nil
}

func (w *avWriter) spoolFail(e error) {
	w.spoolErr = e
	w.cleanupSpool()
}

func (w *avWriter) cleanupSpool() {
	if w.spool == nil {
		return
	}
	if w.spool.file != nil {
		_ = w.spool.file.Close()
		w.spool.file = nil
	}
	if w.spool.root != "" {
		cleanupPreviewRoot(w.spool.root)
		w.spool.root = ""
	}
	w.spool = nil
}

// spoolWrite mirrors the bytes of a nested container larger than the sample
// into a bounded private Temp file so it can be decoded at Close. It runs
// after Write has stored the first 16 MiB in w.sample: sampleAdded says how
// many bytes of p were just appended to that sample, so the file receives
// w.sample (the first 16 MiB) followed by p[sampleAdded:] (the bytes beyond).
// Failures never abort byte scanning/hashing; they mark the structural reason
// (temp error or over-limit) that Close/analyze reports.
func (w *avWriter) spoolWrite(p []byte, sampleAdded int) {
	if w.depth >= avDepthLimit {
		return // scanNested* reports NESTED_DEPTH_LIMIT without decoding
	}
	if !w.spoolTried {
		if w.size <= avSampleLimit {
			return
		}
		w.spoolTried = true
		format, kind, external, zipF, fawF := avNestedFormat(w.name, w.sample)
		if format == "" {
			return // ordinary large data/text/script/PE/PDF/ELF: no spool needed
		}
		w.spoolFormat, w.spoolKind, w.spoolExternal, w.spoolZIP, w.spoolFAW = format, kind, external, zipF, fawF
		if w.size > avNestedSpoolLimit {
			w.spoolOver = true
			return
		}
		root, e := createPreviewRoot()
		if e != nil {
			w.spoolErr = e
			return
		}
		pth := filepath.Join(root, "container.bin")
		f, e := os.OpenFile(pth, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
		if e != nil {
			cleanupPreviewRoot(root)
			w.spoolErr = e
			return
		}
		w.spool = &avNestedSpool{root: root, path: pth, file: f, format: format, kind: kind, external: external, zip: zipF, faw: fawF}
		if e := avWriteFull(f, w.sample); e != nil {
			w.spoolFail(e)
			return
		}
		w.spool.size = uint64(len(w.sample))
		if sampleAdded < len(p) {
			w.spoolAppend(p[sampleAdded:])
		}
		return
	}
	if w.spool == nil || w.spoolOver || w.spoolErr != nil {
		return
	}
	w.spoolAppend(p)
}

func (w *avWriter) spoolAppend(data []byte) {
	if len(data) == 0 || w.spool == nil {
		return
	}
	if w.spool.size+uint64(len(data)) > avNestedSpoolLimit {
		w.cleanupSpool()
		w.spoolOver = true
		return
	}
	if e := avWriteFull(w.spool.file, data); e != nil {
		w.spoolFail(e)
		return
	}
	w.spool.size += uint64(len(data))
}

// nestedInfo is evaluated in Close before analyze. For full (<=16 MiB) files
// the sample bytes are the complete container; for larger files spoolOver/
// spoolErr or the bounded Temp file are reported. When spool was intentionally
// skipped at depth limit the nil file is harmless because scanNested* checks
// depth first.
func (w *avWriter) nestedInfo(full bool) *avNestedInfo {
	format, kind, external, zipF, fawF := avNestedFormat(w.name, w.sample)
	if w.spoolTried && w.spoolFormat != "" {
		format, kind, external, zipF, fawF = w.spoolFormat, w.spoolKind, w.spoolExternal, w.spoolZIP, w.spoolFAW
	}
	if format == "" {
		return nil
	}
	info := &avNestedInfo{format: format, kind: kind, external: external, zip: zipF, faw: fawF, size: w.size}
	if full {
		return info
	}
	if w.spoolOver {
		info.over = true
		return info
	}
	if w.spoolErr != nil {
		info.tempErr = w.spoolErr
		return info
	}
	if w.spool != nil {
		info.file = w.spool.file
		info.path = w.spool.path
		return info
	}
	if w.depth < avDepthLimit {
		info.tempErr = errors.New("nested container spool is unavailable")
	}
	return info
}

// markNestedReaderError converts a reader/API error (or a context cancellation
// observed in the walk) into the approved coverage reason and finding.
func (a *avRun) markNestedReaderError(p string, err error) {
	if err == nil {
		return
	}
	switch nestedErrReason(err) {
	case "nested_container_unsupported":
		a.incomplete("NESTED_CONTAINER_NOT_SCANNED", p, err.Error())
	case "nested_limit":
		a.incomplete("NESTED_SIZE_LIMIT", p, err.Error())
	case "scan_cancelled":
		a.incomplete("SCAN_CANCELLED", p, err.Error())
	default:
		a.incomplete("NESTED_READ_ERROR", p, err.Error())
	}
}

func (a *avRun) scanNestedBuiltinZIP(name string, b []byte, full bool, depth int, info *avNestedInfo) {
	if depth >= avDepthLimit {
		a.incomplete("NESTED_DEPTH_LIMIT", name, tr("Глубина вложенных контейнеров ограничена 3"))
		return
	}
	if info.over {
		a.incomplete("NESTED_ARCHIVE_LIMIT", name, tr("вложенный архив превышает безопасный лимит и не раскрыт"))
		return
	}
	if info.tempErr != nil {
		a.incomplete("NESTED_TEMP_ERROR", name, info.tempErr.Error())
		return
	}
	if full {
		a.scanNestedZIPFrom(bytes.NewReader(b), int64(len(b)), name, depth)
		return
	}
	if info.file == nil {
		a.incomplete("NESTED_TEMP_ERROR", name, "nested ZIP source is unavailable")
		return
	}
	a.scanNestedZIPFrom(info.file, int64(info.size), name, depth)
}

func (a *avRun) scanNestedBuiltinFAW(name string, b []byte, full bool, depth int, info *avNestedInfo) {
	if depth >= avDepthLimit {
		a.incomplete("NESTED_DEPTH_LIMIT", name, tr("Глубина вложенных контейнеров ограничена 3"))
		return
	}
	if info.over {
		a.incomplete("NESTED_ARCHIVE_LIMIT", name, tr("вложенный архив превышает безопасный лимит и не раскрыт"))
		return
	}
	if info.tempErr != nil {
		a.incomplete("NESTED_TEMP_ERROR", name, info.tempErr.Error())
		return
	}
	if full {
		a.scanNestedFAW(name, b, depth)
		return
	}
	if info.path == "" {
		a.incomplete("NESTED_TEMP_ERROR", name, "nested FAW source is unavailable")
		return
	}
	a.scanNestedFAWPath(name, info.path, depth)
}

// scanNestedExternal decodes RAR/7z/ISO/TAR/compressed-stream containers via
// the shared reader API. Every decoded member becomes an ordinary avWriter
// row at depth+1, so hashing, streaming byte rules, nested quotas, scripts,
// signatures, coverage and recursive nested-container detection are identical
// to top-level files. The reader validates paths/names/CRC/sizes; callback
// errors abort immediately and are mapped to the approved skipped reasons.
func (a *avRun) scanNestedExternal(name string, b []byte, full bool, depth int, info *avNestedInfo) {
	if depth >= avDepthLimit {
		a.incomplete("NESTED_DEPTH_LIMIT", name, tr("Глубина вложенных контейнеров ограничена 3"))
		return
	}
	if info.over {
		a.incomplete("NESTED_ARCHIVE_LIMIT", name, tr("вложенный архив превышает безопасный лимит и не раскрыт"))
		return
	}
	if info.tempErr != nil {
		a.incomplete("NESTED_TEMP_ERROR", name, info.tempErr.Error())
		return
	}
	format := info.format
	if format == "" {
		format = nestedFormatName(info.kind)
	}
	src := nestedSource{Name: name, KindHint: info.kind, Size: int64(info.size)}
	if full {
		src.Data = b
		src.Size = int64(len(b))
	} else {
		if info.file == nil {
			a.incomplete("NESTED_TEMP_ERROR", name, "nested container source is unavailable")
			return
		}
		src.File = info.file
		src.Size = int64(info.size)
	}
	copyBuf := make([]byte, 128<<10)
	var cbErr error
	marked := false
	_, err := walkNestedArchive(a.ctx, src, func(ctx context.Context, entry archiveEntry, open func(context.Context) (io.ReadCloser, error)) error {
		if entry.Directory {
			return nil
		}
		if e := check(ctx); e != nil {
			cbErr = e
			return e
		}
		rel := name + "!/" + entry.Name
		ext := strings.ToLower(extensionOf(entry.Name))
		if avPE[ext] {
			a.add("high", "NESTED_EXECUTABLE", rel, tr("Приложение/скрипт во вложенном ZIP"), "malware", 40)
		}
		low := strings.ToLower(entry.Name)
		if strings.Contains(low, "vbaproject.bin") || strings.Contains(low, "activex/") || strings.Contains(low, "embeddings/") {
			a.add("medium", "OFFICE_ACTIVE_CONTENT", rel, tr("Активное содержимое документа"), "review", 25)
		}
		if entry.SizeKnown && entry.Size > avNestedLimit-a.nested {
			a.incomplete("NESTED_SIZE_LIMIT", rel, tr("Вложенный файл превышает общий лимит 1 ГиБ"))
			e := errors.New(tr("Превышен лимит вложенных данных"))
			cbErr, marked = e, true
			return e
		}
		w, e := a.fileInContainer(rel, depth+1, format)
		if e != nil {
			cbErr, marked = e, true // a.file already recorded SCAN_FILE_LIMIT
			return e
		}
		aw, _ := w.(*avWriter)
		rc, e := open(ctx)
		if e != nil {
			a.markNestedReaderError(rel, e)
			cbErr, marked = e, true
			return e
		}
		_, ce := io.CopyBuffer(w, rc, copyBuf)
		rce := rc.Close()
		wce := w.Close()
		if ce == nil {
			ce = rce
		}
		if ce == nil {
			ce = wce
		}
		if ce != nil {
			if aw != nil && aw.failedReason != "" {
				// Write already recorded byte_limit/nested_limit/file quota.
				// scan_cancelled is only stored in failedReason, so mark the
				// container row too when that was the cause.
				if aw.failedReason == "scan_cancelled" {
					a.incomplete("SCAN_CANCELLED", rel, ce.Error())
				}
			} else {
				a.markNestedReaderError(rel, ce)
			}
			cbErr, marked = ce, true
			return ce
		}
		return nil
	})
	if err == nil {
		return
	}
	if cbErr != nil {
		if !marked {
			a.markNestedReaderError(name, err)
		}
		return
	}
	a.markNestedReaderError(name, err)
}
