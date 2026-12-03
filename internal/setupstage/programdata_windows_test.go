//go:build windows

package setupstage

import (
	"fmt"
	"golang.org/x/sys/windows"
	"testing"
)

// Reads/retains existing OS ancestors only; never creates product state or elevates.
func TestProgramDataParentsReadOnlyNative(t *testing.T) {
	parent, err := windows.KnownFolderPath(windows.FOLDERID_ProgramData, 0)
	if err != nil {
		t.Fatal(err)
	}
	s := &nativeStore{}
	defer func() {
		if err := s.close(); err != nil {
			t.Fatal("ancestor custody close", err)
		}
	}()
	if err := s.pinParents(parent); err != nil {
		t.Fatal("existing OS ProgramData rejected before any staging write", err)
	}
	if s.parents == nil || s.programData == 0 || !securityMode(s.programData, false, true) {
		t.Fatal("missing native parent capability")
	}
}

func TestProgramDataDescriptorExceptionRequiresAnchors(t *testing.T) {
	for _, extra := range []uint32{0, windows.DELETE, windows.WRITE_DAC, windows.WRITE_OWNER, 0x40, windows.GENERIC_WRITE, windows.GENERIC_ALL} {
		sd, err := windows.SecurityDescriptorFromString(fmt.Sprintf("O:SYD:(A;;FA;;;SY)(A;;FA;;;BA)(A;;0x%x;;;BU)", 0x116|extra))
		if err != nil {
			t.Fatal(err)
		}
		if trustedDescriptor(sd, false) || trustedDescriptorMode(sd, true, true) {
			t.Fatal("ordinary/private policy was weakened")
		}
		if trustedDescriptorMode(sd, false, true) != (extra == 0) {
			t.Fatalf("anchored replacement gate: %x", extra)
		}
	}
}
