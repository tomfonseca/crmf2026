package setupstage

import (
	"context"
	"fmt"
	"strings"
	"sync"
)

// Successful retention/transfer outlives an abandoned await/caller reference.
// Only explicit clean Close/ownership transfer removes a root; never expiry.
var continuationRoots sync.Map

// ExitPaused is a reserved GRAPHICAL-HOST exit, not an MSI/service success code.
// Only RunContinuable plus native whole-tree proof can retain it as paused.
const ExitPaused uint32 = 72

// ExitInitializationFailed is emitted ONLY before the managed backend exists.
// A FIRST session can close after fresh original native tree/close proof. On a
// resumed session earlier SCM/MSI effects may exist, so normal retention applies.
const ExitInitializationFailed uint32 = 74

func (l *Lease) Paused() bool {
	if l == nil || l.leaseState == nil {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.paused && l.retained != nil && !l.active && !l.closed && l.outcome == nil
}

// ReconciliationAvailable means the UI FAILED, but the original live native
// scope was positively quiescent. It is NOT a successful pause/product effect.
// A new explicitly-requested UI begins by Inspect; product dispatch fences stay.
func (l *Lease) ReconciliationAvailable() bool {
	if l == nil || l.leaseState == nil {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.reconcile && l.retained != nil && !l.active && !l.closed && l.outcome == ErrStage
}

type retainedResult struct {
	Schema               int    `json:"schema_version"`
	WorkerExited         bool   `json:"worker_exited"`
	ExitCode             uint32 `json:"exit_code"`
	HandoffUnconfirmed   bool   `json:"handoff_unconfirmed"`
	OperationalConfirmed bool   `json:"operational_confirmed"`
	ProcessTreeQuiescent bool   `json:"process_tree_quiescent"`
}

// Next transfers the retained original custody into ONE new graphical session.
// Requires this LIVE lease, exact original native job and a fresh native query;
// no new admission, extraction, actor reset, PID lookup or journal-only reopen.
// Losing this capability after parent crash remains fail-closed.
func (l *Lease) Next(ctx context.Context) (*Lease, error) {
	if l == nil || l.leaseState == nil || ctx == nil {
		return nil, ErrStage
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if ctx.Err() != nil || l.store == nil || l.closed || l.active || !l.retain || l.retained == nil || l.closeErr != nil {
		return nil, ErrStage
	}
	session := l.session
	if session == 0 {
		session = 1
	}
	if session >= 32 {
		return nil, ErrStage
	}
	scope, ok := l.retained.(interface{ treeQuiescent() error })
	if !ok || scope.treeQuiescent() != nil {
		l.active = true
		l.outcome = ErrActive
		uncertain.Store(l, l.retained)
		return nil, ErrActive
	}
	if l.retained.close() != nil {
		l.active = true
		l.closeErr = ErrStage
		uncertain.Store(l, l.retained)
		return nil, ErrStage
	}
	base := l.store
	if prior, ok := base.(*continuationStore); ok {
		base = prior.store
	}
	next := &Lease{&leaseState{store: &continuationStore{store: base, session: session + 1}, done: make(chan struct{}), session: session + 1}}
	continuationRoots.Store(next.leaseState, next)
	continuationRoots.Delete(l.leaseState)
	l.retained = nil
	l.store = nil
	l.closed = true // copied leases cannot duplicate transfer
	return next, nil
}

type continuationStore struct {
	store
	session uint32
}

func (s *continuationStore) evidence(name string, body []byte) error {
	if s.session < 2 || s.session > 32 {
		return ErrStage
	}
	switch name {
	case "handoff-intent.json":
		name = fmt.Sprintf("handoff-%02d-intent.json", s.session)
	case "handoff-result.json":
		name = fmt.Sprintf("handoff-%02d-result.json", s.session)
	default:
		return ErrStage
	}
	return s.store.evidence(name, body)
}
func evidenceName(name string) bool {
	switch name {
	case "stage-intent.json", "stage-sealed.json", "handoff-intent.json", "handoff-result.json":
		return true
	}
	if !strings.HasPrefix(name, "handoff-") {
		return false
	}
	for n := uint32(2); n <= 32; n++ {
		if name == fmt.Sprintf("handoff-%02d-intent.json", n) || name == fmt.Sprintf("handoff-%02d-result.json", n) {
			return true
		}
	}
	return false
}
