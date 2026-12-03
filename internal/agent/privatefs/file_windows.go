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
	owner := u.User.Sid.String()
	grants := "(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FA;;;" + owner + ")"
	if windows.GetCurrentProcessToken().IsElevated() {
		owner = "BA"
		grants = "(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)"
	}
	sid, err := fixedAgentSID()
	if agent && err != nil {
		return nil, ErrPrivate
	}
	if agent {
		grants += "(A;OICI;FA;;;" + sid.String() + ")"
		// Elevated installation must be readable by the virtual service account,
		// not tied to the administrator's personal SID/ACE. Lab roots created by
		// ordinary users remain personal and cannot be silently adopted by SCM.
		if windows.GetCurrentProcessToken().IsElevated() {
			owner = "BA"
			grants = "(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FA;;;" + sid.String() + ")"
		}
	}
	return windows.SecurityDescriptorFromString("O:" + owner + "D:P" + grants)
}

// NewFile creates private data/owner at birth, rather than assuming the
// installing administrator's default file owner matches the service identity.
func NewFile(path string) (*os.File, error)       { return newFile(path, true) }
func NewSystemFile(path string) (*os.File, error) { return newFile(path, false) }
func newFile(path string, agent bool) (*os.File, error) {
	if check(filepath.Dir(path), agent) != nil {
		return nil, ErrPrivate
	}
	sd, e := descriptorMode(agent)
	if e != nil {
		return nil, ErrPrivate
	}
	name, e := windows.UTF16PtrFromString(path)
	if e != nil {
		return nil, ErrPrivate
	}
	attr := windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: sd}
	h, e := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, &attr, windows.CREATE_NEW, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if e != nil {
		return nil, ErrPrivate
	}
	f := os.NewFile(uintptr(h), path)
	if f == nil {
		_ = windows.CloseHandle(h)
		return nil, ErrPrivate
	}
	if check(path, agent) != nil {
		_ = f.Close()
		return nil, ErrPrivate
	}
	return f, nil
}
