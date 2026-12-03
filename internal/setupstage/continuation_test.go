package setupstage

import (
	"bytes"
	"context"
	"testing"
)

type fixtureTree struct {
	*fakeChild
	queries, closes    int
	queryErr, closeErr error
}

func (p *fixtureTree) treeQuiescent() error { p.queries++; return p.queryErr }
func (p *fixtureTree) close() error         { p.closes++; return p.closeErr }
func treeFixture() *fixtureTree             { return &fixtureTree{fakeChild: exited()} }

func TestOnlyReservedGraphicalPauseWithNativeProofRetains(t *testing.T) {
	for _, code := range []uint32{72, 73, 58, 3010} {
		s := fake()
		p := treeFixture()
		p.exit = code
		s.process = p
		l := ready(t, s)
		err := l.RunContinuable(context.Background())
		if code == ExitPaused {
			if err != nil || !l.Paused() || s.closes != 0 {
				t.Fatal("reserved graphical pause not retained")
			}
			if l.Close() != nil {
				t.Fatal("pause close")
			}
		} else {
			if err != ErrStage || l.Paused() || !l.ReconciliationAvailable() || s.closes != 0 {
				t.Fatal("UI failure erased or native scope not preserved for explicit inspection", code)
			}
			if l.Close() != nil {
				t.Fatal("failed UI scope close")
			}
		}
	}
	s := fake()
	p := treeFixture()
	p.exit = ExitPaused
	s.process = p
	l := ready(t, s)
	if l.Run(context.Background()) != ErrStage || l.Paused() {
		t.Fatal("ordinary Run accepts nonzero")
	}
}

func TestFailedUIContinuationPreservesFailureAndNeverReplaysOriginal(t *testing.T) {
	s := fake()
	p := treeFixture()
	p.exit = 58
	s.process = p
	l := ready(t, s)
	if l.RunContinuable(context.Background()) != ErrStage || !l.ReconciliationAvailable() || l.Paused() {
		t.Fatal("failed UI became success/pause")
	}
	result := bytes.Clone(s.files["handoff-result.json"])
	if !bytes.Contains(result, []byte(`"handoff_unconfirmed":true`)) {
		t.Fatal("UI failure not recorded")
	}
	next, err := l.Next(context.Background())
	if err != nil || l.Wait(context.Background()) != ErrStage || l.ReconciliationAvailable() {
		t.Fatal("old failure erased or old capability duplicated")
	}
	s.process = treeFixture()
	if next.RunContinuable(context.Background()) != nil || s.starts != 2 || s.writes != 8 || !bytes.Equal(result, s.files["handoff-result.json"]) {
		t.Fatal("original effect replay/reset")
	}
	if next.Close() != nil {
		t.Fatal("close")
	}
	s = fake()
	p = treeFixture()
	p.failure = ErrActive
	s.process = p
	l = ready(t, s)
	if l.RunContinuable(context.Background()) != ErrActive || l.ReconciliationAvailable() || l.Paused() || l.Close() != ErrActive {
		t.Fatal("unknown native lifetime became recoverable UI fault")
	}
}

func TestOriginalScopeCloseFailureRetainsAllCustody(t *testing.T) {
	s := fake()
	p := treeFixture()
	p.closeErr = ErrActive
	s.process = p
	l := ready(t, s)
	if l.Run(context.Background()) != ErrActive || l.Close() != ErrActive || s.closes != 0 || p.closes != 1 {
		t.Fatal("unknown native scope close released original store or became success")
	}
	if s.files["handoff-result.json"] != nil {
		t.Fatal("scope-close uncertainty published terminal evidence")
	}
}

