package setupstage

import (
	"bytes"
	"context"
	"testing"
)

// 74 is reserved to authority initialization BEFORE construction of the backend.
// Only FIRST session may retire; a resumed UI may have earlier broker effects.
func TestFirstInitializationFailureClosesWithoutContinuationOrSuccess(t *testing.T) {
	s := fake()
	p := treeFixture()
	p.exit = 74
	s.process = p
	l := ready(t, s)
	if l.RunContinuable(context.Background()) != ErrStage {
		t.Fatal("initialization failure became success")
	}
	if l.Paused() || l.ReconciliationAvailable() || s.closes != 1 || p.closes != 1 {
		t.Fatal("first pre-backend failure retained an unusable guardian or lost clean closure")
	}
	if _, err := l.Next(context.Background()); err != ErrStage {
		t.Fatal("terminal failure minted continuation")
	}
	if l.RunContinuable(context.Background()) != ErrStage || s.starts != 1 {
		t.Fatal("terminal attempt replayed")
	}
	if l.Close() != nil || s.closes != 1 {
		t.Fatal("terminal close was not idempotent")
	}
	if !bytes.Contains(s.files["handoff-result.json"], []byte(`"handoff_unconfirmed":true`)) || !bytes.Contains(s.files["handoff-result.json"], []byte(`"operational_confirmed":false`)) {
		t.Fatal("terminal initialization failure erased error or became operational success")
	}
	if _, ok := continuationRoots.Load(l.leaseState); ok {
		t.Fatal("clean terminal failure kept continuation capability")
	}
}
func TestResumedInitializationFailurePreservesPossibleEarlierEffects(t *testing.T) {
	s := fake()
	s.process = treeFixture()
	l := ready(t, s)
	if l.RunContinuable(context.Background()) != nil {
		t.Fatal("fixture")
	}
	next, err := l.Next(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	p := treeFixture()
	p.exit = 74
	s.process = p
	if next.RunContinuable(context.Background()) != ErrStage || !next.ReconciliationAvailable() || s.closes != 0 || p.closes != 0 {
		t.Fatal("resumed initialization failure released possible older effects")
	}
	if next.Close() != nil {
		t.Fatal("fixture close")
	}
}
func TestInitializationStatusNeverOverridesUnknownOriginalNativeScope(t *testing.T) {
	for _, kind := range []string{"wait", "query", "close"} {
		t.Run(kind, func(t *testing.T) {
			s := fake()
			p := treeFixture()
			p.exit = 74
			switch kind {
			case "wait":
				p.failure = ErrActive
			case "query":
				p.queryErr = ErrActive
			case "close":
				p.closeErr = ErrActive
			}
			s.process = p
			l := ready(t, s)
			if l.RunContinuable(context.Background()) != ErrActive || l.ReconciliationAvailable() || l.Paused() || s.closes != 0 || l.Close() != ErrActive {
				t.Fatal("typed exit replaced original native proof or released custody")
			}
		})
	}
}
