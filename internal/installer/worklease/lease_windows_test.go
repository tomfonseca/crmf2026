//go:build windows

package worklease

import (
	"github.com/crmf/crmf/internal/agent/testenv"
	"github.com/crmf/crmf/internal/installer/journeywire"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMain(m *testing.M) { os.Exit(testenv.Run(m.Run)) }
func TestOriginalActorExclusionAndImmutablePublicPackage(t *testing.T) {
	root := filepath.Join(t.TempDir(), "actor")
	first, e := Create(root)
	if e != nil {
		t.Fatal(e)
	}
	defer first.Close()
	hash := strings.Repeat("a", 64)
	if e = first.BindPackage(hash, true); e != nil {
		t.Fatal(e)
	}
	if _, e = first.Begin(journeywire.ProtectAgent); e != nil {
		t.Fatal(e)
	}
	if second, e := Open(root); e == nil {
		_ = second.Close()
		t.Fatal("second actor entered original gap")
	}
	if _, e = first.Begin(journeywire.ProtectAgent); e == nil {
		t.Fatal("same actor dispatched twice")
	}
	if e = first.Finish(); e != nil {
		t.Fatal(e)
	}
	if e = first.Close(); e != nil {
		t.Fatal(e)
	}
	second, e := Open(root)
	if e != nil {
		t.Fatal(e)
	}
	defer second.Close()
	if e = second.BindPackage(strings.Repeat("b", 64), false); e == nil {
		t.Fatal("another package adopted original attempt")
	}
	if e = second.BindPackage(hash, false); e != nil {
		t.Fatal(e)
	}
	if e = second.BindPackage(hash, true); e == nil {
		t.Fatal("original pin overwritten")
	}
	if _, e = second.Begin(journeywire.Resume); e != nil {
		t.Fatal(e)
	}
	if e = second.Finish(); e != nil {
		t.Fatal(e)
	}
}
func TestMissingResultDoesNotAllowImplicitReplayOrReset(t *testing.T) {
	root := filepath.Join(t.TempDir(), "actor")
	owner, e := Create(root)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = owner.Begin(journeywire.InstallUpdater); e != nil {
		t.Fatal(e)
	}
	if e = owner.Close(); e != nil {
		t.Fatal(e)
	}
	// New native lock proves prior lease holder no longer owns effects. It does
	// NOT remove its unmatched intent or issue bootstrap dispatch permissions.
	owner, e = Open(root)
	if e != nil {
		t.Fatal(e)
	}
	defer owner.Close()
	entries, e := os.ReadDir(root)
	if e != nil || len(entries) != 2 {
		t.Fatal("original unmatched intent lost")
	}
	if _, e = Create(root); e == nil {
		t.Fatal("existing root reset")
	}
}
