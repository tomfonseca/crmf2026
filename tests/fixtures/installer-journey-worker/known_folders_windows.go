//go:build windows

package main

import (
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
)

// Read-only native OS-folder checks in the synthetic wire worker. Exercises the
// REAL C# SetupChildProcess closed environment, not a separately composed map.
func init() {
	win, err := windows.GetWindowsDirectory()
	if err != nil || os.Getenv("SystemDrive") != filepath.VolumeName(win) {
		os.Exit(8)
	}
	for _, id := range []*windows.KNOWNFOLDERID{windows.FOLDERID_ProgramData, windows.FOLDERID_ProgramFiles} {
		if _, err := windows.KnownFolderPath(id, windows.KF_FLAG_DEFAULT_PATH); err != nil {
			os.Exit(9)
		}
	}
}
