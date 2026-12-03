//go:build windows

package main

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/crmf/crmf/internal/agent/privatefs"
	"github.com/crmf/crmf/internal/agent/runlog"
	"github.com/crmf/crmf/internal/agent/update"
	"golang.org/x/sys/windows/svc"
)

func TestUpdaterLogsHealthRollbackWithoutRawErrors(t *testing.T) {
	r := &fakePreparedRuntime{phase: "prepared", failure: update.ErrHealth}
	var got []runlog.Event
	e := preparedCycle(context.Background(), r, func(event runlog.Event) error { got = append(got, event); return nil })
	want := []runlog.Event{runlog.ApplyStarted, runlog.HealthFailed, runlog.RollbackStarted, runlog.RollbackConfirmed}
	if e != nil || len(got) != len(want) {
		t.Fatal("health/rollback events", e)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatal("wrong event order")
		}
	}
}
func TestUpdaterLoggingFailureCannotAuthorizeApplyOrSuppressHealthRollback(t *testing.T) {
	for failAt := 0; failAt < 4; failAt++ {
		r := &fakePreparedRuntime{phase: "prepared", failure: update.ErrHealth}
		count := 0
		e := preparedCycle(context.Background(), r, func(runlog.Event) error {
			current := count
			count++
			if current == failAt {
				return runlog.ErrFull
			}
			return nil
		})
		if !errors.Is(e, runlog.ErrFull) {
			t.Fatal("logging failure hidden")
		}
		expectedCalls := 0
		if failAt > 0 {
			expectedCalls = 2 // positive health failure, not the log, authorizes rollback
		}
		if len(r.calls) != expectedCalls {
			t.Fatal("apply/health rollback logging invariant", failAt, len(r.calls))
		}
	}
}
func TestUpdaterMissingLogMarkerStopsBeforeRuntimeEffects(t *testing.T) {
	r := &fakePreparedRuntime{phase: "prepared"}
	root := filepath.Join(t.TempDir(), "logs")
	if privatefs.CreateSystem(root) != nil {
		t.Fatal("fixture log directory")
	}
	h := &preparedUpdateService{logRoot: root, open: func(context.Context) (preparedRuntime, error) { return r, nil }}
	specific, code := h.Execute(nil, make(chan svc.ChangeRequest), make(chan svc.Status, 4))
	if !specific || code == 0 || !r.closed || len(r.calls) != 0 {
		t.Fatal("unsafe log initialization caused effects")
	}
}
