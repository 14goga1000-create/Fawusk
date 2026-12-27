package engine

// Own RAR 1.5-5.x engine facade; implementation is private in lawo/internal/rar.

import (
	"io"

	larar "engine/v2/internal/rar"
)

type (
	RAROptions    = larar.Options
	RARLinkType   = larar.LinkType
	RARFileHeader = larar.FileHeader
	RARReader     = larar.Reader
	RARReadCloser = larar.ReadCloser
)

const (
	RARLinkNone     = larar.LinkNone
	RARLinkSymlink  = larar.LinkSymlink
	RARLinkHardlink = larar.LinkHardlink
	RARLinkJunction = larar.LinkJunction
	RARLinkOther    = larar.LinkOther
)

var (
	ErrRARArchiveEncrypted       = larar.ErrArchiveEncrypted
	ErrRARArchivedFileEncrypted  = larar.ErrArchivedFileEncrypted
	ErrRARBadPassword            = larar.ErrBadPassword
	ErrRARCorruptEncryptData     = larar.ErrCorruptEncryptData
	ErrRARNotFirstVolume         = larar.ErrNotFirstVolume
	ErrRARUnsupportedCompression = larar.ErrUnsupported
)

// NewRARReader opens a single-volume streaming RAR reader.
func NewRARReader(r io.Reader, opts RAROptions) (*RARReader, error) {
	return larar.NewReader(r, opts)
}

// OpenRARReader opens a path-based RAR reader and follows standard multi-volume naming.
func OpenRARReader(path string, opts RAROptions) (*RARReadCloser, error) {
	return larar.OpenReader(path, opts)
}
