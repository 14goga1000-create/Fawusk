//go:build linux

package main

import (
	"fmt"
	"os/exec"
	"strings"
	"syscall"
)

func shellQuoteUpdateArg(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func launchUpdateInstallerForServer(path string) error {
	installer := shellQuoteUpdateArg(path)
	script := fmt.Sprintf(`sleep 1; %s --yes --no-color >/dev/null 2>&1; if [ -x "$HOME/.local/bin/fawusk" ]; then (setsid "$HOME/.local/bin/fawusk" >/dev/null 2>&1 &); elif [ -x "$HOME/.local/opt/fawusk/fawusk" ]; then (setsid "$HOME/.local/opt/fawusk/fawusk" >/dev/null 2>&1 &); fi`, installer)
	cmd := exec.Command("/bin/sh", "-c", script)
	cmd.Env = childEnvWithoutSecrets()
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	_ = cmd.Process.Release()
	return nil
}
