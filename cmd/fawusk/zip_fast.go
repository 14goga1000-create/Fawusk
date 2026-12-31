package main

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"engine/v2/zipfast"
)

func zipRecords(ctx context.Context, zr *zip.Reader, zf *zipfast.Reader) ([]zipRecord, uint64, error) {
	if zf != nil {
		return zipRecordsFast(ctx, zf)
	}
	return zipRecordsStd(ctx, zr)
}

func zipRecordsFast(ctx context.Context, zf *zipfast.Reader) ([]zipRecord, uint64, error) {
	limits := extractLimitsFrom(ctx)
	metas := zf.Entries()
	if len(metas) > limits.MaxFiles {
		if limits.MaxFiles == maxFiles {
			return nil, 0, errors.New("слишком много записей ZIP")
		}
		return nil, 0, limits.filesError()
	}
	guard := newNameGuard()
	guard.byteLimit = maxDirectory
	seen := map[string]archiveEntry{}
	records := make([]zipRecord, 0, len(metas))
	var total uint64
	for _, e := range metas {
		if e := check(ctx); e != nil {
			return nil, 0, e
		}
		name := e.Name
		dir := e.IsDir || strings.HasSuffix(name, "/")
		clean, err := safeName(name)
		if err != nil {
			return nil, 0, err
		}
		if err := limits.checkDepth(clean); err != nil {
			return nil, 0, err
		}
		if e.Mode&(os.ModeSymlink|os.ModeDevice|os.ModeNamedPipe|os.ModeSocket) != 0 || (!dir && e.Mode != 0 && !e.Mode.IsRegular()) {
			return nil, 0, errors.New("ZIP содержит ссылку или специальный файл")
		}
		if e.Encrypted && e.Method == zipfast.MethodStore+99 && !e.AES {
			return nil, 0, errors.New("invalid AES ZIP entry")
		}
		if !e.Encrypted && e.Method != zipfast.MethodStore && e.Method != zipfast.MethodDeflate {
			return nil, 0, fmt.Errorf("ZIP method %d is not supported", e.Method)
		}
		a := archiveEntry{Name: clean, Size: e.Size, Directory: dir, SizeKnown: !dir, DateKnown: !e.Modified.IsZero(), Modified: e.Modified.Unix()}
		if dir && a.Size != 0 {
			return nil, 0, errors.New("ZIP-каталог содержит ненулевой размер данных")
		}
		if a.Size > limits.MaxEntryBytes || a.Size > limits.MaxTotalBytes-total {
			return nil, 0, limits.sizeError()
		}
		key := strings.ToLower(clean)
		if old, ok := seen[key]; ok {
			if old.Directory && a.Directory && old.Name == clean {
				continue
			}
			return nil, 0, errors.New("дублирующиеся или конфликтующие имена ZIP")
		}
		if e := guard.validate(clean, dir); e != nil {
			return nil, 0, e
		}
		seen[key] = a
		if !dir {
			total += a.Size
		}
		fn := name
		rec := zipRecord{entry: a, open: func() (io.ReadCloser, error) { return zf.Open(fn) }, modified: e.Modified, name: clean, size: e.Size, mode: e.Mode}
		records = append(records, rec)
	}
	return records, total, nil
}
