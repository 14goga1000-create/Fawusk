package faw5

import (
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// RecoveryStats describes repairs performed by Recover or RecoverFile.
type RecoveryStats struct {
	RepairedChunks    int
	RepairedBytes     uint64
	ParityBlocksUsed  int
	MetadataRecovered bool
	OutputBytes       uint64
}

// ErrNoRecovery is returned when recovery data is requested from an archive
// packed without recovery records.
var ErrNoRecovery = errNoRecovery

// HasRecovery reports whether the archive carries recovery records.
func (a *Archive) HasRecovery() bool {
	return a != nil && a.recovery != nil
}

// RecoveryPercent reports the configured recovery overhead, or 0 if none.
func (a *Archive) RecoveryPercent() int {
	if a == nil || a.recovery == nil {
		return 0
	}
	return a.recovery.footer.percent
}

func validateRecoveredChunk(a *Archive, index int, stored []byte) ([]byte, bool) {
	if index < 0 || index >= len(a.chunks) {
		return nil, false
	}
	c := a.chunks[index]
	if len(stored) != int(c.storedLen) {
		return nil, false
	}
	data := stored
	if a.h.flags&flagEncrypted != 0 {
		var err error
		data, err = a.crypto.openChunk(uint32(index), stored)
		if err != nil {
			return nil, false
		}
	}
	raw, err := decodeChunkData(c.codec, int(c.rawLen), data)
	if err != nil || len(raw) != int(c.rawLen) {
		return nil, false
	}
	h := a.crypto.hashChunk(raw)
	return raw, subtle.ConstantTimeCompare(h[:], c.hash[:]) == 1
}

func readStoredChunk(a *Archive, index int) ([]byte, error) {
	c := a.chunks[index]
	buf := make([]byte, int(c.storedLen))
	if err := readAtExact(a.ra, a.payloadBase+int64(c.offset), buf); err != nil {
		return nil, err
	}
	return buf, nil
}

func validateRecoveryTable(info *recoveryInfo, chunks []chunkMeta) error {
	next := 0
	for _, p := range info.table {
		if p.chunkCount == 0 || int(p.firstChunk) != next {
			return ErrCorrupt
		}
		if next+int(p.chunkCount) > len(chunks) {
			return ErrCorrupt
		}
		var maxStored uint32
		for i := next; i < next+int(p.chunkCount); i++ {
			if chunks[i].storedLen > maxStored {
				maxStored = chunks[i].storedLen
			}
		}
		if p.dataLen < uint64(maxStored) {
			return ErrCorrupt
		}
		next += int(p.chunkCount)
	}
	if next != len(chunks) {
		return ErrCorrupt
	}
	return nil
}

// Recover verifies payload chunks and writes a repaired archive to dst using
// parity records. At most one damaged chunk per parity group can be rebuilt.
func (a *Archive) Recover(dst io.Writer) (RecoveryStats, error) {
	var st RecoveryStats
	if a == nil {
		return st, errors.New("faw5: nil archive")
	}
	if a.closed {
		return st, fs.ErrClosed
	}
	if a.recovery == nil {
		return st, ErrNoRecovery
	}
	if dst == nil {
		return st, errors.New("faw5: nil writer")
	}
	info := a.recovery
	mainSize := int64(info.footer.mainSize)
	if err := validateRecoveryTable(info, a.chunks); err != nil {
		return st, err
	}
	repaired := make(map[int][]byte)
	for _, p := range info.table {
		first := int(p.firstChunk)
		count := int(p.chunkCount)
		stored := make([][]byte, count)
		badCount := 0
		badIndex := -1
		for j := 0; j < count; j++ {
			idx := first + j
			data, err := readStoredChunk(a, idx)
			if err != nil {
				return st, err
			}
			stored[j] = data
			if _, ok := validateRecoveredChunk(a, idx, data); !ok {
				badCount++
				badIndex = idx
			}
		}
		if badCount == 0 {
			continue
		}
		if badCount > 1 {
			return st, ErrCorrupt
		}
		parity := make([]byte, p.dataLen)
		if err := readAtExact(a.ra, mainSize+int64(p.dataOff), parity); err != nil {
			return st, err
		}
		for j := 0; j < count; j++ {
			if first+j == badIndex {
				continue
			}
			for k, b := range stored[j] {
				parity[k] ^= b
			}
		}
		c := a.chunks[badIndex]
		if uint64(c.storedLen) > p.dataLen {
			return st, ErrCorrupt
		}
		cand := append([]byte(nil), parity[:c.storedLen]...)
		if _, ok := validateRecoveredChunk(a, badIndex, cand); !ok {
			return st, ErrCorrupt
		}
		repaired[badIndex] = cand
		st.RepairedChunks++
		st.RepairedBytes += uint64(c.rawLen)
		st.ParityBlocksUsed++
	}
	var written int64
	emit := func(p []byte) error {
		if err := writeAll(dst, p); err != nil {
			return err
		}
		written += int64(len(p))
		return nil
	}
	if err := emit(a.hdrBytes); err != nil {
		return st, err
	}
	if a.h.flags&flagEncrypted != 0 {
		if err := emit(a.cryptoBytes); err != nil {
			return st, err
		}
	}
	for i := range a.chunks {
		data, ok := repaired[i]
		if !ok {
			var err error
			data, err = readStoredChunk(a, i)
			if err != nil {
				return st, err
			}
		}
		if err := emit(data); err != nil {
			return st, err
		}
	}
	if err := emit(a.rawMeta); err != nil {
		return st, err
	}
	hasher := sha256.New()
	hasher.Write(a.hdrBytes)
	if a.h.flags&flagEncrypted != 0 {
		hasher.Write(a.cryptoBytes)
	}
	hasher.Write(a.rawMeta)
	trailer := hasher.Sum(nil)
	if err := emit(trailer); err != nil {
		return st, err
	}
	if written != mainSize {
		return st, ErrCorrupt
	}
	recLen := a.size - recoveryFooterSize - mainSize
	if recLen < 0 {
		return st, ErrCorrupt
	}
	copied, err := io.Copy(dst, io.NewSectionReader(a.ra, mainSize, recLen))
	if err != nil {
		return st, err
	}
	if copied != recLen {
		return st, io.ErrShortWrite
	}
	written += copied
	footerOff := a.size - recoveryFooterSize
	footer := make([]byte, recoveryFooterSize)
	if err := readAtExact(a.ra, footerOff, footer); err != nil {
		return st, err
	}
	if err := emit(footer); err != nil {
		return st, err
	}
	st.OutputBytes = uint64(written)
	return st, nil
}

func openArchiveRecovered(ra io.ReaderAt, size int64, opts OpenOptions) (*Archive, error) {
	footer, err := parseFooterAt(ra, size)
	if err != nil {
		return nil, err
	}
	mainSize := int64(footer.mainSize)
	hdrBuf := make([]byte, int(footer.hdrLen))
	if err := readAtExact(ra, mainSize+int64(footer.dupHdrOff), hdrBuf); err != nil {
		return nil, err
	}
	hdrBytes := append([]byte(nil), hdrBuf[:HeaderSize]...)
	h, err := parseHeader(hdrBytes, mainSize)
	if err != nil {
		return nil, err
	}
	if h.flags&flagRecovery == 0 {
		return nil, ErrCorrupt
	}
	wantHdrLen := HeaderSize
	if h.flags&flagEncrypted != 0 {
		wantHdrLen += CryptoHeaderSize
	}
	if int(footer.hdrLen) != wantHdrLen {
		return nil, ErrCorrupt
	}
	payloadBase := int64(HeaderSize)
	var cryptoBytes []byte
	var cctx *cryptoContext
	if h.flags&flagEncrypted != 0 {
		cryptoBytes = append([]byte(nil), hdrBuf[HeaderSize:HeaderSize+CryptoHeaderSize]...)
		cctx, err = readCryptoHeader(cryptoBytes, opts.Password)
		if err != nil {
			return nil, err
		}
		cctx.keyed = h.flags&flagKeyedDedup != 0
		payloadBase += CryptoHeaderSize
	} else {
		cctx = &cryptoContext{}
	}
	if int64(footer.metaLen) < 0 || int64(footer.metaLen) > int64(int(^uint(0)>>1)) {
		return nil, ErrCorrupt
	}
	rawMetaLen := int64(footer.metaLen)
	expected := mainSize - int64(h.indexOffset) - TrailerSize
	if expected != rawMetaLen || rawMetaLen < 0 {
		return nil, ErrCorrupt
	}
	rawMeta := make([]byte, int(rawMetaLen))
	if err := readAtExact(ra, mainSize+int64(footer.dupMetaOff), rawMeta); err != nil {
		return nil, err
	}
	recInfo, err := readRecoveryInfo(ra, size, footer)
	if err != nil {
		return nil, err
	}
	var plainMeta []byte
	if h.flags&flagEncrypted != 0 {
		plainMeta, err = cctx.openMetadata(rawMeta)
		if err != nil {
			return nil, err
		}
	} else {
		plainMeta = rawMeta
	}
	entries, recs, refs, chunks, err := parseMetadata(plainMeta, h.fileCount, h.chunkCount)
	if err != nil {
		return nil, err
	}
	if err := validateLayout(h, entries, recs, refs, chunks, mainSize); err != nil {
		return nil, err
	}
	a := &Archive{
		ra: ra, size: size, h: h, entries: entries,
		byName: make(map[string]int, len(entries)), recs: recs, refs: refs,
		chunks: chunks, payloadBase: payloadBase, metaStart: int64(h.indexOffset),
		metaLen: int(rawMetaLen), hdrBytes: hdrBytes, cryptoBytes: cryptoBytes,
		metaPlain: append([]byte(nil), plainMeta...), rawMeta: rawMeta,
		recovery: recInfo, crypto: cctx, recovered: true,
	}
	for i, e := range entries {
		a.byName[e.Name] = i
	}
	hasher := sha256.New()
	hasher.Write(hdrBytes)
	if h.flags&flagEncrypted != 0 {
		hasher.Write(cryptoBytes)
	}
	hasher.Write(rawMeta)
	copy(a.trailer[:], hasher.Sum(nil))
	return a, nil
}

// RecoverFile verifies and repairs a single-file FAW 5 archive in place. The
// optional OpenOptions password is needed for encrypted archives.
func RecoverFile(path string, opts ...OpenOptions) (RecoveryStats, error) {
	var st RecoveryStats
	if path == "" {
		return st, errors.New("faw5: empty path")
	}
	var o OpenOptions
	if len(opts) > 0 {
		o = opts[0]
	}
	if updateFileIsVolume(path) {
		return recoverVolumeFile(path, o)
	}
	f, err := os.Open(path)
	if err != nil {
		return st, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return st, err
	}
	if !info.Mode().IsRegular() {
		f.Close()
		return st, errors.New("faw5: not a regular file")
	}
	a, err := openArchive(f, info.Size(), o)
	recovered := false
	if err != nil {
		if !errors.Is(err, ErrCorrupt) {
			f.Close()
			return st, err
		}
		a, err = openArchiveRecovered(f, info.Size(), o)
		if err != nil {
			f.Close()
			return st, err
		}
		recovered = true
	} else if a.recovery == nil {
		f.Close()
		return st, ErrNoRecovery
	}
	if !recovered {
		if verr := a.Verify(); verr == nil {
			f.Close()
			return st, nil
		}
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".faw5-recover-*")
	if err != nil {
		f.Close()
		return st, err
	}
	tmpName := tmp.Name()
	keep := false
	defer func() {
		tmp.Close()
		if !keep {
			os.Remove(tmpName)
		}
	}()
	st, err = a.Recover(tmp)
	if err != nil {
		f.Close()
		return st, err
	}
	if recovered {
		st.MetadataRecovered = true
	}
	if err := tmp.Close(); err != nil {
		f.Close()
		return st, err
	}
	if !recovered && st.RepairedChunks == 0 {
		f.Close()
		return st, nil
	}
	if err := os.Chmod(tmpName, info.Mode().Perm()); err != nil {
		f.Close()
		return st, err
	}
	f.Close()
	if err := os.Rename(tmpName, path); err != nil {
		return st, err
	}
	keep = true
	return st, nil
}

func recoverVolumeFile(path string, o OpenOptions) (RecoveryStats, error) {
	var st RecoveryStats
	first := path
	if _, ok := parseVolumeFirst(first); !ok {
		first = volumePartName(first, 1)
	}
	base, vr, partSize, _, err := openVolumeFiles(first)
	if err != nil {
		return st, err
	}
	defer vr.Close()
	a, err := openArchive(vr, vr.total, o)
	recovered := false
	if err != nil {
		if !errors.Is(err, ErrCorrupt) {
			return st, err
		}
		a, err = openArchiveRecovered(vr, vr.total, o)
		if err != nil {
			return st, err
		}
		recovered = true
	} else if a.recovery == nil {
		return st, ErrNoRecovery
	}
	if !recovered {
		if verr := a.Verify(); verr == nil {
			return st, nil
		}
	}
	info, err := os.Stat(volumePartName(base, 1))
	if err != nil {
		return st, err
	}
	dir := filepath.Dir(base)
	tmp, err := os.CreateTemp(dir, ".faw5-recover-*")
	if err != nil {
		return st, err
	}
	tmpName := tmp.Name()
	defer func() {
		tmp.Close()
		os.Remove(tmpName)
	}()
	st, err = a.Recover(tmp)
	if err != nil {
		return st, err
	}
	if recovered {
		st.MetadataRecovered = true
	}
	if err := tmp.Close(); err != nil {
		return st, err
	}
	if !recovered && st.RepairedChunks == 0 {
		return st, nil
	}
	volSize := partSize
	if volSize <= 0 {
		volSize = DefaultVolumeSize
	}
	parts, err := splitUpdateVolumes(tmpName, dir, volSize)
	if err != nil {
		return st, err
	}
	defer func() {
		for _, p := range parts {
			os.Remove(p)
		}
	}()
	if err := vr.Close(); err != nil {
		return st, err
	}
	if err := installVolumeParts(base, parts, info.Mode().Perm()); err != nil {
		return st, err
	}
	return st, nil
}
