//go:build windows

package privatefs

import (
	"github.com/google/uuid"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"testing"
)

func TestNativeLocalFixedNTFSAndAncestorPolicy(t *testing.T) {
	local, e := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
	if e != nil {
		t.Fatal(e)
	}
	base := filepath.Join(local, "CRMF-privatefs-fixture-"+uuid.NewString())
	if Create(base) != nil {
		t.Fatal("private fixture creation")
	}
	defer os.RemoveAll(base)
	if !localPath(base) || !trustedParents(filepath.Join(base, "new")) {
		t.Fatal("private native location refused")
	}
	for _, remote := range []string{`\\\\untrusted.invalid\share\state`, `C:\state:stream`} {
		if localPath(remote) {
			t.Fatal("nonlocal or ADS path accepted")
		}
	}
	// Broaden ONLY an empty, nonce-owned synthetic fixture, never a host folder.
	shared := filepath.Join(base, "shared")
	if Create(shared) != nil {
		t.Fatal("shared fixture")
	}
	sd, e := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;WD)")
	if e != nil {
		t.Fatal(e)
	}
	dacl, _, e := sd.DACL()
	if e != nil {
		t.Fatal(e)
	}
	if windows.SetNamedSecurityInfo(shared, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil) != nil {
		t.Fatal("fixture ACL")
	}
	if Create(filepath.Join(shared, "must-not-create")) == nil {
		t.Fatal("untrusted replacement authority in ancestor accepted")
	}
}
