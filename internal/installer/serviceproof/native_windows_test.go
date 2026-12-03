//go:build windows

package serviceproof

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"unsafe"

	"github.com/google/uuid"
)

func TestNativeSCMQueryOnlyRecognizesRandomMissingService(t *testing.T) {
	// Never inspect/start/control an installed CRMF service. Open only one fresh,
	// unregistered random name with SC_MANAGER_CONNECT / SERVICE_QUERY_* rights.
	r, e := openQueryService("CRMFProofFixture_" + uuid.NewString())
	if r != nil {
		_ = r.Close()
		t.Fatal("random fixture service unexpectedly exists")
	}
	if !errors.Is(e, errAbsent) {
		t.Fatalf("read-only native absence was not established: %v", e)
	}
}
func TestNativeReadOnlyWindowsEventLogSnapshot(t *testing.T) {
	// Validate the actual QueryServiceConfig(2)/Status decoders using one built-in
	// OS service. Query rights only; no event contents or installed CRMF state.
	r, e := openQueryService("EventLog")
	if e != nil {
		t.Fatal("built-in query-only service unavailable", e)
	}
	defer r.Close()
	s, e := r.Snapshot()
	if e != nil || s.Command == "" || s.Account == "" || !validState(s.State, s.PID) {
		t.Fatal("bounded native service snapshot failed", e)
	}
}
func TestNativeHashOnlyOwnTemporaryFileAndRejectLink(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "synthetic.exe")
	content := []byte("synthetic data, not an executable or credential")
	if e := os.WriteFile(path, content, 0600); e != nil {
		t.Fatal(e)
	}
	hash, e := (nativeBackend{}).HashBinary(context.Background(), path)
	expected := sha256.Sum256(content)
	if e != nil || hash != hex.EncodeToString(expected[:]) {
		t.Fatalf("native read-only hash failed: %v", e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e = (nativeBackend{}).HashBinary(ctx, path); !errors.Is(e, ErrUnconfirmed) {
		t.Fatal("cancelled native read accepted")
	}
	link := filepath.Join(root, "linked.exe")
	if e := os.Symlink(path, link); e != nil {
		t.Log("symlink-negative probe unavailable without changing Windows privileges")
		return
	}
	if _, e = (nativeBackend{}).HashBinary(context.Background(), link); !errors.Is(e, ErrUnconfirmed) {
		t.Fatal("reparse file followed")
	}
}
func TestNativeBoundedUTF16NeverReadsOutsideKernelBuffer(t *testing.T) {
	b := make([]byte, 8)
	b[0] = 'a'
	s, e := boundedText(b, (*uint16)(unsafe.Pointer(&b[0])))
	if e != nil || s != "a" {
		t.Fatal("bounded string not decoded")
	}
	other := []uint16{1, 0}
	if _, e = boundedText(b, &other[0]); !errors.Is(e, ErrUnconfirmed) {
		t.Fatal("external pointer followed")
	}
	for i := range b {
		b[i] = 1
	}
	if _, e = boundedText(b, (*uint16)(unsafe.Pointer(&b[0]))); !errors.Is(e, ErrUnconfirmed) {
		t.Fatal("unterminated buffer accepted")
	}
}
