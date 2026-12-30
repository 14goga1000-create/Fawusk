package archive

import (
	"engine/v2/internal/pathx"
	"engine/v2/internal/safepath"
	"engine/v2/internal/strx"
)

func trimSlash(p string) string {
	for len(p) > 0 && p[len(p)-1] == '/' {
		p = p[:len(p)-1]
	}
	return p
}

// ValidatePath checks that an archive path is a clean relative slash path
// safe to extract on Windows and Unix.
func ValidatePath(p string) error {
	return validatePath(p, MaxPathLen)
}

func validatePath(p string, maxLen int) error {
	if maxLen > MaxPathLen {
		maxLen = MaxPathLen
	}
	return safepath.ValidatePathMax(p, maxLen)
}

func safeJoin(root, archivePath string) (string, error) {
	if err := ValidatePath(archivePath); err != nil {
		return "", err
	}
	target := pathx.Join(root, pathx.FromSlash(archivePath))
	rel, err := pathx.Rel(root, target)
	if err != nil || rel == ".." || strx.HasPrefix(rel, ".."+string(pathx.Separator)) || pathx.IsAbs(rel) {
		return "", ErrUnsafePath
	}
	return target, nil
}
