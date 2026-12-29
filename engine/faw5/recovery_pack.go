package faw5

import (
	"encoding/binary"
	"errors"
	"io"
	"os"
)

func recoveryGroupSize(percent int) int {
	gs := 100 / percent
	if gs < 2 {
		gs = 2
	}
	return gs
}

func appendRecovery(dst io.Writer, percent int, mainSize uint64, hdrBytes, cryptoBytes, outMeta []byte, chunks []chunkMeta, payload io.ReaderAt) error {
	if percent < 1 || percent > 5 || len(chunks) == 0 {
		return errors.New("faw5: invalid recovery parameters")
	}
	dupHeader := make([]byte, 0, len(hdrBytes)+len(cryptoBytes))
	dupHeader = append(dupHeader, hdrBytes...)
	dupHeader = append(dupHeader, cryptoBytes...)
	hdrLen := len(dupHeader)
	groupSize := recoveryGroupSize(percent)
	blockCount := (len(chunks) + groupSize - 1) / groupSize
	tableOff := uint64(hdrLen + len(outMeta))
	tableLen := uint64(blockCount) * parityEntrySize
	dataOff := tableOff + tableLen
	if dataOff > uint64(^uint64(0))-tableOff {
		return errors.New("faw5: recovery size overflow")
	}
	parity, err := os.CreateTemp("", "faw5-parity-*")
	if err != nil {
		return err
	}
	parityName := parity.Name()
	defer func() {
		parity.Close()
		os.Remove(parityName)
	}()
	table := make([]byte, 0, blockCount*parityEntrySize)
	dataRel := dataOff
	for first := 0; first < len(chunks); first += groupSize {
		last := first + groupSize
		if last > len(chunks) {
			last = len(chunks)
		}
		maxLen := uint32(0)
		for i := first; i < last; i++ {
			if chunks[i].storedLen > maxLen {
				maxLen = chunks[i].storedLen
			}
		}
		if maxLen == 0 {
			return ErrCorrupt
		}
		xor := make([]byte, maxLen)
		for i := first; i < last; i++ {
			c := chunks[i]
			buf := make([]byte, c.storedLen)
			if _, err := io.ReadFull(io.NewSectionReader(payload, int64(c.offset), int64(c.storedLen)), buf); err != nil {
				return err
			}
			for j, b := range buf {
				xor[j] ^= b
			}
		}
		var ent [parityEntrySize]byte
		binary.LittleEndian.PutUint32(ent[0:4], uint32(first))
		binary.LittleEndian.PutUint32(ent[4:8], uint32(last-first))
		binary.LittleEndian.PutUint64(ent[8:16], dataRel)
		binary.LittleEndian.PutUint64(ent[16:24], uint64(maxLen))
		table = append(table, ent[:]...)
		if err := writeAll(parity, xor); err != nil {
			return err
		}
		dataRel += uint64(maxLen)
	}
	f := recoveryFooter{
		percent:        percent,
		hdrLen:         hdrLen,
		mainSize:       mainSize,
		dupHdrOff:      0,
		dupMetaOff:     uint64(hdrLen),
		parityTableOff: tableOff,
		parityDataOff:  dataOff,
		metaLen:        uint64(len(outMeta)),
		parityBlocks:   uint32(blockCount),
	}
	if err := validateRecoveryFooter(f, int64(mainSize+dataRel+recoveryFooterSize)); err != nil {
		return err
	}
	if err := writeAll(dst, dupHeader); err != nil {
		return err
	}
	if err := writeAll(dst, outMeta); err != nil {
		return err
	}
	if err := writeAll(dst, table); err != nil {
		return err
	}
	if _, err := parity.Seek(0, io.SeekStart); err != nil {
		return err
	}
	copied, err := io.Copy(dst, io.LimitReader(parity, int64(dataRel-dataOff)))
	if err != nil {
		return err
	}
	if uint64(copied) != dataRel-dataOff {
		return io.ErrShortWrite
	}
	footer := make([]byte, recoveryFooterSize)
	putRecoveryFooter(footer, f)
	return writeAll(dst, footer)
}
