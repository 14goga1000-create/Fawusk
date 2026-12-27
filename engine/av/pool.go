package av

import "engine/v2/internal/syncx"

var avReadBufPool = syncx.NewPoolN(func() any { return make([]byte, avChunkSize) }, 16)

func avBorrowReadBuf() []byte {
	if v := avReadBufPool.Get(); v != nil {
		return v.([]byte)[:avChunkSize]
	}
	return make([]byte, avChunkSize)
}

func avReturnReadBuf(b []byte) {
	if len(b) == avChunkSize {
		avReadBufPool.Put(b[:0])
	}
}

var avSamplePool = syncx.NewPoolN(func() any { return make([]byte, 0, MaxSampleBytes) }, 1)

func avBorrowSample(capacity int) []byte {
	if capacity == MaxSampleBytes {
		if v := avSamplePool.Get(); v != nil {
			return v.([]byte)[:0]
		}
		return make([]byte, 0, MaxSampleBytes)
	}
	return make([]byte, 0, capacity)
}

func avReturnSample(b []byte, capacity int) {
	if capacity == MaxSampleBytes && cap(b) == MaxSampleBytes {
		avSamplePool.Put(b[:0])
	}
}
