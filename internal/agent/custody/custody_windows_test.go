//go:build windows

package custody_test

import (
	"bytes"
	"testing"

	"github.com/crmf/crmf/internal/agent/custody"
	"github.com/google/uuid"
)

func TestNativeMachineCustodyRoundTripAndInstallationBinding(t *testing.T) {
	id := uuid.New()
	original := []byte("synthetic-not-a-credential\x00\xff")
	sealed, e := custody.Seal(id, original)
	if e != nil {
		t.Fatal("native DPAPI seal unavailable")
	}
	if bytes.Contains(sealed, original) {
		t.Fatal("plaintext ciphertext")
	}
	got, e := custody.Open(id, sealed)
	if e != nil || !bytes.Equal(got, original) {
		t.Fatal("native DPAPI round trip")
	}
	if value, e := custody.Open(uuid.New(), sealed); e != custody.ErrUnavailable || value != nil {
		t.Fatal("installation context replaced")
	}
	sealed[len(sealed)/2] ^= 1
	if value, e := custody.Open(id, sealed); e != custody.ErrUnavailable || value != nil {
		t.Fatal("corrupt ciphertext accepted")
	}
}
func TestNativeMachineCustodyRefusesInvalidOrOversizedInput(t *testing.T) {
	for _, input := range [][]byte{nil, {}, make([]byte, custody.MaxPlaintext+1)} {
		if b, e := custody.Seal(uuid.New(), input); b != nil || e != custody.ErrUnavailable {
			t.Fatal("invalid plaintext accepted")
		}
	}
	for _, input := range [][]byte{nil, {}, []byte("not DPAPI"), make([]byte, custody.MaxCiphertext+1)} {
		if b, e := custody.Open(uuid.New(), input); b != nil || e != custody.ErrUnavailable {
			t.Fatal("invalid ciphertext accepted")
		}
	}
	if b, e := custody.Seal(uuid.Nil, []byte("synthetic")); b != nil || e != custody.ErrUnavailable {
		t.Fatal("missing original identity adopted")
	}
}
