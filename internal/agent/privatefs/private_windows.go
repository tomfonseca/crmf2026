//go:build windows

package privatefs

import (
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

func Lock(f *os.File) error {
	var overlapped windows.Overlapped
	if e := windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &overlapped); e != nil {
		return Diagnose("privatefs_trava", ErrPrivate, e)
	}
	return nil
}
func Create(path string) error       { return create(path, true) }
func CreateSystem(path string) error { return create(path, false) }
func create(path string, agent bool) error {
	if !localPath(filepath.Dir(path)) || !trustedParentsMode(path, agent) {
		return Diagnose("privatefs_pais", ErrPrivate, nil)
	}
	sd, e := descriptorMode(agent)
	if e != nil {
		return Diagnose("privatefs_descritor", ErrPrivate, e)
	}
	name, e := windows.UTF16PtrFromString(path)
	if e != nil {
		return ErrPrivate
	}
	// Apply the protected ACL at creation, never retrofit an existing directory.
	attr := windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: sd}
	if e := windows.CreateDirectory(name, &attr); e != nil {
		return Diagnose("privatefs_criar_diretorio", ErrPrivate, e)
	}
	return check(path, agent)
}
func Check(path string) error       { return check(path, true) }
func CheckSystem(path string) error { return check(path, false) }
func check(path string, agent bool) error {
	if !localPath(path) {
		return Diagnose("privatefs_local", ErrPrivate, nil)
	}
	st, e := os.Lstat(path)
	if e != nil || st.Mode()&os.ModeSymlink != 0 {
		return Diagnose("privatefs_tipo", ErrPrivate, e)
	}
	if st.IsDir() && !trustedParentsMode(path, agent) {
		return Diagnose("privatefs_pais", ErrPrivate, nil)
	}
	u, e := windows.GetCurrentProcessToken().GetTokenUser()
	if e != nil {
		return Diagnose("privatefs_token", ErrPrivate, e)
	}
	sd, e := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if e != nil {
		return Diagnose("privatefs_seguranca", ErrPrivate, e)
	}
	service, err := fixedAgentSID()
	if err != nil {
		return ErrPrivate
	}
	allowed := func(s *windows.SID) bool {
		if !agent && service != nil && s != nil && s.Equals(service) {
			return false
		}
		return s != nil && (s.Equals(u.User.Sid) || (agent && service != nil && s.Equals(service)) || s.IsWellKnown(windows.WinLocalSystemSid) || s.IsWellKnown(windows.WinBuiltinAdministratorsSid))
	}
	owner, _, e := sd.Owner()
	if e != nil || !allowed(owner) {
		return Diagnose("privatefs_dono", ErrPrivate, e)
	}
	acl, _, e := sd.DACL()
	if e != nil || acl == nil || acl.AceCount == 0 || acl.AceCount > 4 {
		return Diagnose("privatefs_dacl", ErrPrivate, e)
	}
	for i := uint32(0); i < uint32(acl.AceCount); i++ {
		var p *windows.ACCESS_ALLOWED_ACE
		if e := windows.GetAce(acl, i, &p); e != nil || p == nil || p.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE {
			return Diagnose("privatefs_dacl", ErrPrivate, e)
		}
		// Windows ACCESS_ALLOWED_ACE stores the variable SID inline at SidStart.
		// #nosec G103 -- pointer comes from GetAce in the kernel-validated descriptor.
		sid := (*windows.SID)(unsafe.Pointer(&p.SidStart))
		if !allowed(sid) {
			return Diagnose("privatefs_dacl", ErrPrivate, nil)
		}
	}
	return nil
}
