//go:build windows

package privatefs

import (
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"unsafe"
)

func descriptorMode(agent bool) (*windows.SECURITY_DESCRIPTOR, error) {
	u, e := windows.GetCurrentProcessToken().GetTokenUser()
	if e != nil {
		return nil, ErrPrivate
	}
	// TokenElevation is not administrator membership: SCM virtual accounts
	// have a full/elevated token but cannot assign BA as a file owner (1307).
	admin, e := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if e != nil {
		return nil, Diagnose("privatefs_token", ErrPrivate, e)
	}
	isAdmin, e := windows.Token(0).IsMember(admin)
	if e != nil {
		return nil, Diagnose("privatefs_token", ErrPrivate, e)
	}
	owner := u.User.Sid.String()
	grants := "(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)"
	if isAdmin {
		owner = "BA"
	} else if !u.User.Sid.IsWellKnown(windows.WinLocalSystemSid) {
		grants += "(A;OICI;FA;;;" + owner + ")"
	}
	sid, err := fixedAgentSID()
	if agent && err != nil {
		return nil, ErrPrivate
	}
	if agent {
		if isAdmin || !sid.Equals(u.User.Sid) {
			grants += "(A;OICI;FA;;;" + sid.String() + ")"
		}
		// Administrator-created roots are not tied to a personal SID/ACE.
		// Ordinary-user lab roots remain personal and cannot be adopted by SCM.
	}
	return windows.SecurityDescriptorFromString("O:" + owner + "D:P" + grants)
}

// NewFile creates private data/owner at birth, rather than assuming the
// installing administrator's default file owner matches the service identity.
func NewFile(path string) (*os.File, error)       { return newFile(path, true) }
func NewSystemFile(path string) (*os.File, error) { return newFile(path, false) }
func newFile(path string, agent bool) (*os.File, error) {
	if e := check(filepath.Dir(path), agent); e != nil {
		return nil, e
	}
	sd, e := descriptorMode(agent)
	if e != nil {
		return nil, Diagnose("privatefs_descritor", ErrPrivate, e)
	}
	name, e := windows.UTF16PtrFromString(path)
	if e != nil {
		return nil, ErrPrivate
	}
	attr := windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: sd}
	h, e := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, &attr, windows.CREATE_NEW, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if e != nil {
		return nil, Diagnose("privatefs_criar_arquivo", ErrPrivate, e)
	}
	f := os.NewFile(uintptr(h), path)
	if f == nil {
		_ = windows.CloseHandle(h)
		return nil, ErrPrivate
	}
	if e := check(path, agent); e != nil {
		_ = f.Close()
		return nil, e
	}
	return f, nil
}
