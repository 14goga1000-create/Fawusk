package archive

import (
	faweng "engine/v2/internal/faweng"
	"engine/v2/internal/iox"
	"engine/v2/internal/syncx"
	"engine/v2/internal/sys"
)

const hardMaxIndexBytes = 256 << 20

// Open opens a FAWARC01 archive file.
func Open(path string) (*Archive, error) {
	f, err := sys.Open(path)
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	a, err := OpenReaderAt(f, st.Size())
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	a.closer = f
	return a, nil
}

// OpenReaderAt validates an archive from a ReaderAt and byte size without
// reading payload blocks.
func OpenReaderAt(ra iox.ReaderAt, size int64) (*Archive, error) {
	if ra == nil || size < int64(HeaderSize+FooterSize) {
		return nil, ErrCorrupt
	}
	var hdr [HeaderSize]byte
	if err := readAtFull(ra, hdr[:], 0); err != nil {
		return nil, wrapCorrupt(err)
	}
	if _, _, err := parseHeader(hdr[:]); err != nil {
		return nil, err
	}
	var fb [FooterSize]byte
	if err := readAtFull(ra, fb[:], size-int64(FooterSize)); err != nil {
		return nil, wrapCorrupt(err)
	}
	ft, err := parseFooter(fb[:])
	if err != nil {
		return nil, err
	}
	if ft.entryCount > HardMaxEntries || ft.indexLength > hardMaxIndexBytes {
		return nil, ErrLimit
	}
	if ft.indexOffset < uint64(HeaderSize) || ft.payloadLength > uint64(size) || ft.indexLength > uint64(size) {
		return nil, ErrCorrupt
	}
	if ft.indexOffset != uint64(HeaderSize)+ft.payloadLength {
		return nil, ErrCorrupt
	}
	if ft.indexOffset+ft.indexLength != uint64(size)-FooterSize {
		return nil, ErrCorrupt
	}
	idx := make([]byte, int(ft.indexLength))
	if len(idx) > 0 {
		if err := readAtFull(ra, idx, int64(ft.indexOffset)); err != nil {
			return nil, wrapCorrupt(err)
		}
	}
	if indexCRC(idx) != ft.indexCRC {
		return nil, ErrCorrupt
	}
	entries, err := parseIndex(idx, ft.entryCount, ft.totalData, MaxPathLen)
	if err != nil {
		return nil, err
	}
	a := &Archive{
		mu:            syncx.NewMutex(),
		ra:            ra,
		entries:       entries,
		byPath:        make(map[string]int, len(entries)),
		payloadLength: ft.payloadLength,
		totalData:     ft.totalData,
	}
	for i := range entries {
		a.byPath[entries[i].Path] = i
	}
	return a, nil
}

func (a *Archive) ensureEngine() (*faweng.Indexed, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.eng != nil || a.engErr != nil {
		return a.eng, a.engErr
	}
	if a.payloadLength == 0 {
		a.engErr = ErrCorrupt
		return nil, a.engErr
	}
	sec := iox.NewSectionReader(a.ra, HeaderSize, int64(a.payloadLength))
	idx, err := faweng.OpenIndexed(sec, int64(a.payloadLength))
	if err != nil {
		a.engErr = wrapCorrupt(err)
		return nil, a.engErr
	}
	if idx.TotalRaw() != a.totalData {
		a.engErr = ErrCorrupt
		return nil, a.engErr
	}
	a.eng = idx
	return idx, nil
}
