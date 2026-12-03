// Package setupstage implements private staging and a single-use worker handoff.
// Public Prepare requires self publisher admission, but this is NOT operational
// authorization or pre-UAC ancestor custody. Callers still owe trusted immutable
// embedded pins and full distribution admission. The LAB inspector does not
// call this package. Native elevated/lifecycle acceptance remains outstanding.
package setupstage

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"sync"

	"github.com/crmf/crmf/internal/setupbundle"
	"github.com/crmf/crmf/internal/setuppublisher"
)

var ErrStage = errors.New("setup staging unconfirmed; preserve original artifacts; do not retry")
var ErrActive = errors.New("setup worker not confirmed exited; preserve staging and handles")

const configHash = "f0daf6867870d0be9a2dc775b85d0d73834746a2af5a2e8367e1a9b7da9c6651"

type store interface {
	evidence(string, []byte) error // CreateNew + flush; fixed journal names only.
	write(context.Context, setupbundle.Entry, io.Reader) error
	seal([]setupbundle.Entry) error       // Closed directory, hashes, custody and retained read guards.
	start(context.Context) (child, error) // Recheck custody before direct CreateProcess, no shell/argv selectors.
	close() error                         // Close handles only. Never delete files or terminate a child.
}

type child interface {
	wait() (uint32, error) // Native implementation waits root AND bound descendants. No kill/retry.
	close() error
}

type factory func(setupbundle.Report) (store, error)

// Lease is single-use. Keep it until Close succeeds; cancellation is not proof
// of child exit. Close refuses while a worker might still be running.
type Lease struct{ *leaseState }

// A copied Lease still shares this one state/mutex and cannot duplicate a start.
type leaseState struct {
	mu                      sync.Mutex
	store                   store
	started, closed, active bool
	hasChild                bool
	done                    chan struct{}
	outcome                 error
	closeErr                error
	retain                  bool
	retained                child
	session                 uint32
	paused                  bool
	reconcile               bool
}

// Retain resources if waiting itself fails: the child may still be using DLLs.
// There is deliberately no public reset/expiry that could authorize a replay.
var uncertain sync.Map

// Prepare creates a NEW private attempt, never an existing installation/root.
// Self publisher admission must succeed BEFORE staging I/O. Windows then requires
// an elevated token and protected fixed-NTFS ancestry. The compiled publisher is
// unconfigured, so this API currently refuses before nativeFactory. It is not
// wired to any LAB executable or operator command.
func Prepare(ctx context.Context, source fs.FS, pins []setupbundle.Entry) (*Lease, error) {
	admission, err := setuppublisher.AdmitSelf(ctx)
	if err != nil {
		return nil, ErrStage
	}
	lease, err := prepare(ctx, source, pins, func(report setupbundle.Report) (store, error) {
		staged, createErr := nativeFactory(report)
		if createErr != nil || staged == nil {
			return staged, createErr
		}
		return &admittedStore{store: staged, admission: admission}, nil
	})
	if err != nil {
		if admission.Close() != nil {
			uncertain.Store(admission, admission)
		}
		return nil, ErrStage
	}
	return lease, nil
}

// Retain self-file admission for the entire staged child lifetime, not just
// preparation. This is still not ancestor ACL admission or UAC path custody.
type admittedStore struct {
	store
	admission io.Closer
}

func (s *admittedStore) close() error {
	storeErr := s.store.close()
	if storeErr != nil {
		uncertain.Store(s, s)
		return ErrStage
	}
	admissionErr := s.admission.Close()
	if admissionErr != nil {
		return ErrStage
	}
	return nil
}

