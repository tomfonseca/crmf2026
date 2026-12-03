//go:build windows

package privatefs

import (
	"testing"

	"golang.org/x/sys/windows"
)

func TestParentRightsRequireActiveProgramDataPin(t *testing.T) {
	// Policy-only regression. This does not establish native sharing/reparse
	// behavior, correct anchor ownership, or virtual service-account access.
	for _, pinned := range []bool{false, true} {
		if got := parentDangerousRights(0x116, pinned); got != !pinned {
			t.Fatalf("ordinary ProgramData mask: pinned=%v denied=%v", pinned, got)
		}
		for _, bit := range []uint32{windows.DELETE, windows.WRITE_DAC, windows.WRITE_OWNER, 0x40, windows.GENERIC_ALL, windows.GENERIC_WRITE} {
			if !parentDangerousRights(0x116|bit, pinned) {
				t.Fatalf("replacement authority accepted: %x", bit)
			}
		}
	}
	if !parentDangerousRights(windows.FILE_WRITE_DATA, false) {
		t.Fatal("unleased ancestor permits FILE_ADD_FILE")
	}
	if parentDangerousRights(windows.FILE_GENERIC_READ, false) {
		t.Fatal("read-only rights rejected")
	}
}

func TestParentPinDoesNotAcceptAnotherLocation(t *testing.T) {
	if pinnedProgramData(`Z:\synthetic-not-ProgramData`) {
		t.Fatal("unrelated path inherited machine-folder exception")
	}
	var lease *ParentLease
	if lease.Close() != nil {
		t.Fatal("nil lease")
	}
}
