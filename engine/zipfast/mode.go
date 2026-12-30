package zipfast

import "os"

// modeFromAttrs mirrors archive/zip FileHeader.Mode for ZIP external attrs.
func modeFromAttrs(creator uint16, extAttrs uint32, isDir bool) os.FileMode {
	var mode os.FileMode
	switch creator >> 8 {
	case 3, 19: // Unix, macOS
		mode = unixModeToFileMode(extAttrs >> 16)
	case 0, 10, 14: // FAT, NTFS, VFAT
		mode = msdosModeToFileMode(extAttrs)
	}
	if isDir {
		mode |= os.ModeDir
	}
	return mode
}

func msdosModeToFileMode(m uint32) os.FileMode {
	var mode os.FileMode
	if m&0x10 != 0 {
		mode = os.ModeDir | 0o777
	} else {
		mode = 0o666
	}
	if m&0x01 != 0 {
		mode &^= 0o222
	}
	return mode
}

func unixModeToFileMode(m uint32) os.FileMode {
	mode := os.FileMode(m & 0o777)
	switch m & 0o170000 {
	case 0o040000:
		mode |= os.ModeDir
	case 0o120000:
		mode |= os.ModeSymlink
	case 0o020000:
		mode |= os.ModeDevice | os.ModeCharDevice
	case 0o060000:
		mode |= os.ModeDevice
	case 0o010000:
		mode |= os.ModeNamedPipe
	case 0o140000:
		mode |= os.ModeSocket
	}
	if m&0o4000 != 0 {
		mode |= os.ModeSetuid
	}
	if m&0o2000 != 0 {
		mode |= os.ModeSetgid
	}
	if m&0o1000 != 0 {
		mode |= os.ModeSticky
	}
	return mode
}

// modeExternalAttrs converts a file mode to ZIP external attributes. A zero
// mode keeps the internal default (0666 files / DOS directory bit).
func modeExternalAttrs(mode os.FileMode) uint32 {
	if mode == 0 {
		return 0
	}
	unixMode := uint32(mode.Perm())
	switch {
	case mode.IsDir():
		unixMode |= 0o040000
	case mode&os.ModeSymlink != 0:
		unixMode |= 0o120000
	case mode&os.ModeNamedPipe != 0:
		unixMode |= 0o010000
	case mode&os.ModeSocket != 0:
		unixMode |= 0o140000
	case mode&os.ModeDevice != 0 && mode&os.ModeCharDevice != 0:
		unixMode |= 0o020000
	case mode&os.ModeDevice != 0:
		unixMode |= 0o060000
	default:
		unixMode |= 0o100000
	}
	if mode&os.ModeSetuid != 0 {
		unixMode |= 0o4000
	}
	if mode&os.ModeSetgid != 0 {
		unixMode |= 0o2000
	}
	if mode&os.ModeSticky != 0 {
		unixMode |= 0o1000
	}
	ext := unixMode << 16
	if mode.IsDir() {
		ext |= 0x10
	}
	return ext
}
