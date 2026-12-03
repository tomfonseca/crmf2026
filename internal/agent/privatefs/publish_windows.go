//go:build windows

package privatefs

import (
	"golang.org/x/sys/windows"
	"unsafe"
)

// PublishCode is only for NEW, already verified NONSECRET code. It starts from
// updater-private ownership/DACL and permits authenticated read/execute, not write.
// Never use for a journal, secret, configuration or existing installation path.
func PublishCode(path string) error {
	if CheckSystem(path) != nil || !trustedParentsMode(path, false) {
		return ErrPrivate
	}
	sd, e := descriptorMode(false)
	if e != nil {
		return ErrPrivate
	}
	current, e := windows.GetCurrentProcessToken().GetTokenUser()
	if e != nil {
		return ErrPrivate
	}
	grants := "(A;;FA;;;SY)(A;;FA;;;BA)"
	if !windows.GetCurrentProcessToken().IsElevated() {
		grants += "(A;;FA;;;" + current.User.Sid.String() + ")"
	}
	public, e := windows.SecurityDescriptorFromString("D:P" + grants + "(A;;GRGX;;;AU)")
	if e != nil {
		return ErrPrivate
	}
	acl, _, e := public.DACL()
	if e != nil {
		return ErrPrivate
	}
	owner, _, e := sd.Owner()
	if e != nil {
		return ErrPrivate
	}
	if windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, owner, nil, acl, nil) != nil {
		return ErrPrivate
	}
	return CheckPublicCode(path)
}
func CreateCodeDirectory(path string) error {
	if CreateSystem(path) != nil {
		return ErrPrivate
	}
	return PublishCode(path)
}
func CheckPublicCode(path string) error {
	if CheckCode(path) != nil {
		return ErrPrivate
	}
	sd, e := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if e != nil {
		return ErrPrivate
	}
	acl, _, e := sd.DACL()
	if e != nil || acl == nil {
		return ErrPrivate
	}
	for i := uint32(0); i < uint32(acl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if windows.GetAce(acl, i, &ace) != nil || ace == nil {
			return ErrPrivate
		}
		if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE || ace.Header.AceFlags&windows.INHERIT_ONLY_ACE != 0 {
			continue
		}
		// #nosec G103 -- inline SID from kernel-validated GetAce descriptor.
		sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		if sid.IsWellKnown(windows.WinAuthenticatedUserSid) {
			mask := uint32(ace.Mask)
			read := mask&windows.GENERIC_READ != 0 || mask&windows.FILE_GENERIC_READ == windows.FILE_GENERIC_READ
			execute := mask&windows.GENERIC_EXECUTE != 0 || mask&windows.FILE_GENERIC_EXECUTE == windows.FILE_GENERIC_EXECUTE
			if read && execute {
				return nil
			}
		}
	}
	return ErrPrivate
}
