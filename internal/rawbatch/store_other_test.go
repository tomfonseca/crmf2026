//go:build !linux

package rawbatch_test

import (
	"errors"
	"github.com/crmf/crmf/internal/rawbatch"
	"testing"
)

func TestUnsupportedPlatformNeverWeakensPrivateStorage(t *testing.T) {
	if _, err := rawbatch.NewStore(t.TempDir(), 1024); !errors.Is(err, rawbatch.ErrUnavailable) {
		t.Fatalf("unsupported private storage was enabled: %v", err)
	}
}
