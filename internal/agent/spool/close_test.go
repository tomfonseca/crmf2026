package spool

import (
	"crypto/sha256"
	"os"
	"path/filepath"
	"testing"
)

func TestCloseQuiescesWriterBeforeLeaseRelease(t *testing.T) {
	root := filepath.Join(t.TempDir(), "spool")
	s, e := Create(t.Context(), root, 4)
	if e != nil {
		t.Fatal(e)
	}
	lot, e := s.Begin(t.Context(), "2026-04-01")
	if e != nil {
		t.Fatal(e)
	}
	if lot.Append(t.Context(), []Row{row()}) != nil || s.Close() != nil {
		t.Fatal("writer close")
	}
	before, e := os.ReadFile(filepath.Join(root, lot.id+".parquet"))
	if e != nil {
		t.Fatal(e)
	}
	other, e := Open(t.Context(), root, 4)
	if e != nil {
		t.Fatal(e)
	}
	defer other.Close()
	info := inspectOne(t, other)
	if _, e = other.Abandon(t.Context(), info.ID, info.AbandonToken); e != nil {
		t.Fatal(e)
	}
	if lot.Append(t.Context(), []Row{row()}) == nil {
		t.Fatal("closed writer appended after abandonment")
	}
	_ = lot.Stop()
	after, e := os.ReadFile(filepath.Join(root, lot.id+".parquet"))
	if e != nil || sha256.Sum256(before) != sha256.Sum256(after) {
		t.Fatal("producer wrote after lease release")
	}
}
