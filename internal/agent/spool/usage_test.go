package spool

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestUsageReadOnlyOriginalAndLockedMissingUnknown(t *testing.T) {
	ctx := context.Background()
	root := filepath.Join(t.TempDir(), "spool")
	s, e := Create(ctx, root, 4)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = ObserveUsage(ctx, root, 4); e == nil {
		t.Fatal("live writer lease bypassed")
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	before, e := os.ReadFile(filepath.Join(root, "state.db"))
	if e != nil {
		t.Fatal(e)
	}
	u, e := ObserveUsage(ctx, root, 4)
	if e != nil || u.Lots != 0 || u.TotalBytes <= 0 || u.ArtifactBytes != 0 {
		t.Fatal("empty resource observation", u, e)
	}
	after, e := os.ReadFile(filepath.Join(root, "state.db"))
	if e != nil || !bytes.Equal(before, after) {
		t.Fatal("telemetry changed existing SQLite/schema")
	}
	if _, e = ObserveUsage(ctx, filepath.Join(root, "missing"), 4); e == nil {
		t.Fatal("missing unknown treated as zero")
	}
	if _, e = os.Stat(filepath.Join(root, "missing")); !os.IsNotExist(e) {
		t.Fatal("telemetry recreated missing state")
	}
	s, e = Open(ctx, root, 4)
	if e != nil {
		t.Fatal(e)
	}
	lot, e := s.Begin(ctx, "2026-04-01")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = lot.Seal(ctx); e != nil {
		t.Fatal(e)
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	u, e = ObserveUsage(ctx, root, 4)
	if e != nil || u.Lots != 1 || u.Ready != 1 || u.ArtifactBytes <= 0 || u.TotalBytes < u.ArtifactBytes {
		t.Fatal("artifact bytes/count unavailable", u, e)
	}
	before, e = os.ReadFile(filepath.Join(root, "state.db"))
	if e != nil {
		t.Fatal(e)
	}
	// Unknown file is preserved and yields no partial successful counters.
	f, e := os.OpenFile(filepath.Join(root, "unknown"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		t.Fatal(e)
	}
	_ = f.Close()
	if got, e := ObserveUsage(ctx, root, 4); e == nil || got.Lots != 0 {
		t.Fatal("foreign inventory accepted")
	}
	after, e = os.ReadFile(filepath.Join(root, "state.db"))
	if e != nil || !bytes.Equal(before, after) {
		t.Fatal("failed sampling repaired state")
	}
}
