//go:build windows

package privatefs

import (
	"golang.org/x/sys/windows"
	"os"
	"unsafe"
)

// CheckCode permits public read/execute, never untrusted replacement or writes.
// Unlike private data, code files/directories and descriptors need not be secret.
func CheckCode(path string) error {
	if !localPath(path) || !trustedParentsMode(path, false) {
		return ErrPrivate
	}
	info, e := os.Lstat(path)
	if e != nil || (!info.Mode().IsRegular() && !info.IsDir()) {
		return ErrPrivate
	}
	sd, e := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if e != nil {
		return ErrPrivate
	}
	current, e := windows.GetCurrentProcessToken().GetTokenUser()
	if e != nil {
		return ErrPrivate
	}
	installer, _, _, _ := windows.LookupSID("", `NT SERVICE\TrustedInstaller`)
	trusted := func(s *windows.SID) bool {
		return s != nil && (s.Equals(current.User.Sid) || s.IsWellKnown(windows.WinLocalSystemSid) || s.IsWellKnown(windows.WinBuiltinAdministratorsSid) || installer != nil && s.Equals(installer))
	}
	owner, _, e := sd.Owner()
	if e != nil || !trusted(owner) {
		return ErrPrivate
	}
	acl, _, e := sd.DACL()
	if e != nil || acl == nil || acl.AceCount == 0 || acl.AceCount > 64 {
		return ErrPrivate
	}
	for i := uint32(0); i < uint32(acl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if windows.GetAce(acl, i, &ace) != nil || ace == nil || ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE {
			return ErrPrivate
		}
		if ace.Header.AceFlags&windows.INHERIT_ONLY_ACE != 0 {
			continue
		}
		// #nosec G103 -- SID inline in kernel-validated GetAce descriptor.
		sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		danger := uint32(windows.DELETE | windows.WRITE_DAC | windows.WRITE_OWNER | windows.GENERIC_ALL | windows.GENERIC_WRITE | windows.FILE_WRITE_DATA | windows.FILE_APPEND_DATA | windows.FILE_WRITE_EA | windows.FILE_WRITE_ATTRIBUTES)
		if !trusted(sid) && uint32(ace.Mask)&danger != 0 {
			return ErrPrivate
		}
	}
	return nil
}
