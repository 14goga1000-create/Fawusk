package lzma

func newLZEncoder(data []byte, dictSize uint32) *lzEncoder {
	if dictSize < 4096 {
		dictSize = 4096
	}
	if dictSize > 65536 {
		dictSize = 65536
	}
	e := &lzEncoder{
		m:       newEncModel(lzLC, lzLP, lzPB),
		data:    data,
		head:    make([]int32, 1<<lzHeadBits),
		prev:    make([]int32, len(data)+1),
		depth:   48,
		maxBack: int(dictSize),
	}
	e.rc.init()
	return e
}

func (e *lzEncoder) run() {
	n := len(e.data)
	for e.pos < n {
		start := e.pos
		maxLen := n - start
		if maxLen > kMatchMaxLen {
			maxLen = kMatchMaxLen
		}
		bestRep, repLen := -1, 0
		for i := 0; i < 4; i++ {
			l := e.repLenAt(start, i)
			if l > repLen {
				repLen = l
				bestRep = i
			}
		}
		newLen, newDist := e.findNew(start)
		switch {
		case repLen >= 2 && repLen >= newLen:
			if bestRep == 0 && repLen == 1 {
				e.shortRep()
			} else {
				e.rep(bestRep, repLen)
			}
		case newLen >= 3:
			e.match(newDist, newLen)
		case e.repLenAt(start, 0) >= 1:
			e.shortRep()
		default:
			e.literal()
		}
		for p := start; p < e.pos; p++ {
			e.insert(p)
		}
	}
}

// CompressLZMA2Chunk encodes data as a standalone LZMA2 compressed payload.
// It returns nil payload when data is not compressible or too large.
func CompressLZMA2Chunk(data []byte, dictSize uint32) ([]byte, byte) {
	if len(data) == 0 || len(data) > 65536 {
		return nil, 0
	}
	e := newLZEncoder(data, dictSize)
	e.run()
	e.rc.flush()
	out := e.rc.buf
	if len(out) >= len(data) || len(out) > 65536 {
		return nil, 0
	}
	return out, lzProp
}
