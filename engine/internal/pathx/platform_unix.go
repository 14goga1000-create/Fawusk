//go:build !windows

package pathx

const Separator = '/'
const isWindows = false

func isSep(c byte) bool { return c == '/' }

func volumeName(string) string { return "" }

func volumeRooted(string) bool { return false }

func equalVolume(a, b string) bool { return a == b }

func foldASCII(c byte) byte { return c }
