package pathx

import "engine/v2/internal/sys"

// Abs returns an absolute representation of path.
func Abs(path string) (string, error) {
	if IsAbs(path) {
		return Clean(path), nil
	}
	wd, err := sys.Getwd()
	if err != nil {
		return "", err
	}
	if isWindows {
		vol := volumeName(path)
		if vol != "" {
			if equalVolume(vol, volumeName(wd)) {
				path = wd + path[len(vol):]
			} else {
				path = vol + string(Separator) + path[len(vol):]
			}
		} else if len(path) > 0 && isSep(path[0]) {
			path = volumeName(wd) + path
		} else {
			if len(wd) > 0 && !isSep(wd[len(wd)-1]) {
				wd += string(Separator)
			}
			path = wd + path
		}
	} else {
		if len(wd) > 0 && !isSep(wd[len(wd)-1]) {
			wd += string(Separator)
		}
		path = wd + path
	}
	return Clean(path), nil
}
