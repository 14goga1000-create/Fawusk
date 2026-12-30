package faw5

import (
	"encoding/binary"
	"errors"
	"io"
)

func recoveryGroupSize(percent int) int {
	gs := 100 / percent
	if gs < 2 {
		gs = 2
	}
	return gs
}

func readPayloadAt(src io.ReaderAt, p []byte, off int64) error {
	for len(p) > 0 {
		n, err := src.ReadAt(p, off)
		if n > 0 {
			p = p[n:]
			off += int64(n)
		}
		if err != nil {
			if err == io.EOF && len(p) == 0 {
				return nil
			}
			return err
		}
		if n == 0 {
			return io.ErrUnexpectedEOF
		}
	}
	return nil
}

func xorInto(dst, src []byte) {
	i := 0
	for ; i+8 <= len(src); i += 8 {
		binary.LittleEndian.PutUint64(dst[i:i+8], binary.LittleEndian.Uint64(dst[i:i+8])^binary.LittleEndian.Uint64(src[i:i+8]))
	}
	for ; i < len(src); i++ {
		dst[i] ^= src[i]
	}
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
		var ent [parityEntrySize]byte
		binary.LittleEndian.PutUint32(ent[0:4], uint32(first))
		binary.LittleEndian.PutUint32(ent[4:8], uint32(last-first))
		binary.LittleEndian.PutUint64(ent[8:16], dataRel)
		binary.LittleEndian.PutUint64(ent[16:24], uint64(maxLen))
		table = append(table, ent[:]...)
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
	buf := make([]byte, 0)
	readBuf := make([]byte, 0)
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
		if cap(buf) < int(maxLen) {
			buf = make([]byte, maxLen)
		} else {
			buf = buf[:maxLen]
		}
		clear(buf)
		for i := first; i < last; i++ {
			c := chunks[i]
			if cap(readBuf) < int(c.storedLen) {
				readBuf = make([]byte, c.storedLen)
			} else {
				readBuf = readBuf[:c.storedLen]
			}
			if err := readPayloadAt(payload, readBuf, int64(c.offset)); err != nil {
				return err
			}
			xorInto(buf, readBuf)
		}
		if err := writeAll(dst, buf); err != nil {
			return err
		}
	}
	footer := make([]byte, recoveryFooterSize)
	putRecoveryFooter(footer, f)
	return writeAll(dst, footer)
}
