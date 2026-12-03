//go:build !windows

package custody_test

import (
	"github.com/crmf/crmf/internal/agent/custody"
	"github.com/google/uuid"
	"testing"
)

func TestMachineCustodyNoNonWindowsFallback(t *testing.T) {
	if b, e := custody.Seal(uuid.New(), []byte("synthetic")); b != nil || e != custody.ErrUnavailable {
		t.Fatal("non-Windows fallback")
	}
	if b, e := custody.Open(uuid.New(), []byte("synthetic")); b != nil || e != custody.ErrUnavailable {
		t.Fatal("non-Windows adoption")
	}
}
