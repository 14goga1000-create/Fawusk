package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

const realExeName = "Fawusk-beta8.1.exe"

func main() {
	self, err := os.Executable()
	if err != nil {
		os.Exit(1)
	}
	target := filepath.Join(filepath.Dir(self), realExeName)
	if _, err := os.Stat(target); err != nil {
		fmt.Fprintln(os.Stderr, "Fawusk: executable not found:", target)
		os.Exit(1)
	}
	cmd := exec.Command(target, os.Args[1:]...)
	cmd.Dir = filepath.Dir(self)
	if err := cmd.Start(); err != nil {
		fmt.Fprintln(os.Stderr, "Fawusk: cannot start:", err)
		os.Exit(1)
	}
	_ = cmd.Process.Release()
}
