package pathx

import "engine/v2/internal/errcore"

func sameWord(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	if !isWindows {
		return a == b
	}
	for i := 0; i < len(a); i++ {
		if foldASCII(a[i]) != foldASCII(b[i]) {
			return false
		}
	}
	return true
}

func relElems(p string) []string {
	out := make([]string, 0, 4)
	st := 0
	for i := 0; i <= len(p); i++ {
		if i == len(p) || p[i] == byte(Separator) {
			if i > st {
				out = append(out, p[st:i])
			}
			st = i + 1
		}
	}
	return out
}

// Rel returns a relative path that is lexically equivalent to targpath when
// joined to basepath with an intervening separator.
func Rel(basepath, targpath string) (string, error) {
	baseVol := volumeName(basepath)
	targVol := volumeName(targpath)
	base := Clean(basepath)
	targ := Clean(targpath)
	if sameWord(targ, base) {
		return ".", nil
	}
	base = base[len(baseVol):]
	targ = targ[len(targVol):]
	baseRooted := len(base) > 0 && isSep(base[0])
	targRooted := len(targ) > 0 && isSep(targ[0])
	if baseRooted != targRooted || !sameWord(baseVol, targVol) {
		return "", errcore.New("Rel: can't make " + targpath + " relative to " + basepath)
	}
	be := relElems(base)
	te := relElems(targ)
	common := 0
	for common < len(be) && common < len(te) && sameWord(be[common], te[common]) {
		common++
	}
	if common < len(be) && be[common] == ".." {
		return "", errcore.New("Rel: can't make " + targpath + " relative to " + basepath)
	}
	n := (len(be) - common) + (len(te) - common)
	if n == 0 {
		return ".", nil
	}
	parts := make([]string, 0, n)
	for i := common; i < len(be); i++ {
		parts = append(parts, "..")
	}
	parts = append(parts, te[common:]...)
	return joinElems(parts), nil
}
