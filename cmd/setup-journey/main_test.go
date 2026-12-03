package main

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"testing"

	"github.com/crmf/crmf/internal/setupbundle"
	"github.com/crmf/crmf/internal/setupstage"
)

type fixtureLease struct {
	runs, waits, closes       int
	runErr, waitErr, closeErr error
	active                    bool
}

func (l *fixtureLease) Run(context.Context) error { l.runs++; return l.runErr }
func (l *fixtureLease) Wait(context.Context) error {
	l.waits++
	if l.waitErr != setupstage.ErrActive {
		l.active = false
	}
	return l.waitErr
}
func (l *fixtureLease) Close() error {
	l.closes++
	if l.active {
		return setupstage.ErrActive
	}
	return l.closeErr
}
func TestOnlyProvenAdmissionAbsencePrepares(t *testing.T) {
	for _, missing := range []bool{false, true} {
		t.Run(map[bool]string{false: "unknown", true: "absent"}[missing], func(t *testing.T) {
			prepares := 0
			l := &fixtureLease{}
			recover := func(context.Context, fs.FS, []setupbundle.Entry) (stagedLease, error) {
				if missing {
					return nil, setupstage.ErrNoOriginal
				}
				return nil, setupstage.ErrStage
			}
			prepare := func(context.Context, fs.FS, []setupbundle.Entry) (stagedLease, error) { prepares++; return l, nil }
			result := execute(nil, nil, recover, prepare)
			if missing {
				if prepares != 1 || l.runs != 1 || result.code != 0 {
					t.Fatal("fresh path")
				}
			} else if prepares != 0 || l.runs != 0 || result.code != 1 {
				t.Fatal("uncertainty created fresh stage")
			}
		})
	}
}
func TestRecoveredPreparedLeaseRunsOnceWithoutNewPrepare(t *testing.T) {
	l := &fixtureLease{}
	result := execute(nil, nil, func(context.Context, fs.FS, []setupbundle.Entry) (stagedLease, error) { return l, nil }, func(context.Context, fs.FS, []setupbundle.Entry) (stagedLease, error) {
		t.Fatal("new prepare")
		return nil, nil
	})
	if result.code != 0 || result.hold || l.runs != 1 || l.closes != 1 {
		t.Fatal("original not used exactly once")
	}
}
func TestOriginalStartErrorWaitsSameActorAndPreservesFailure(t *testing.T) {
	l := &fixtureLease{runErr: setupstage.ErrStage, active: true}
	result := execute(nil, nil, func(context.Context, fs.FS, []setupbundle.Entry) (stagedLease, error) { return l, nil }, nil)
	if result.code != 1 || result.hold || l.runs != 1 || l.waits != 1 || l.closes != 2 {
		t.Fatal("lost/retried original or erased start error")
	}
}
func TestUnknownWaitOrCloseRetainsOriginal(t *testing.T) {
	for _, waitFailure := range []bool{false, true} {
		l := &fixtureLease{closeErr: setupstage.ErrStage}
		if waitFailure {
			l.active = true
			l.waitErr = setupstage.ErrActive
		}
		result := execute(nil, nil, func(context.Context, fs.FS, []setupbundle.Entry) (stagedLease, error) { return l, nil }, nil)
		if result.code != 1 || !result.hold || result.original != l || l.runs != 1 {
			t.Fatal("uncertain original lost")
		}
	}
}
func TestPartialFactoryActorNeverRunsOrFallsBack(t *testing.T) {
	l := &fixtureLease{active: true}
	result := execute(nil, nil, func(context.Context, fs.FS, []setupbundle.Entry) (stagedLease, error) {
		return l, setupstage.ErrNoOriginal
	}, func(context.Context, fs.FS, []setupbundle.Entry) (stagedLease, error) {
		t.Fatal("partial absence fell back")
		return nil, nil
	})
	if !result.hold || result.original != l || l.runs != 0 || l.waits != 0 {
		t.Fatal("partial actor lost/replayed")
	}
}
func TestDefaultEmptyPublisherFailsWithoutBundleOrNativeEffects(t *testing.T) {
	oldPayload, oldPins := payload, pins
	defer func() { payload, pins = oldPayload, oldPins }()
	payload = nil
	pins = nil
	var out, diagnostic bytes.Buffer
	result := run(nil, &out, &diagnostic)
	if result.code != 1 || result.hold || out.Len() != 0 || diagnostic.Len() == 0 {
		t.Fatal("unconfigured admission accepted")
	}
}
func TestSelectorsNeverReachExecution(t *testing.T) {
	for _, args := range [][]string{{"--stage"}, {"--elevate"}, {"--resume"}, {"--force"}, {"--package", "outside"}, {"--inspect-bundle", "outside"}} {
		var out, diag bytes.Buffer
		if result := run(args, &out, &diag); result.code != 2 || result.hold || out.Len() != 0 {
			t.Fatal("selector accepted")
		}
	}
}
func TestOriginalRunErrorCannotBecomeSuccess(t *testing.T) {
	l := &fixtureLease{runErr: errors.New("synthetic")}
	if result := settle(l, l.runErr, true); result.code != 1 || result.hold {
		t.Fatal("failure erased")
	}
}
