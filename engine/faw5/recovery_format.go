package faw5

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
)

const (
	recoveryFooterSize = 64
	recoveryVersion    = 1
	parityEntrySize    = 24
	// maxRecoveryParityBlocks bounds the parity table of an archive created
	// by this implementation: recovery groups hold at least 20 chunks
	// (5% recovery) and an archive has at most maxCount chunks.
	maxRecoveryParityBlocks = (maxCount + 19) / 20
)

var recoveryFooterMagic = [8]byte{'F', 'A', 'W', '5', 'R', 'E', 'C', '1'}

type recoveryFooter struct {
	percent        int
	hdrLen         int
	mainSize       uint64
	dupHdrOff      uint64
	dupMetaOff     uint64
	parityTableOff uint64
	parityDataOff  uint64
	metaLen        uint64
	parityBlocks   uint32
}

func putRecoveryFooter(dst []byte, f recoveryFooter) {
	for i := range dst[:recoveryFooterSize] {
		dst[i] = 0
	}
	copy(dst[0:8], recoveryFooterMagic[:])
	dst[8] = recoveryVersion
	dst[9] = byte(f.percent)
	binary.LittleEndian.PutUint16(dst[10:12], uint16(f.hdrLen))
	binary.LittleEndian.PutUint64(dst[12:20], f.mainSize)
	binary.LittleEndian.PutUint64(dst[20:28], f.dupHdrOff)
	binary.LittleEndian.PutUint64(dst[28:36], f.dupMetaOff)
	binary.LittleEndian.PutUint64(dst[36:44], f.parityTableOff)
	binary.LittleEndian.PutUint64(dst[44:52], f.parityDataOff)
	binary.LittleEndian.PutUint64(dst[52:60], f.metaLen)
	binary.LittleEndian.PutUint32(dst[60:64], f.parityBlocks)
}

func parseRecoveryFooter(b []byte, size int64) (recoveryFooter, error) {
	var f recoveryFooter
	if len(b) != recoveryFooterSize || size < 0 {
		return f, ErrCorrupt
	}
	for i := 0; i < 8; i++ {
		if b[i] != recoveryFooterMagic[i] {
			return f, ErrCorrupt
		}
	}
	if b[8] != recoveryVersion {
		return f, ErrCorrupt
	}
	f.percent = int(b[9])
	f.hdrLen = int(binary.LittleEndian.Uint16(b[10:12]))
	f.mainSize = binary.LittleEndian.Uint64(b[12:20])
	f.dupHdrOff = binary.LittleEndian.Uint64(b[20:28])
	f.dupMetaOff = binary.LittleEndian.Uint64(b[28:36])
	f.parityTableOff = binary.LittleEndian.Uint64(b[36:44])
	f.parityDataOff = binary.LittleEndian.Uint64(b[44:52])
	f.metaLen = binary.LittleEndian.Uint64(b[52:60])
	f.parityBlocks = binary.LittleEndian.Uint32(b[60:64])
	if err := validateRecoveryFooter(f, size); err != nil {
		return recoveryFooter{}, err
	}
	return f, nil
}

func validateRecoveryFooter(f recoveryFooter, size int64) error {
	if f.percent < 1 || f.percent > 5 || f.parityBlocks == 0 || f.parityBlocks > maxCount {
		return ErrCorrupt
	}
	if f.hdrLen != HeaderSize && f.hdrLen != HeaderSize+CryptoHeaderSize {
		return ErrCorrupt
	}
	if f.metaLen == 0 || f.metaLen > uint64(maxCount)*(36+ChunkEntrySize+4+ChunkEntrySize) {
		return ErrCorrupt
	}
	if f.mainSize < HeaderSize+TrailerSize || uint64(size) < uint64(recoveryFooterSize) || f.mainSize > uint64(size)-recoveryFooterSize {
		return ErrCorrupt
	}
	recoveryLen := uint64(size) - uint64(recoveryFooterSize) - f.mainSize
	if f.dupHdrOff != 0 || f.dupMetaOff != uint64(f.hdrLen) {
		return ErrCorrupt
	}
	tableOff := f.dupMetaOff + f.metaLen
	if f.parityTableOff != tableOff {
		return ErrCorrupt
	}
	if f.parityBlocks > maxRecoveryParityBlocks {
		return ErrCorrupt
	}
	tableLen := uint64(f.parityBlocks) * parityEntrySize
	if tableLen/parityEntrySize != uint64(f.parityBlocks) || tableOff > recoveryLen || tableLen > recoveryLen-tableOff {
		return ErrCorrupt
	}
	if f.parityDataOff < tableOff+tableLen || f.parityDataOff > recoveryLen {
		return ErrCorrupt
	}
	if f.parityDataOff == recoveryLen {
		return ErrCorrupt
	}
	return nil
}

func parseFooterAt(ra io.ReaderAt, size int64) (recoveryFooter, error) {
	if ra == nil || size < recoveryFooterSize {
		return recoveryFooter{}, ErrCorrupt
	}
	buf := make([]byte, recoveryFooterSize)
	if err := readAtExact(ra, size-recoveryFooterSize, buf); err != nil {
		return recoveryFooter{}, ErrCorrupt
	}
	return parseRecoveryFooter(buf, size)
}

type parityEntry struct {
	firstChunk uint32
	chunkCount uint32
	dataOff    uint64
	dataLen    uint64
}

type recoveryInfo struct {
	footer recoveryFooter
	table  []parityEntry
}

func readRecoveryInfo(ra io.ReaderAt, size int64, f recoveryFooter) (*recoveryInfo, error) {
	if err := validateRecoveryFooter(f, size); err != nil {
		return nil, err
	}
	recoveryLen := uint64(size) - recoveryFooterSize - f.mainSize
	tableLen := int64(uint64(f.parityBlocks) * parityEntrySize)
	br := bufio.NewReaderSize(io.NewSectionReader(ra, int64(f.mainSize+f.parityTableOff), tableLen), 16<<10)
	table := make([]parityEntry, f.parityBlocks)
	prevEnd := f.parityDataOff
	var ent [parityEntrySize]byte
	for i := range table {
		if _, err := io.ReadFull(br, ent[:]); err != nil {
			return nil, ErrCorrupt
		}
		e := parityEntry{
			firstChunk: binary.LittleEndian.Uint32(ent[0:4]),
			chunkCount: binary.LittleEndian.Uint32(ent[4:8]),
			dataOff:    binary.LittleEndian.Uint64(ent[8:16]),
			dataLen:    binary.LittleEndian.Uint64(ent[16:24]),
		}
		if e.chunkCount == 0 || e.dataLen == 0 || e.dataOff < prevEnd || e.dataOff > recoveryLen {
			return nil, ErrCorrupt
		}
		if e.dataLen > recoveryLen-e.dataOff {
			return nil, ErrCorrupt
		}
		prevEnd = e.dataOff + e.dataLen
		table[i] = e
	}
	if prevEnd != recoveryLen {
		return nil, ErrCorrupt
	}
	return &recoveryInfo{footer: f, table: table}, nil
}

var errNoRecovery = errors.New("faw5: archive has no recovery records")
