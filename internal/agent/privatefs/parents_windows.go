//go:build windows

package privatefs

import (
	"golang.org/x/sys/windows"
	"path/filepath"
	"unsafe"
)

// A protected child DACL is insufficient under an ancestor another user can
// rename, reparse or change ownership/permissions on. Allow read/traverse and
// create-subdirectory rights, but no untrusted replacement authority.
func trustedParents(path string) bool { return trustedParentsMode(path, true) }
func trustedParentsMode(path string, agent bool) bool {
	user, e := windows.GetCurrentProcessToken().GetTokenUser()
	if e != nil {
		return false
	}
	service, err := fixedAgentSID()
	if err != nil {
		return false
	}
	installer, _, _, _ := windows.LookupSID("", `NT SERVICE\TrustedInstaller`)
	trusted := func(s *windows.SID) bool {
		if !agent && s != nil && service != nil && s.Equals(service) {
			return false
		}
		return s != nil && (s.Equals(user.User.Sid) || s.IsWellKnown(windows.WinLocalSystemSid) || s.IsWellKnown(windows.WinBuiltinAdministratorsSid) || agent && service != nil && s.Equals(service) || installer != nil && s.Equals(installer))
	}
	for parent := filepath.Dir(path); ; parent = filepath.Dir(parent) {
		sd, e := windows.GetNamedSecurityInfo(parent, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
		if e != nil {
			return false
		}
		owner, _, e := sd.Owner()
		if e != nil || !trusted(owner) {
			return false
		}
		acl, _, e := sd.DACL()
		if e != nil || acl == nil || acl.AceCount == 0 || acl.AceCount > 64 {
			return false
		}
		for i := uint32(0); i < uint32(acl.AceCount); i++ {
			var ace *windows.ACCESS_ALLOWED_ACE
			if windows.GetAce(acl, i, &ace) != nil || ace == nil || ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE {
				return false
			}
			if ace.Header.AceFlags&windows.INHERIT_ONLY_ACE != 0 {
				continue
			}
			// SID is stored inline in the kernel-validated variable-sized ACE.
			// #nosec G103 -- GetAce supplies this validated native descriptor.
			sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
			if !trusted(sid) && parentDangerousRights(uint32(ace.Mask), pinnedProgramData(parent)) {
				return false
			}
		}
		if filepath.Dir(parent) == parent {
			return true
		}
	}
}