func TestContinuationTransfersLiveOriginalOnceWithoutExtraction(t *testing.T) {
	s := fake()
	first := treeFixture()
	s.process = first
	l := ready(t, s)
	writes := s.writes
	if l.RunContinuable(context.Background()) != nil || s.closes != 0 || first.closes != 0 {
		t.Fatal("original guards not retained")
	}
	if _, ok := continuationRoots.Load(l.leaseState); !ok {
		t.Fatal("retained scope has no independent strong root")
	}
	originalIntent := bytes.Clone(s.files["handoff-intent.json"])
	originalResult := bytes.Clone(s.files["handoff-result.json"])
	copied := *l
	next, err := l.Next(context.Background())
	if err != nil || first.queries != 2 || first.closes != 1 || s.closes != 0 {
		t.Fatal("live scope not freshly reconciled/transferred")
	}
	if _, ok := continuationRoots.Load(l.leaseState); ok {
		t.Fatal("old owner root not transferred")
	}
	if _, ok := continuationRoots.Load(next.leaseState); !ok {
		t.Fatal("new owner lacks strong root")
	}
	if _, err := copied.Next(context.Background()); err != ErrStage || l.Run(context.Background()) != ErrStage || l.Close() != ErrStage {
		t.Fatal("copied old owner retained authority")
	}
	second := treeFixture()
	s.process = second
	if next.RunContinuable(context.Background()) != nil || s.starts != 2 || s.writes != writes || s.closes != 0 {
		t.Fatal("continuation extracted/reset/closed custody")
	}
	if !bytes.Equal(originalIntent, s.files["handoff-intent.json"]) || !bytes.Equal(originalResult, s.files["handoff-result.json"]) || s.files["handoff-02-intent.json"] == nil || s.files["handoff-02-result.json"] == nil {
		t.Fatal("old handoff overwritten or new session not fenced")
	}
	if next.Close() != nil || next.Close() != nil || second.closes != 1 || s.closes != 1 {
		t.Fatal("continuation close not exactly once")
	}
	if _, ok := continuationRoots.Load(next.leaseState); ok {
		t.Fatal("clean close kept stale capability root")
	}
}
func TestContinuationDoesNotTrustRecordedTreeBoolOrRootExit(t *testing.T) {
	s := fake()
	s.process = exited()
	l := ready(t, s)
	if l.RunContinuable(context.Background()) != ErrStage {
		t.Fatal("unscoped root alone admitted")
	}
	if _, err := l.Next(context.Background()); err != ErrStage {
		t.Fatal("missing native scope accepted")
	}
	// A fresh object with positive recorded booleans cannot mint a capability.
	s.files["handoff-result.json"] = document(retainedResult{1, true, 0, false, false, true})
	reconstructed := &Lease{&leaseState{store: s, retain: true, started: true, done: make(chan struct{})}}
	if _, err := reconstructed.Next(context.Background()); err != ErrStage {
		t.Fatal("wire/durable booleans became live scope authority")
	}
}
func TestContinuationUnknownFreshQueryQuarantinesOriginal(t *testing.T) {
	s := fake()
	original := treeFixture()
	s.process = original
	l := ready(t, s)
	if l.RunContinuable(context.Background()) != nil {
		t.Fatal("fixture")
	}
	original.queryErr = ErrActive
	if _, err := l.Next(context.Background()); err != ErrActive || l.Close() != ErrActive || original.closes != 0 || s.closes != 0 {
		t.Fatal("unknown scope released/reset")
	}
}
func TestContinuationCloseFailureNeverTransfersOrRetries(t *testing.T) {
	s := fake()
	original := treeFixture()
	s.process = original
	l := ready(t, s)
	if l.RunContinuable(context.Background()) != nil {
		t.Fatal("fixture")
	}
	original.closeErr = ErrActive
	if _, err := l.Next(context.Background()); err != ErrStage || original.closes != 1 || s.closes != 0 {
		t.Fatal("unknown close transferred")
	}
	if _, err := l.Next(context.Background()); err != ErrStage || l.Close() != ErrActive || original.closes != 1 {
		t.Fatal("close failure retried/forgotten")
	}
}
func TestContinuationResultWriteIsNotRetried(t *testing.T) {
	s := fake()
	s.process = treeFixture()
	l := ready(t, s)
	s.fail = "handoff-result.json"
	if l.RunContinuable(context.Background()) != ErrStage {
		t.Fatal("failed result accepted")
	}
	count := 0
	for _, event := range s.events {
		if event == "handoff-result.json" {
			count++
		}
	}
	if count != 1 {
		t.Fatal("uncertain result write replayed")
	}
	if _, err := l.Next(context.Background()); err != ErrStage {
		t.Fatal("failed result minted next")
	}
}
func TestContinuationBoundedSessionsAndCanonicalEvidenceNames(t *testing.T) {
	s := fake()
	l := ready(t, s)
	for n := 1; n <= 32; n++ {
		s.process = treeFixture()
		if l.RunContinuable(context.Background()) != nil {
			t.Fatal("session", n)
		}
		next, err := l.Next(context.Background())
		if n == 32 {
			if next != nil || err != ErrStage {
				t.Fatal("unbounded sessions")
			}
			if l.Close() != nil {
				t.Fatal("final close")
			}
		} else {
			if err != nil {
				t.Fatal("transfer", n)
			}
			l = next
		}
	}
	for _, name := range []string{"../handoff-02-intent.json", "handoff-01-intent.json", "handoff-2-intent.json", "handoff-33-intent.json", "handoff-02-result.json.bak", "loader-attempt.lock"} {
		if evidenceName(name) {
			t.Fatal("noncatalog evidence", name)
		}
	}
	if !evidenceName("handoff-32-result.json") {
		t.Fatal("bounded evidence")
	}
}
