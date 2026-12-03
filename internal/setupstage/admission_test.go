package setupstage

import (
	"context"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/setupbundle"
)

type fakeAdmission struct {
	closes  int
	failure error
}

func (g *fakeAdmission) Close() error { g.closes++; return g.failure }

func TestUnconfiguredPublisherStopsBeforeBundleOrNativeFactory(t *testing.T) {
	// No source FS is even provided. Empty compiled policy must reject before any
	// filesystem/ProgramData activity, even if this method is called accidentally.
	lease, err := Prepare(context.Background(), nil, nil)
	if err != ErrStage || lease != nil {
		t.Fatal("unconfigured distribution admitted")
	}
}

func TestAdmissionRetainedUntilKnownWorkerExit(t *testing.T) {
	s := fake()
	process := &fakeChild{done: make(chan struct{})}
	s.process = process
	admission := &fakeAdmission{}
	source, pins := payloadFixture()
	lease, err := prepare(context.Background(), source, pins, func(setupbundle.Report) (store, error) { return &admittedStore{store: s, admission: admission}, nil })
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	returned := make(chan error, 1)
	go func() { returned <- lease.Run(ctx) }()
	deadline := time.After(3 * time.Second)
	for {
		lease.mu.Lock()
		active := lease.active
		lease.mu.Unlock()
		if active {
			break
		}
		select {
		case <-deadline:
			t.Fatal("fake child not started")
		default:
			time.Sleep(time.Millisecond)
		}
	}
	cancel()
	if <-returned != ErrActive || lease.Close() != ErrActive || admission.closes != 0 {
		t.Fatal("active worker lost self guard")
	}
	close(process.done)
	if lease.Wait(context.Background()) != nil || admission.closes != 1 || s.closes != 1 || lease.Close() != nil {
		t.Fatal("known exit did not release admission once")
	}
}

func TestAdmissionCloseFailureCannotBecomeSuccess(t *testing.T) {
	s := fake()
	s.process = exited()
	admission := &fakeAdmission{failure: ErrStage}
	source, pins := payloadFixture()
	lease, err := prepare(context.Background(), source, pins, func(setupbundle.Report) (store, error) { return &admittedStore{store: s, admission: admission}, nil })
	if err != nil || lease.Run(context.Background()) != ErrStage || admission.closes != 1 || s.closes != 1 {
		t.Fatal("admission close error lost")
	}
}
