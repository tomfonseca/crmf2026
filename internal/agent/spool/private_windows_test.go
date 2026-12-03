//go:build windows

package spool

import (
	"golang.org/x/sys/windows"
	"path/filepath"
	"testing"
)

func TestPrivateACLRejectsWorld(t *testing.T) {
	root := filepath.Join(t.TempDir(), "spool")
	s, e := Create(t.Context(), root, 4)
	if e != nil {
		t.Fatal(e)
	}
	_ = s.Close()
	u, e := windows.GetCurrentProcessToken().GetTokenUser()
	if e != nil {
		t.Fatal(e)
	}
	// Only this newly created synthetic fixture is changed. Current user retains
	// full control for cleanup; replace Administrators with World READ (3 ACEs).
	sd, e := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;" + u.User.Sid.String() + ")(A;OICI;GR;;;WD)")
	if e != nil {
		t.Fatal(e)
	}
	acl, _, e := sd.DACL()
	if e != nil {
		t.Fatal(e)
	}
	if windows.SetNamedSecurityInfo(root, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl, nil) != nil {
		t.Fatal("fixture ACL setup")
	}
	if checkPrivate(root) == nil {
		t.Fatal("world-readable private spool accepted")
	}
	if other, e := Open(t.Context(), root, 4); e == nil {
		_ = other.Close()
		t.Fatal("broadened root adopted")
	}
}
