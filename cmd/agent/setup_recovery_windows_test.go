//go:build windows

package main

import (
	"errors"
	"testing"
	"time"

	"golang.org/x/sys/windows/svc/mgr"
)

type recoveryProbe struct {
	failActions, failFlag bool
	actions               []mgr.RecoveryAction
	reset                 uint32
	flag                  bool
}

func (p *recoveryProbe) SetRecoveryActions(a []mgr.RecoveryAction, reset uint32) error {
	p.actions = a
	p.reset = reset
	if p.failActions {
		return errors.New("synthetic SCM failure")
	}
	return nil
}
func (p *recoveryProbe) SetRecoveryActionsOnNonCrashFailures(flag bool) error {
	p.flag = flag
	if p.failFlag {
		return errors.New("synthetic flag failure")
	}
	return nil
}
func TestInstallerRecoveryIncludesServiceSpecificFailures(t *testing.T) {
	p := &recoveryProbe{}
	if e := configureServiceRecovery(p); e != nil {
		t.Fatal(e)
	}
	if len(p.actions) != 3 || p.reset != 86400 || !p.flag {
		t.Fatal(p)
	}
	for _, a := range p.actions {
		if a.Type != mgr.ServiceRestart || a.Delay != time.Minute {
			t.Fatal(a)
		}
	}
	for _, p := range []*recoveryProbe{{failActions: true}, {failFlag: true}} {
		if configureServiceRecovery(p) == nil {
			t.Fatal("installer would ignore recovery failure")
		}
	}
}
