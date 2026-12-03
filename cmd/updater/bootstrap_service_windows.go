//go:build windows

package main

import (
	"context"
	"errors"
	"time"

	"github.com/crmf/crmf/internal/agent/inventory"
	"github.com/crmf/crmf/internal/agent/runlog"
	"github.com/crmf/crmf/internal/updater/bootstrap"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
)

// Bootstrap and prepared-update service modes are mutually exclusive. This
// mode NEVER opens an update journal, changes SCM, starts an agent or uses ERP.
// Keep the existing updater's LocalSystem authority model; account provisioning
// and any future dedicated-account migration belong to a separate installer change.
func runBootstrapService(root string) int {
	service, e := svc.IsWindowsService()
	if e != nil || !service {
		return 2
	}
	user, e := windows.GetCurrentProcessToken().GetTokenUser()
	system, se := windows.CreateWellKnownSid(windows.WinLocalSystemSid)
	if e != nil || se != nil || !user.User.Sid.Equals(system) {
		return 1
	}
	if svc.Run("CRMFUpdater", &bootstrapService{root: root}) != nil {
		return 1
	}
	return 0
}

type bootstrapService struct{ root string }

func openBootstrap(ctx context.Context, root string) (*bootstrap.Store, error) {
	for {
		s, e := bootstrap.Open(ctx, root)
		if !errors.Is(e, bootstrap.ErrBusy) {
			return s, e
		}
		// Only lock contention, proven BEFORE a journal/network effect, is retried.
		timer := time.NewTimer(100 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
}
func bootstrapObservation(ctx context.Context, root string, central *bootstrap.Central, original bootstrap.Status, p bootstrap.Profile) error {
	s, e := openBootstrap(ctx, root)
	if e != nil {
		return e
	}
	inspect, e := s.Inspect(ctx)
	if e == nil && (inspect.InstallationID != original.InstallationID || s.Profile() != p || inspect.Phase != "paired") {
		e = bootstrap.ErrState
	}
	if e == nil {
		report := inventory.Collect()
		_, e = s.Report(ctx, version, report, central)
		// Reconciliation is read-only. After positive receipt/absence confirmation,
		// publish a DISTINCT fresh observation, never the previous POST again.
		if inspect.PendingObservationID != nil && (e == nil || errors.Is(e, bootstrap.ErrNotReceived)) {
			_, e = s.Report(ctx, version, report, central)
		}
	}
	if ce := s.Close(); ce != nil {
		return ce
	}
	return e
}
func (h *bootstrapService) Execute(_ []string, requests <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	current := svc.Status{State: svc.StartPending, WaitHint: 30000}
	status <- current
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// Validate the new namespace before creating a sidecar or contacting central.
	startupDeadline := time.Now().Add(25 * time.Second)
	startup, finish := context.WithDeadline(ctx, startupDeadline)
	s, e := openBootstrap(startup, h.root)
	var original bootstrap.Status
	var p bootstrap.Profile
	if e == nil {
		original, e = s.Status(startup)
		p = s.Profile()
		if ce := s.Close(); ce != nil {
			e = ce
		}
	}
	finish()
	if e != nil || original.Phase != "paired" {
		return true, 1
	}
	central, e := bootstrap.NewCentral(p, nil)
	if e != nil {
		return true, 1
	}
	defer central.Close()
	logs, e := runlog.Open(runlog.Sidecar(h.root), runlog.System)
	if e != nil {
		return true, 1
	}
	if logs.Write(runlog.Starting) != nil {
		_ = logs.Close()
		return true, 1
	}
	ready := make(chan struct{}, 1)
	done := make(chan error, 1)
	go func() {
		timer := time.NewTimer(0)
		defer timer.Stop()
		first := true
		for {
			select {
			case <-ctx.Done():
				done <- ctx.Err()
				return
			case <-timer.C:
				if e := logs.Write(runlog.HeartbeatStarted); e != nil {
					done <- e
					return
				}
				deadline := time.Now().Add(25 * time.Second)
				if first {
					deadline = startupDeadline
				}
				cycle, stop := context.WithDeadline(ctx, deadline)
				e := bootstrapObservation(cycle, h.root, central, original, p)
				stop()
				event := runlog.HeartbeatOK
				if e != nil {
					event = runlog.HeartbeatFailed
				}
				if le := logs.Write(event); le != nil {
					e = le
				}
				if e != nil {
					done <- e
					return
				}
				if first {
					if e = logs.Write(runlog.Ready); e != nil {
						done <- e
						return
					}
					first = false
					ready <- struct{}{}
				}
				timer.Reset(60 * time.Second)
			}
		}
	}()
	stopping, logFailed := false, false
	for {
		select {
		case <-ready:
			ready = nil
			if !stopping {
				current = svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
				status <- current
			}
		case e := <-done:
			failed := e != nil && !(stopping && errors.Is(e, context.Canceled)) || logFailed
			event := runlog.Stopped
			if failed {
				event = runlog.ShutdownFailed
				if current.State == svc.StartPending {
					event = runlog.StartupFailed
				}
			}
			le := logs.Write(event)
			ce := logs.Close()
			if failed || le != nil || ce != nil {
				return true, 1
			}
			return false, 0
		case request, ok := <-requests:
			if !ok {
				requests = nil
				request.Cmd = svc.Stop
			}
			switch request.Cmd {
			case svc.Interrogate:
				status <- current
			case svc.Stop, svc.Shutdown:
				if !stopping {
					stopping = true
					if logs.Write(runlog.Stopping) != nil {
						logFailed = true
					}
					current = svc.Status{State: svc.StopPending, WaitHint: 90000}
					status <- current
					cancel()
				}
			}
		}
	}
}