func prepare(ctx context.Context, source fs.FS, pins []setupbundle.Entry, begin factory) (*Lease, error) {
	if ctx == nil || ctx.Err() != nil {
		return nil, ErrStage
	}
	pins = append([]setupbundle.Entry(nil), pins...)
	report, err := setupbundle.Verify(source, pins)
	if err != nil || ctx.Err() != nil {
		return nil, ErrStage
	}
	if !canonicalConfig(pins) {
		return nil, ErrStage
	}
	staged, err := begin(report)
	if err != nil || staged == nil {
		if staged != nil {
			if staged.close() != nil {
				uncertain.Store(staged, staged)
			}
		}
		return nil, ErrStage
	}
	ok := false
	defer func() {
		if !ok {
			if staged.close() != nil {
				uncertain.Store(staged, staged)
			}
		}
	}()
	if staged.evidence("stage-intent.json", document(struct {
		Schema int                `json:"schema_version"`
		Bundle setupbundle.Report `json:"bundle"`
	}{1, report})) != nil {
		return nil, ErrStage
	}
	for _, pin := range pins {
		if ctx.Err() != nil {
			return nil, ErrStage
		}
		file, openErr := source.Open(pin.Name)
		if openErr != nil {
			return nil, ErrStage
		}
		writeErr := staged.write(ctx, pin, file)
		closeErr := file.Close()
		if writeErr != nil || closeErr != nil {
			return nil, ErrStage
		}
	}
	if ctx.Err() != nil || staged.seal(pins) != nil {
		return nil, ErrStage
	}
	if staged.evidence("stage-sealed.json", document(struct {
		Schema int                `json:"schema_version"`
		Bundle setupbundle.Report `json:"bundle"`
	}{1, report})) != nil {
		return nil, ErrStage
	}
	if ctx.Err() != nil {
		return nil, ErrStage
	}
	ok = true
	return &Lease{&leaseState{store: staged, done: make(chan struct{})}}, nil
}

// Run consumes the one handoff attempt, including journal/start failures.
// Context cancellation does not kill the child or release the staging guards.
func (l *Lease) Run(ctx context.Context) error { return l.run(ctx, false) }

// RunContinuable opts into retaining the ORIGINAL native scope/actuator after
// successful UI exit. Only Next on this live capability may create a new UI
// session; journal booleans or a newly-opened inspector cannot mint it.
func (l *Lease) RunContinuable(ctx context.Context) error { return l.run(ctx, true) }

func (l *Lease) run(ctx context.Context, retain bool) error {
	if l == nil || l.leaseState == nil || ctx == nil {
		return ErrStage
	}
	l.mu.Lock()
	if l.store == nil || l.closed || l.started {
		l.mu.Unlock()
		return ErrStage
	}
	l.started = true
	l.retain = retain
	if ctx.Err() != nil {
		l.mu.Unlock()
		return ErrStage
	}
	if l.store.evidence("handoff-intent.json", []byte("{\"schema_version\":1,\"operation\":\"start_original_worker\"}\n")) != nil {
		l.mu.Unlock()
		return ErrStage
	}
	if ctx.Err() != nil {
		l.mu.Unlock()
		return ErrStage
	}
	process, err := l.store.start(ctx)
	if process != nil {
		if err != nil {
			l.outcome = ErrStage
		} // Later exit cannot erase start uncertainty.
		l.active = true
		l.hasChild = true
		go l.observe(process)
	}
	if err != nil || process == nil {
		l.mu.Unlock()
		return ErrStage
	}
	l.mu.Unlock()
	return l.Wait(ctx)
}

// Wait consults this exact child again without creating a new handoff attempt.
// An unconfirmed native wait remains unconfirmed; no restart or identity change.
func (l *Lease) Wait(ctx context.Context) error {
	if l == nil || l.leaseState == nil || ctx == nil {
		return ErrStage
	}
	l.mu.Lock()
	if !l.hasChild {
		l.mu.Unlock()
		return ErrStage
	}
	done := l.done
	l.mu.Unlock()
	select {
	case <-ctx.Done():
		return ErrActive
	case <-done:
		l.mu.Lock()
		defer l.mu.Unlock()
		return l.outcome
	}
}

