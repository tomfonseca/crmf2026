package runlog

import (
	"bytes"
	"github.com/crmf/crmf/internal/agent/privatefs"
	"os"
	"path/filepath"
	"testing"
)

func TestHardLinkNeverAppendsToOrRemovesOriginalData(t *testing.T) {
	l := fixture(t, System)
	if l.Write(Ready) != nil {
		t.Fatal("seed log")
	}
	sourceDir := filepath.Join(t.TempDir(), "original")
	if privatefs.CreateSystem(sourceDir) != nil {
		t.Fatal("private source fixture")
	}
	source := filepath.Join(sourceDir, "original.bin")
	original := []byte("SYNTHETIC-ORIGINAL-PRESERVE\n")
	// Same protected ACL as logs, but not a log. A trusted/accidental hardlink
	// cannot turn a valid dated name into permission to append to another object.
	f, e := l.newFile(source)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.Write(original); e != nil {
		t.Fatal(e)
	}
	_ = f.Close()
	target := filepath.Join(l.root, "2026-11-28.jsonl")
	if e := os.Link(source, target); e != nil {
		t.Skip("hardlink creation unavailable")
	}
	if l.Write(CycleOK) == nil {
		t.Fatal("hardlinked data adopted")
	}
	after, e := os.ReadFile(source)
	if e != nil || !bytes.Equal(after, original) {
		t.Fatal("original data changed")
	}
	if _, e := os.Lstat(target); e != nil {
		t.Fatal("hardlink removed without authority")
	}
}
