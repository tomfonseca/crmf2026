//go:build windows

package privatefs

import (
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"testing"
)

func TestSystemJournalAndPublicCodePoliciesAreDistinct(t *testing.T) {
	local, e := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
	if e != nil {
		t.Fatal(e)
	}
	// Standalone nonce directory: never broaden a host or shared test ancestor.
	f, e := os.CreateTemp(local, "CRMF-updater-acl-nonce-")
	if e != nil {
		t.Fatal(e)
	}
	root := f.Name()
	if f.Close() != nil {
		t.Fatal("close")
	}
	if os.Remove(root) != nil {
		t.Fatal("remove own empty reservation")
	}
	if CreateSystem(root) != nil {
		t.Fatal("system root")
	}
	defer func() {
		if CheckSystem(root) == nil {
			_ = os.RemoveAll(root)
		}
	}()
	if CheckSystem(root) != nil {
		t.Fatal("own system root")
	}
	file := filepath.Join(root, "agent.fixture")
	stream, e := NewSystemFile(file)
	if e != nil {
		t.Fatal(e)
	}
	if stream.Close() != nil {
		t.Fatal("close")
	}
	user, e := windows.GetCurrentProcessToken().GetTokenUser()
	if e != nil {
		t.Fatal(e)
	}
	set := func(path, extra string) {
		t.Helper()
		sd, err := windows.SecurityDescriptorFromString("D:P(A;;FA;;;SY)(A;;FA;;;BA)(A;;FA;;;" + user.User.Sid.String() + ")" + extra)
		if err != nil {
			t.Fatal(err)
		}
		acl, _, err := sd.DACL()
		if err != nil {
			t.Fatal(err)
		}
		if windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl, nil) != nil {
			t.Fatal("synthetic DACL")
		}
	}
	set(file, "(A;;GRGX;;;AU)")
	if CheckCode(file) != nil {
		t.Fatal("public read-only code rejected")
	}
	if CheckSystem(file) == nil {
		t.Fatal("public data accepted in private journal")
	}
	set(file, "(A;;0x00000004;;;AU)") // FILE_APPEND_DATA
	if CheckCode(file) == nil {
		t.Fatal("append-writable executable accepted")
	}
	set(file, "")
	// Synthetic service SID, whether or not any service exists on this host.
	sid := "S-1-5-80-123456789-123456789-123456789-123456789-123456789"
	set(file, "(A;;FA;;;"+sid+")")
	if CheckSystem(file) == nil {
		t.Fatal("service-writable journal accepted")
	}
	set(file, "")
	child := filepath.Join(root, "ancestor")
	if CreateSystem(child) != nil {
		t.Fatal("ancestor")
	}
	set(child, "(A;;FA;;;"+sid+")")
	if CreateSystem(filepath.Join(child, "updater")) == nil {
		t.Fatal("replaceable service ancestor accepted")
	}
	set(child, "")
}
