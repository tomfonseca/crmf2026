package spool

import (
	"crypto/sha256"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func partialFixture(t *testing.T) (*Store, *Lot, string) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "spool")
	s, e := Create(t.Context(), root, 4)
	if e != nil {
		t.Fatal(e)
	}
	lot, e := s.Begin(t.Context(), "2026-04-01")
	if e != nil {
		t.Fatal(e)
	}
	r := row()
	r.Coupon = ptr("PRIVATE_FIXTURE_COUPON")
	if lot.Append(t.Context(), []Row{r}) != nil || lot.Stop() != nil {
		t.Fatal("partial fixture")
	}
	return s, lot, root
}
func inspectOne(t *testing.T, s *Store) LotInspection {
	t.Helper()
	report, e := s.Inspect(t.Context())
	if e != nil || len(report.Lots) != 1 {
		t.Fatal("inspection failed", e)
	}
	return report.Lots[0]
}
func TestInspectionAbandonPreservesAndAllocatesFresh(t *testing.T) {
	s, lot, root := partialFixture(t)
	defer s.Close()
	path := filepath.Join(root, lot.id+".parquet")
	before, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	info := inspectOne(t, s)
	report, _ := s.Inspect(t.Context())
	encoded, _ := json.Marshal(report)
	if info.State != "reading" || info.Receipt != nil || !info.Artifact.Present || info.Artifact.Bytes == nil || !validDigest(info.AbandonToken) || strings.Contains(string(encoded), "PRIVATE_FIXTURE_COUPON") {
		t.Fatal("inspection leaked rows or inferred completion")
	}
	var version int
	_ = s.db.QueryRow("SELECT version FROM identity").Scan(&version)
	if version != 1 {
		t.Fatal("inspection migrated schema")
	}
	result, e := s.Abandon(t.Context(), lot.id, info.AbandonToken)
	if e != nil || !result.LocalOnly || result.State != "abandoned" {
		t.Fatal(e)
	}
	after, e := os.ReadFile(path)
	if e != nil || sha256.Sum256(before) != sha256.Sum256(after) {
		t.Fatal("abandon changed artifact")
	}
	if _, _, e = s.ReadReady(t.Context(), lot.id); e == nil {
		t.Fatal("abandoned raw promoted to ready")
	}
	if _, e = s.Abandon(t.Context(), lot.id, info.AbandonToken); e == nil {
		t.Fatal("uninspected replay acknowledged")
	}
	if got := inspectOne(t, s); got.State != "abandoned" || got.AbandonedFrom != info.AbandonToken || got.AbandonToken != "" || got.Receipt != nil {
		t.Fatal("abandonment audit lost")
	}
	_ = s.Close()
	s, e = Open(t.Context(), root, 4)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if s.schema != 2 {
		t.Fatal("schema migration not persisted")
	}
	next, e := s.Begin(t.Context(), "2026-04-01")
	if e != nil || next.id == lot.id || next.seq <= lot.seq {
		t.Fatal("snapshot identity/sequence reused", e)
	}
	defer next.Stop()
	if next.Append(t.Context(), []Row{row()}) != nil {
		t.Fatal("new snapshot append")
	}
	r, e := next.Seal(t.Context())
	if e != nil || r.Rows != 1 {
		t.Fatal("new snapshot seal", e)
	}
	inspected, e := s.Inspect(t.Context())
	if e != nil || len(inspected.Lots) != 2 || inspected.Lots[0].State != "abandoned" || inspected.Lots[1].State != "ready" {
		t.Fatal("old/new snapshots mixed", e)
	}
}
func TestAbandonRefusesStaleWrongAndActive(t *testing.T) {
	s, lot, root := partialFixture(t)
	defer s.Close()
	info := inspectOne(t, s)
	for _, pair := range [][2]string{{strings.Repeat("f", 32), info.AbandonToken}, {lot.id, strings.Repeat("0", 64)}, {"../state.db", info.AbandonToken}, {lot.id, "bad"}} {
		if _, e := s.Abandon(t.Context(), pair[0], pair[1]); e == nil {
			t.Fatal("wrong/stale target accepted")
		}
	}
	if os.WriteFile(filepath.Join(root, lot.id+".parquet"), []byte("changed incomplete bytes"), 0600) != nil {
		t.Fatal("fixture change")
	}
	if _, e := s.Abandon(t.Context(), lot.id, info.AbandonToken); e == nil {
		t.Fatal("stale artifact hash accepted")
	}
	if s.schema != 1 {
		t.Fatal("refusal mutated schema")
	}
	another, e := Create(t.Context(), filepath.Join(t.TempDir(), "active"), 4)
	if e != nil {
		t.Fatal(e)
	}
	defer another.Close()
	active, e := another.Begin(t.Context(), "2026-04-01")
	if e != nil {
		t.Fatal(e)
	}
	defer active.Stop()
	if _, e = another.Inspect(t.Context()); e == nil {
		t.Fatal("live writer inspected for abandonment")
	}
	if _, e = another.Abandon(t.Context(), active.id, strings.Repeat("0", 64)); e == nil {
		t.Fatal("live capture abandoned")
	}
}
func TestReadyCannotBeAbandoned(t *testing.T) {
	s, e := Create(t.Context(), filepath.Join(t.TempDir(), "spool"), 4)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	l, e := s.Begin(t.Context(), "2026-04-01")
	if e != nil {
		t.Fatal(e)
	}
	r, e := l.Seal(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	info := inspectOne(t, s)
	if info.Receipt == nil || info.Receipt.Rows != 0 || info.AbandonToken != "" {
		t.Fatal("empty ready not explicit")
	}
	if _, e = s.Abandon(t.Context(), r.ID, strings.Repeat("0", 64)); e == nil {
		t.Fatal("ready abandoned")
	}
}
func TestMigrationFailureRollsBackAndRequiresReopen(t *testing.T) {
	s, lot, root := partialFixture(t)
	info := inspectOne(t, s)
	if _, e := s.db.Exec("CREATE TRIGGER fixture_fail BEFORE UPDATE ON identity BEGIN SELECT RAISE(ABORT,'synthetic failure'); END"); e != nil {
		t.Fatal(e)
	}
	if result, e := s.Abandon(t.Context(), lot.id, info.AbandonToken); e == nil || result != (Abandonment{}) {
		t.Fatal("partial migration success")
	}
	if _, e := s.Inspect(t.Context()); e == nil {
		t.Fatal("uncertain handle reused")
	}
	_ = s.Close()
	s, e := Open(t.Context(), root, 4)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if s.schema != 1 || inspectOne(t, s).State != "reading" {
		t.Fatal("migration rollback lost")
	}
	if _, e = s.Begin(t.Context(), "2026-04-01"); e == nil {
		t.Fatal("failed migration released pending capture")
	}
}
func TestAbandonedBytesRemainProtected(t *testing.T) {
	s, l, root := partialFixture(t)
	info := inspectOne(t, s)
	if _, e := s.Abandon(t.Context(), l.id, info.AbandonToken); e != nil {
		t.Fatal(e)
	}
	_ = s.Close()
	if os.WriteFile(filepath.Join(root, l.id+".parquet"), []byte("changed"), 0600) != nil {
		t.Fatal("fixture change")
	}
	if s, e := Open(t.Context(), root, 4); e == nil {
		_ = s.Close()
		t.Fatal("abandoned evidence change ignored")
	}
}
func TestMissingIncompleteIsNotZeroRows(t *testing.T) {
	s, l, root := partialFixture(t)
	defer s.Close()
	if os.Remove(filepath.Join(root, l.id+".parquet")) != nil {
		t.Fatal("fixture removal")
	}
	info := inspectOne(t, s)
	if info.Artifact.Present || info.Artifact.Bytes != nil || info.Receipt != nil {
		t.Fatal("missing inferred as zero")
	}
	if _, e := s.Abandon(t.Context(), l.id, info.AbandonToken); e != nil {
		t.Fatal(e)
	}
}
