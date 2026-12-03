//go:build windows

// Package testenv creates private, nonce-owned native test space. It never
// rewrites ACLs on the user profile/TEMP or reuses installation/ERP directories.
package testenv

import (
	"github.com/crmf/crmf/internal/agent/privatefs"
	"github.com/google/uuid"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
)

func Run(run func() int) int {
	if privatefs.CheckSystem(os.TempDir()) == nil {
		return run()
	}
	local, e := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
	if e != nil {
		return 1
	}
	base := filepath.Join(local, "CRMF-native-fixture-"+uuid.NewString())
	if privatefs.CreateSystem(base) != nil {
		return 1
	}
	original, e := os.Lstat(base)
	if e != nil {
		return 1
	}
	if os.Setenv("TMP", base) != nil || os.Setenv("TEMP", base) != nil {
		return 1
	}
	code := run()
	current, e := os.Lstat(base)
	if e != nil || !os.SameFile(original, current) || privatefs.CheckSystem(base) != nil {
		return 1
	}
	if os.RemoveAll(base) != nil {
		return 1
	}
	return code
}