func (l *Lease) observe(process child) {
	exit, waitErr := process.wait()
	treeConfirmed := false
	if scoped, ok := process.(interface{ treeQuiescent() error }); ok && waitErr == nil {
		waitErr = scoped.treeQuiescent()
		treeConfirmed = waitErr == nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if waitErr != nil {
		// Do not close process or pinned files when exit cannot be confirmed.
		l.outcome = ErrActive
		uncertain.Store(l, process)
		close(l.done)
		return
	}
	l.active = false
	resultAttempted := false
	// Retain the LIVE native job and every original guard, rather than promote
	// the following durable result into future authority. Next re-queries it.
	l.paused = l.retain && treeConfirmed && exit == ExitPaused
	// A typed failure before the backend exists cannot dispatch product work.
	// This only applies to the FIRST handoff; never erase prior-session effects.
	initializationFailed := exit == ExitInitializationFailed && l.session <= 1
	if l.retain && treeConfirmed && l.outcome == nil && !initializationFailed {
		resultAttempted = true
		uiFault := exit != 0 && !l.paused
		if l.store.evidence("handoff-result.json", document(retainedResult{1, true, exit, uiFault, false, true})) == nil {
			l.reconcile = uiFault
			if uiFault {
				l.outcome = ErrStage
			}
			l.retained = process
			continuationRoots.Store(l.leaseState, l)
			close(l.done)
			return
		}
		l.outcome = ErrStage
	}
	if l.retain && !treeConfirmed {
		l.outcome = ErrStage
	}
	closeErr := process.close()
	if closeErr != nil {
		// Close may include a FRESH scope query. Its failure cannot release the
		// actuator/ancestry/publisher or publish a terminal result from old facts.
		l.active = true
		l.outcome = ErrActive
		l.closeErr = ErrStage
		uncertain.Store(l, process)
		close(l.done)
		return
	}
	var evidenceErr error
	if !resultAttempted {
		evidenceErr = l.store.evidence("handoff-result.json", document(struct {
			Schema               int    `json:"schema_version"`
			WorkerExited         bool   `json:"worker_exited"`
			ExitCode             uint32 `json:"exit_code"`
			HandoffUnconfirmed   bool   `json:"handoff_unconfirmed"`
			OperationalConfirmed bool   `json:"operational_confirmed"`
			ProcessTreeQuiescent bool   `json:"process_tree_quiescent,omitempty"`
		}{1, true, exit, exit != 0 || l.outcome != nil || closeErr != nil, false, treeConfirmed}))
	}
	// Known exit permits releasing OS guards, even if the caller already left
	// after cancellation. All files and the permanent admission remain intact.
	storeErr := l.store.close()
	l.closed = true
	if storeErr != nil || closeErr != nil {
		l.closeErr = ErrStage
		uncertain.Store(l, process)
	}
	if storeErr == nil {
		continuationRoots.Delete(l.leaseState)
	}
	if exit != 0 || closeErr != nil || evidenceErr != nil || storeErr != nil {
		l.outcome = ErrStage
	}
	close(l.done)
}

// Close never removes evidence or stops a process, and refuses an uncertain exit.
func (l *Lease) Close() error {
	if l == nil || l.leaseState == nil {
		return ErrStage
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.store == nil {
		return ErrStage
	}
	if l.active {
		return ErrActive
	}
	if l.closed {
		return l.closeErr
	}
	l.closed = true
	if l.retained != nil {
		if l.retained.close() != nil {
			l.closeErr = ErrStage
			uncertain.Store(l, l.retained)
			return l.closeErr
		}
		l.retained = nil
	}
	if l.store.close() != nil {
		l.closeErr = ErrStage
		uncertain.Store(l, l.store)
	}
	if l.closeErr == nil {
		continuationRoots.Delete(l.leaseState)
	}
	return l.closeErr
}

func document(value any) []byte {
	data, err := json.Marshal(value)
	if err != nil {
		panic("fixed setup evidence schema invalid")
	}
	return append(data, '\n')
}
