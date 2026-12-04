//go:build windows

package main

import (
	"golang.org/x/sys/windows/svc/mgr"
	"time"
)

type recoveryService interface {
	SetRecoveryActions([]mgr.RecoveryAction, uint32) error
	SetRecoveryActionsOnNonCrashFailures(bool) error
}

func configureServiceRecovery(s recoveryService) error {
	actions := []mgr.RecoveryAction{
		{Type: mgr.ServiceRestart, Delay: time.Minute},
		{Type: mgr.ServiceRestart, Delay: time.Minute},
		{Type: mgr.ServiceRestart, Delay: time.Minute},
	}
	if e := s.SetRecoveryActions(actions, 86400); e != nil {
		return e
	}
	// SCM must also recover a service reporting a nonzero service-specific exit,
	// not only a process crash. This is a separate native setting.
	return s.SetRecoveryActionsOnNonCrashFailures(true)
}
func setupServiceRecovery() int {
	m, e := mgr.Connect()
	if e != nil {
		return 1
	}
	defer m.Disconnect()
	s, e := m.OpenService("CRMFAgent")
	if e != nil {
		return 1
	}
	defer s.Close()
	if configureServiceRecovery(s) != nil {
		return 1
	}
	return 0
}
