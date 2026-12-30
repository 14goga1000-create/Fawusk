package main

// ExternalReader mirrors FawReader for the native read-only external formats
// (RAR, 7z, ISO 9660, TAR and gzip/bzip2/xz/zstd streams). It exposes the
// same catalogue and streaming-entry callbacks so nested container scanning
// can reuse the ordinary extraction sink without writing target entries to
// disk. It is a read-only format adapter, not an antivirus.
import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

type ExternalReader struct {
	Path       string
	Kind       int
	FormatName string
}

func NewExternalReader(p string) (*ExternalReader, error) {
	v, e := archiveVersion(p)
	if e != nil {
		return nil, e
	}
	if !supportedExternal(v) {
		return nil, errors.New(tr("Неподдерживаемая версия архива"))
	}
	return &ExternalReader{Path: p, Kind: v, FormatName: archiveFormatName(p)}, nil
}

func (r *ExternalReader) List(ctx context.Context) ([]archiveEntry, error) {
	ctx = context.WithValue(ctx, avContextKey{}, (*avRun)(nil))
	ctx = context.WithValue(ctx, entryStreamFactoryKey{}, entryStreamFactory(nil))
	ctx = context.WithValue(ctx, selectionKey{}, "")
	return scanExternalCatalogue(ctx, r.Path, r.Kind, nil)
}

// ReadAll streams every entry through consumer. Entries are validated and
// decoded exactly like ordinary extraction, but their bytes are delivered to
// consumer instead of destination files. consumer is called once per regular
// file; a non-nil error from consumer aborts the scan.
func (r *ExternalReader) ReadAll(ctx context.Context, consumer func(archiveEntry) (io.WriteCloser, error), progress report) error {
	if consumer == nil {
		return errors.New("nil consumer")
	}
	entries, e := r.List(ctx)
	if e != nil {
		return e
	}
	metadata := make(map[string]archiveEntry, len(entries))
	for _, entry := range entries {
		metadata[entry.Name] = entry
		avVisitMetadata(ctx, entry)
	}
	factory := entryStreamFactory(func(name string) (io.WriteCloser, error) {
		entry, ok := metadata[name]
		if !ok || entry.Directory {
			return nil, errors.New(tr("Файл отсутствует в архиве"))
		}
		return consumer(entry)
	})
	ctx = context.WithValue(ctx, avContextKey{}, (*avRun)(nil))
	ctx = context.WithValue(ctx, entryStreamFactoryKey{}, factory)
	return unpack(ctx, r.Path, "", progress)
}

func (r *ExternalReader) OpenEntry(ctx context.Context, name string) (io.ReadCloser, error) {
	entries, e := r.List(ctx)
	if e != nil {
		return nil, e
	}
	found := false
	for _, a := range entries {
		if a.Name == name && !a.Directory {
			found = true
		}
	}
	if !found {
		return nil, errors.New(tr("Файл отсутствует в архиве"))
	}
	ctx, cancel := context.WithCancel(ctx)
	ctx = context.WithValue(ctx, selectionKey{}, name)
	pr, pw := io.Pipe()
	go func() {
		e := r.ReadAll(ctx, func(a archiveEntry) (io.WriteCloser, error) {
			if a.Name != name {
				return discardCloser{io.Discard}, nil
			}
			return &pipeEntryWriter{pw}, nil
		}, nil)
		pw.CloseWithError(e)
	}()
	return &fawEntryStream{pr, cancel}, nil
}

// TempExternalReader owns a private Temp root holding only the inert nested
// container bytes; Close removes that root. Callers do not get a path API.
type TempExternalReader struct {
	*ExternalReader
	root string
}

// OpenExternalReaderBytes materialises an inert external-container payload in
// a private owned Temp root so the path/ReaderAt-based native readers can
// decode it, and returns a streaming reader. name is the original entry name
// (used for detection fallback and for naming a single compressed stream's
// exposed entry). Only the compressed container bytes are written; decoded
// entries are delivered to ReadAll consumers and never written to disk.
func OpenExternalReaderBytes(data []byte, name string) (*TempExternalReader, error) {
	if len(data) == 0 {
		return nil, errors.New(tr("Пустой путь в архиве"))
	}
	ext := strings.ToLower(filepath.Ext(strings.ReplaceAll(name, "\\", "/")))
	kind := 0
	if len(data) >= 32774 && string(data[32769:32774]) == "CD001" {
		kind = archiveISO
	} else {
		head := data[:min(512, len(data))]
		kind = detectExternalKind(nil, head, ext)
	}
	if !supportedExternal(kind) {
		return nil, errors.New(tr("Неподдерживаемая версия архива"))
	}
	base := filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	var clean strings.Builder
	for i, r := range base {
		if i >= 180 {
			break
		}
		if r < 32 || r == utf8.RuneError || strings.ContainsRune(`<>:"/\|?*`, r) {
			clean.WriteByte('_')
		} else {
			clean.WriteRune(r)
		}
	}
	base = clean.String()
	if base == "" || base == "." || base == ".." {
		base = "container.bin"
	}
	root, e := createPreviewRoot()
	if e != nil {
		return nil, e
	}
	p := filepath.Join(root, base)
	if e = os.WriteFile(p, data, 0600); e != nil {
		cleanupPreviewRoot(root)
		return nil, e
	}
	er, e := NewExternalReader(p)
	if e != nil {
		cleanupPreviewRoot(root)
		return nil, e
	}
	return &TempExternalReader{ExternalReader: er, root: root}, nil
}

func (t *TempExternalReader) Close() error {
	if t == nil || t.root == "" {
		return nil
	}
	root := t.root
	t.root = ""
	return cleanupPreviewRoot(root)
}
