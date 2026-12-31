//go:build !windows && !linux

package main

func systemMemoryMiB() int { return 0 }
