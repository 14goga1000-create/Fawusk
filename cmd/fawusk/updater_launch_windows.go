//go:build windows

package main

func launchUpdateInstallerForServer(path string) error {
	return launchWindowsUpdateInstaller(path)
}
