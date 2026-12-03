//go:build windows

package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/crmf/crmf/internal/agent/runlog"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/agent/update"
	"github.com/google/uuid"
	"golang.org/x/sys/windows/svc"
)

// SCM channels/runtime effects are substituted. No host service is registered,
// started, stopped or inspected by these logical handler tests.
type fakePreparedRuntime struct {
	phase   string
	failure error
	calls   []string
	closed  bool
	entered chan struct{}
	block   bool
}

func (r *fakePreparedRuntime) Status(context.Context) (update.Plan, []update.Staged, error) {
	if r.phase == "idle" {
		return update.Plan{}, nil, nil
	}
	return update.Plan{ID: uuid.MustParse("11111111-1111-4111-8111-111111111111"), Stage: r.phase}, nil, nil
}
func (r *fakePreparedRuntime) Run(ctx context.Context, action string) error {
	r.calls = append(r.calls, action)
	if r.entered != nil {
		close(r.entered)
		r.entered = nil
	}
	if r.block {
		<-ctx.Done()
		return update.ErrUncertain
	}
	if action == "apply" {
		return r.failure
	}
	return nil
}
func (r *fakePreparedRuntime) Close() error { r.closed = true; return nil }
func TestPreparedUpdaterServiceNeverReplaysUncertainEffects(t *testing.T) {
	for _, phase := range []string{"stop_attempted", "select_attempted", "start_attempted", "rollback_stop_attempted", "rollback_select_attempted", "rollback_start_attempted", "unknown"} {
		r := &fakePreparedRuntime{phase: phase}
		if preparedCycle(context.Background(), r, func(runlog.Event) error { return nil }) == nil || len(r.calls) != 0 {
			t.Fatal("attempted effect replayed", phase)
		}
	}
	for _, failure := range []error{nil, update.ErrHealth, update.ErrUncertain, context.Canceled} {
		r := &fakePreparedRuntime{phase: "prepared", failure: failure}
		e := preparedCycle(context.Background(), r, func(runlog.Event) error { return nil })
		if errors.Is(failure, update.ErrHealth) {
			if e != nil || len(r.calls) != 2 || r.calls[1] != "rollback" {
				t.Fatal("bounded health failure not rolled back")
			}
		} else {
			if !errors.Is(e, failure) || len(r.calls) != 1 {
				t.Fatal("uncertain failure caused rollback/replay")
			}
		}
	}
}
func TestPreparedUpdaterServiceQuiescesBeforeClosing(t *testing.T) {
	entered := make(chan struct{})
	r := &fakePreparedRuntime{phase: "prepared", entered: entered, block: true}
	h := &preparedUpdateService{logRoot: filepath.Join(t.TempDir(), "logs"), open: func(context.Context) (preparedRuntime, error) { return r, nil }}
	requests := make(chan svc.ChangeRequest, 2)
	status := make(chan svc.Status, 8)
	done := make(chan bool, 1)
	go func() { specific, code := h.Execute(nil, requests, status); done <- !specific && code == 0 }()
	for _, want := range []svc.State{svc.StartPending, svc.Running} {
		select {
		case got := <-status:
			if got.State != want {
				t.Fatal("SCM state")
			}
		case <-time.After(5 * time.Second):
			t.Fatal("startup timeout")
		}
	}
	<-entered
	requests <- svc.ChangeRequest{Cmd: svc.Interrogate}
	if got := <-status; got.State != svc.Running {
		t.Fatal("interrogate")
	}
	requests <- svc.ChangeRequest{Cmd: svc.Stop}
	if got := <-status; got.State != svc.StopPending {
		t.Fatal("stop pending")
	}
	select {
	case ok := <-done:
		if !ok || !r.closed || len(r.calls) != 1 {
			t.Fatal("not quiescent")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("stop timeout")
	}
	files, e := filepath.Glob(filepath.Join(h.logRoot, "*.jsonl"))
	if e != nil || len(files) != 1 {
		t.Fatal("no local service log")
	}
	b, e := os.ReadFile(files[0])
	if e != nil || !bytes.Contains(b, []byte(`"event":"stopped"`)) || bytes.Contains(b, []byte(update.ErrUncertain.Error())) {
		t.Fatal("unsafe or missing lifecycle log")
	}
}
func TestPreparedUpdaterServiceRefusesMissingOriginalRuntime(t *testing.T) {
	h := &preparedUpdateService{open: func(context.Context) (preparedRuntime, error) { return nil, update.ErrUncertain }}
	specific, code := h.Execute(nil, make(chan svc.ChangeRequest), make(chan svc.Status, 4))
	if !specific || code == 0 {
		t.Fatal("missing runtime adopted")
	}
}
