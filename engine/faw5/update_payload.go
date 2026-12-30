package faw5

import (
	"engine/v2/internal/errfmt"
	"io"
)

func (b *updBuilder) writePayloads(dst io.Writer, finalIDs []int, chunks []chunkMeta) error {
	for fi, interID := range finalIDs {
		in := b.inters[interID]
		expected := int(chunks[fi].storedLen)
		if in.old >= 0 {
			cm := b.a.chunks[in.old]
			buf := make([]byte, cm.storedLen)
			if err := readAtExact(b.a.ra, b.a.payloadBase+int64(cm.offset), buf); err != nil {
				return err
			}
			if b.a.crypto.encrypted {
				plain, err := b.a.crypto.openChunk(uint32(in.old), buf)
				if err != nil {
					return err
				}
				sealed, err := b.out.sealChunk(uint32(fi), plain)
				if err != nil {
					return err
				}
				buf = sealed
			}
			if len(buf) != expected {
				return errfmt.Errorf("faw5: reused chunk size changed")
			}
			if err := writeAll(dst, buf); err != nil {
				return err
			}
			continue
		}
		buf := make([]byte, in.encLen)
		n, err := b.spool.ReadAt(buf, in.off)
		if err != nil && !(err == io.EOF && n == len(buf)) {
			return err
		}
		if n != len(buf) {
			return errfmt.Errorf("faw5: short spool read")
		}
		if b.out.encrypted {
			buf, err = b.out.sealChunk(uint32(fi), buf)
			if err != nil {
				return err
			}
		}
		if len(buf) != expected {
			return errfmt.Errorf("faw5: new chunk size mismatch")
		}
		if err := writeAll(dst, buf); err != nil {
			return err
		}
	}
	return nil
}
