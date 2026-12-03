//go:build windows

package setupstage

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

// No protected roots, machine ACL changes, token/elevation or real handoff.
func TestNativeAttemptExclusionPrimitiveOnPersonalFixture(t *testing.T) {
	path := filepath.Join(t.TempDir(), "original-attempt.lock")
	original, err := exclusiveAttemptFile(path, windows.CREATE_NEW, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = original.WriteString(attemptMarker); err != nil || original.Sync() != nil {
		t.Fatal("marker")
	}
	for _, mode := range []uint32{windows.OPEN_EXISTING, windows.CREATE_NEW} {
		other, err := exclusiveAttemptFile(path, mode, nil)
		if err == nil || other != nil {
			t.Fatal("exclusive original actuator duplicated")
		}
	}
	if err = original.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := exclusiveAttemptFile(path, windows.OPEN_EXISTING, nil)
	if err != nil {
		t.Fatal("original lock not reopenable after native close", err)
	}
	if err = reopened.Close(); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(path)
	if err != nil || string(body) != attemptMarker {
		t.Fatal("original marker overwritten")
	}
	// No conversion of the personal fixture descriptor into machine authority.
	machine, err := attemptLock(path, false)
	if err == nil || machine != nil {
		t.Fatal("personal owner admitted as protected machine state")
	}
}
func TestReadGuardClassifiesOnlyDirectMissingLeaf(t *testing.T) {
	dir := t.TempDir()
	file, err := openReadGuard(filepath.Join(dir, "absent.json"))
	if file != nil || err != windows.ERROR_FILE_NOT_FOUND {
		t.Fatal("authoritative leaf absence lost")
	}
	file, err = openReadGuard(filepath.Join(dir, "missing-parent", "absent.json"))
	if file != nil || err == nil || err == windows.ERROR_FILE_NOT_FOUND {
		t.Fatal("unknown ancestry promoted to leaf absence")
	}
}
