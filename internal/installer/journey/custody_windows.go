//go:build windows

package journey

import (
	"encoding/hex"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"strings"
	"unsafe"
)

// Entry-specific machine custody. privatefs also supports non-elevated personal
// fixture roots; that permission MUST NOT admit a pre-UAC user-owned package.
func machineDescriptor(sd *windows.SECURITY_DESCRIPTOR, agent bool) bool {
	if sd == nil {
		return false
	}
	owner, _, e := sd.Owner()
	if e != nil || owner == nil || !(owner.IsWellKnown(windows.WinBuiltinAdministratorsSid) || owner.IsWellKnown(windows.WinLocalSystemSid)) {
		return false
	}
	acl, _, e := sd.DACL()
	if e != nil || acl == nil || acl.AceCount == 0 || acl.AceCount > 3 {
		return false
	}
	for i := uint32(0); i < uint32(acl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if windows.GetAce(acl, i, &ace) != nil || ace == nil || ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE {
			return false
		}
		sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		if !sid.IsWellKnown(windows.WinBuiltinAdministratorsSid) && !sid.IsWellKnown(windows.WinLocalSystemSid) && !(agent && sid.String() == "S-1-5-80-1248703148-1780780960-3361543044-3671829062-2267624773") {
			return false
		}
	}
	return true
}
func checkMachine(path string, agent bool) error {
	st, e := os.Lstat(path)
	if e != nil || st.Mode()&os.ModeSymlink != 0 {
		return ErrJourney
	}
	sd, e := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if e != nil || !machineDescriptor(sd, agent) {
		return ErrJourney
	}
	return nil
}

// Package metadata/payload must be inside the ORIGINAL protected native stage.
// This verifies custody only, never converts hashes/ACLs into publisher proof.
func CheckPackageFile(path string) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || strings.HasPrefix(path, `\\`) {
		return ErrJourney
	}
	pd, e := windows.KnownFolderPath(windows.FOLDERID_ProgramData, windows.KF_FLAG_DEFAULT_PATH)
	if e != nil {
		return ErrJourney
	}
	cursor := filepath.Dir(path)
	found := false
	for {
		if cursor == pd {
			break
		}
		if e = checkMachine(cursor, false); e != nil {
			return ErrJourney
		}
		if filepath.Dir(cursor) == pd {
			name := filepath.Base(cursor)
			suffix := strings.TrimPrefix(name, "CRMF-Loader-Stage-")
			if suffix == name || len(suffix) != 32 || strings.ToLower(suffix) != suffix {
				return ErrJourney
			}
			if _, e = hex.DecodeString(suffix); e != nil {
				return ErrJourney
			}
			found = true
			break
		}
		parent := filepath.Dir(cursor)
		if parent == cursor {
			return ErrJourney
		}
		cursor = parent
	}
	if !found {
		return ErrJourney
	}
	return checkMachine(path, false)
}
