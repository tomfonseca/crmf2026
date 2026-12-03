//go:build windows

package main

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"flag"
	"io"
	"path/filepath"
	"time"

	"github.com/crmf/crmf/internal/agent/runlog"
	"github.com/crmf/crmf/internal/agent/update"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
)

// The service executes only plans explicitly prepared in the original protected
// journal. It does not poll an invented target API, download, enroll or install.
func updaterService(args []string) int {
	fs := flag.NewFlagSet("service", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	root := fs.String("state", "", "")
	bootstrapRoot := fs.String("bootstrap-state", "", "")
	if fs.Parse(args) != nil || fs.NArg() != 0 {
		return 2
	}
	bootstrapProvided, stateProvided := false, false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "bootstrap-state" {
			bootstrapProvided = true
		}
		if f.Name == "state" {
			stateProvided = true
		}
	})
	if bootstrapProvided {
		if stateProvided || !filepath.IsAbs(*bootstrapRoot) {
			return 2
		}
		return runBootstrapService(*bootstrapRoot)
	}
	if !filepath.IsAbs(*root) {
		return 2
	}
	public, e := base64.RawURLEncoding.Strict().DecodeString(releasePublicKey)
	if e != nil || len(public) != ed25519.PublicKeySize {
		return 1
	}
	service, e := svc.IsWindowsService()
	if e != nil || !service {
		return 2
	}
	user, e := windows.GetCurrentProcessToken().GetTokenUser()
	system, se := windows.CreateWellKnownSid(windows.WinLocalSystemSid)
	if e != nil || se != nil || !user.User.Sid.Equals(system) {
		return 1
	}
	h := &preparedUpdateService{logRoot: runlog.Sidecar(*root), open: func(ctx context.Context) (preparedRuntime, error) { return update.OpenRuntime(ctx, *root, public) }}
	if svc.Run("CRMFUpdater", h) != nil {
		return 1
	}
	return 0
}

type preparedRuntime interface {
	Status(context.Context) (update.Plan, []update.Staged, error)
	Run(context.Context, string) error
	Close() error
}
type preparedUpdateService struct {
	open    func(context.Context) (preparedRuntime, error)
	logRoot string
}

func preparedCycle(ctx context.Context, r preparedRuntime, record func(runlog.Event) error) error {
	plan, _, e := r.Status(ctx)
	if e != nil {
		return update.ErrUncertain
	}
	if plan.ID == [16]byte{} {
		return nil
	}
	switch plan.Stage {
	case "confirmed", "rolled_back":
		return nil
	case "prepared", "stopped", "selected", "started":
		if err := record(runlog.ApplyStarted); err != nil {
			return err
		}
		e = r.Run(ctx, "apply")
		// A positive, bounded health failure permits the spec's rollback policy.
		// Cancellation/uncertain SCM effects never authorize an automatic rollback.
		if errors.Is(e, update.ErrHealth) && ctx.Err() == nil {
			le := record(runlog.HealthFailed)
			// Observability cannot suppress the already-authorized safety rollback.
			// Its authority remains the original journal and positive health result.
			if err := loggedRollback(ctx, r, record); err != nil {
				return err
			}
			return le
		}
		if e == nil {
			return record(runlog.ApplyConfirmed)
		}
		return e
	case "rollback_stopped", "rollback_selected", "rollback_started":
		return loggedRollback(ctx, r, record)
	default:
		return update.ErrUncertain
	}
}
func loggedRollback(ctx context.Context, r preparedRuntime, record func(runlog.Event) error) error {
	le := record(runlog.RollbackStarted)
	if e := r.Run(ctx, "rollback"); e != nil {
		return e
	}
	ce := record(runlog.RollbackConfirmed)
	if le != nil {
		return le
	}
	return ce
}
func (h *preparedUpdateService) Execute(_ []string, requests <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	status <- svc.Status{State: svc.StartPending, WaitHint: 30000}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	startup, finish := context.WithTimeout(ctx, 30*time.Second)
	store, e := h.open(startup)
	finish()
	if e != nil {
		return true, 1
	}
	logs, e := runlog.Open(h.logRoot, runlog.System)
	if e != nil {
		_ = store.Close()
		return true, 1
	}
	if logs.Write(runlog.Starting) != nil || logs.Write(runlog.Ready) != nil {
		_ = logs.Close()
		_ = store.Close()
		return true, 1
	}
	done := make(chan error, 1)
	go func() {
		timer := time.NewTimer(0)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				done <- ctx.Err()
				return
			case <-timer.C:
				if err := logs.Write(runlog.CycleStarted); err != nil {
					done <- err
					return
				}
				cycle, stop := context.WithTimeout(ctx, 12*time.Minute)
				err := preparedCycle(cycle, store, logs.Write)
				stop()
				event := runlog.CycleOK
				if err != nil {
					event = runlog.CycleFailed
					if ctx.Err() != nil {
						event = runlog.CycleCanceled
					}
				}
				le := logs.Write(event)
				if err != nil || le != nil {
					if le != nil {
						err = le
					}
					done <- err
					return
				}
				timer.Reset(30 * time.Second)
			}
		}
	}()
	current := svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	status <- current
	stopping := false
	logFailed := false
	for {
		select {
		case err := <-done:
			ce := store.Close()
			failed := ce != nil || err != nil && !stopping || logFailed
			event := runlog.Stopped
			if failed {
				event = runlog.ShutdownFailed
			}
			le := logs.Write(event)
			lc := logs.Close()
			if failed || le != nil || lc != nil {
				return true, 1
			}
			return false, 0
		case request, ok := <-requests:
			if !ok {
				if !stopping && logs.Write(runlog.Stopping) != nil {
					logFailed = true
				}
				requests = nil
				stopping = true
				cancel()
				continue
			}
			switch request.Cmd {
			case svc.Interrogate:
				status <- current
			case svc.Stop, svc.Shutdown:
				if !stopping {
					if logs.Write(runlog.Stopping) != nil {
						logFailed = true
					}
					stopping = true
					current = svc.Status{State: svc.StopPending, WaitHint: 90000}
					status <- current
					cancel()
				}
			}
		}
	}
}
