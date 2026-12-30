package faw5

import (
	"engine/v2/internal/errfmt"
	"io"
	"io/fs"
	"os"
)

func (a *Archive) update(dst io.Writer, changes []Change, opts UpdateOptions) (UpdateStats, error) {
	var zero UpdateStats
	if dst == nil {
		return zero, errfmt.Errorf("faw5: nil writer")
	}
	if a == nil || a.ra == nil {
		return zero, ErrCorrupt
	}
	if a.closed {
		return zero, fs.ErrClosed
	}
	norm := Options{
		ChunkMin: int(a.h.chunkMin), ChunkAvg: int(a.h.chunkAvg), ChunkMax: int(a.h.chunkMax),
		Codec: Codec(a.h.codec), Level: Level(a.h.level),
	}
	if opts.ChunkMin != 0 {
		norm.ChunkMin = opts.ChunkMin
	}
	if opts.ChunkAvg != 0 {
		norm.ChunkAvg = opts.ChunkAvg
	}
	if opts.ChunkMax != 0 {
		norm.ChunkMax = opts.ChunkMax
	}
	if opts.Codec != 0 {
		norm.Codec = opts.Codec
	}
	if opts.Level != 0 {
		norm.Level = opts.Level
	}
	recPct := 0
	if a.recovery != nil {
		recPct = a.recovery.footer.percent
	}
	if opts.RecoveryPercent < 0 {
		recPct = 0
	} else if opts.RecoveryPercent > 0 {
		recPct = opts.RecoveryPercent
	}
	if recPct < 0 || recPct > 5 {
		return zero, errfmt.Errorf("faw5: RecoveryPercent must be 0..5")
	}
	norm.RecoveryPercent = recPct
	if err := norm.normalize(); err != nil {
		return zero, err
	}
	var out *cryptoContext
	if a.crypto.encrypted {
		var err error
		out, err = a.crypto.freshNonce()
		if err != nil {
			return zero, err
		}
	} else {
		out = &cryptoContext{}
	}
	b := initBuilder(a)
	b.out = out
	b.codec = norm.Codec
	b.level = norm.Level
	b.cutter = newChunkCutter(norm.ChunkMin, norm.ChunkAvg, norm.ChunkMax)
	spool, err := os.CreateTemp("", "faw5-update-*")
	if err != nil {
		return zero, err
	}
	b.spool = spool
	defer b.close()
	if err := b.applyChanges(changes); err != nil {
		return zero, err
	}
	return b.finish(dst, norm)
}
