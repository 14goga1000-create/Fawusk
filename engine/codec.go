package engine

import (
	"errors"
	"math"
)

// Version is the shared Lawo library prototype version.
const Version = "0.3.0"

// ErrCorrupt reports malformed, truncated or checksum-mismatched Lawo data.
var ErrCorrupt = errors.New("lawo: corrupt data")

// Codec IDs stored in the container block index.
const (
	CodecRaw uint8 = 0
	CodecFE1 uint8 = 1
)

// FE1 (Fawusk Engine 1) block codec constants.
const (
	fe1MinMatch = 4
	fe1MaxMatch = 273
	fe1Window   = 1 << 20
	fe1HashBits = 18
	fe1HashSize = 1 << fe1HashBits
)

// Level selects the FE1 match-search effort.
type Level uint8

const (
	LevelFast Level = iota
	LevelBalanced
	LevelBest
)

func (l Level) String() string {
	switch l {
	case LevelFast:
		return "fast"
	case LevelBalanced:
		return "balanced"
	case LevelBest:
		return "best"
	default:
		return "unknown"
	}
}

func (l Level) maxChain() int {
	switch l {
	case LevelFast:
		return 8
	case LevelBalanced:
		return 32
	case LevelBest:
		return 96
	default:
		return 32
	}
}

func validLevel(l Level) bool { return l <= LevelBest }

// looksIncompressible cheaply samples byte entropy so random/encrypted/compressed
// blocks are stored raw without spending CPU in the LZ search and range coder.
func looksIncompressible(src []byte) bool {
	if len(src) < 512 {
		return false
	}
	var counts [256]int
	step := 1
	if len(src) > 65536 {
		step = len(src) / 65536
	}
	sampled := 0
	for i := 0; i < len(src); i += step {
		counts[src[i]]++
		sampled++
	}
	if sampled == 0 {
		return false
	}
	h := 0.0
	f := float64(sampled)
	for _, c := range counts {
		if c == 0 {
			continue
		}
		p := float64(c) / f
		h -= p * math.Log2(p)
	}
	return h >= 7.95
}
