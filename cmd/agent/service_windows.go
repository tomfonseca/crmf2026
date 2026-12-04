//go:build windows

package main

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/crmf/crmf/internal/agent/managed"
	"github.com/crmf/crmf/internal/agent/privatefs"
	"github.com/crmf/crmf/internal/agent/runlog"
	"github.com/google/uuid"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/eventlog"
)

// Presence plus explicitly prepared queue only. Automatic ERP scheduling still
// requires the signed connector/MariaDB clock/admission contract.
func serveWindows(root string) int { return serveWindowsTrial(root, uuid.Nil) }
func serveWindowsTrial(root string, trial uuid.UUID) int {
	service, e := svc.IsWindowsService()
	if e != nil || !service || !filepath.IsAbs(root) {
		return 2
	}
	if windows.SetPriorityClass(windows.CurrentProcess(), windows.BELOW_NORMAL_PRIORITY_CLASS) != nil {
		return 1
	}
	if svc.Run("CRMFAgent", &queueService{root: root, trial: trial}) != nil {
		return 1
	}
	return 0
}

type queueService struct {
	root  string
	trial uuid.UUID
	// Internal fixture trust only; native entry always uses system trust (nil).
	roots *x509.CertPool
}

func (h *queueService) Execute(_ []string, requests <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	status <- svc.Status{State: svc.StartPending, WaitHint: 90000}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	startup, stopStartup := context.WithTimeout(ctx, 30*time.Second)
	store, e := managed.Open(startup, h.root)
	stopStartup()
	if e != nil {
		return true, serviceStartFailure(10, "abrir_configuracao", e)
	}
	current, e := store.Status(ctx)
	if e == nil && current.Phase != "paired" {
		e = errors.New("fase " + current.Phase)
	}
	if e != nil {
		_ = store.Close()
		return true, serviceStartFailure(11, "estado_nao_pareado", e)
	}
	// Local JSONL logs are best effort: a failure there must not take the
	// agent down. It is reported once in the Windows event log.
	opened, le := runlog.Open(runlog.Sidecar(h.root), runlog.Agent)
	if le != nil {
		serviceWarning("etapa log_abrir; " + privatefs.Detail(le))
		opened = nil
	}
	logs := &bestEffortLog{l: opened}
	if logs.Write(runlog.Starting) != nil {
		_ = logs.Close()
		_ = store.Close()
		return true, serviceStartFailure(13, "gravar_log", e)
	}
	if h.trial != uuid.Nil {
		probe, cancelProbe := context.WithTimeout(ctx, 25*time.Second)
		e = store.ProbeStartup(probe, h.trial, version)
		cancelProbe()
		if e != nil {
			_ = logs.Write(runlog.StartupFailed)
			_ = logs.Close()
			_ = store.Close()
			return true, serviceStartFailure(14, "teste_de_atualizacao", e)
		}
	}
	ops, e := store.NewObservations(ctx, h.roots)
	if e != nil {
		_ = logs.Write(runlog.StartupFailed)
		_ = logs.Close()
		_ = store.Close()
		return true, serviceStartFailure(15, "canal_com_central", e)
	}
	heartbeat := store.HeartbeatMessage(version, runtime.GOARCH)
	confirmed, e := presenceCycleResult(ctx, ops, heartbeat, logs)
	if e == nil && h.trial != uuid.Nil {
		step, done := context.WithTimeout(ctx, 5*time.Second)
		e = store.ConfirmStartupPresence(step, h.trial, version, confirmed)
		done()
	}
	if e != nil {
		ops.Close()
		_ = logs.Write(runlog.StartupFailed)
		_ = logs.Close()
		_ = store.Close()
		return true, serviceStartFailure(16, "primeiro_heartbeat", e)
	}
	if logs.Write(runlog.Ready) != nil {
		ops.Close()
		_ = logs.Close()
		_ = store.Close()
		return true, serviceStartFailure(17, "log_pronto", e)
	}
	done := make(chan error, 1)
	go func() {
		done <- scheduledAgentCycles(ctx, ops, heartbeat, logs, confirmed)
	}()
	running := svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	status <- running
	stopping := false
	logFailed := false
	for {
		select {
		case err := <-done:
			ops.Close()
			ce := store.Close()
			failed := ce != nil || err != nil && !stopping || logFailed
			event := runlog.Stopped
			if failed {
				event = runlog.ShutdownFailed
			}
			le := logs.Write(event)
			lc := logs.Close()
			if failed || le != nil || lc != nil {
				return true, serviceRuntimeFailure(err)
			}
			return false, 0
		case request, ok := <-requests:
			if !ok {
				if !stopping && logs.Write(runlog.Stopping) != nil {
					logFailed = true
				}
				stopping = true
				requests = nil
				cancel()
				continue
			}
			switch request.Cmd {
			case svc.Interrogate:
				status <- running
			case svc.Stop, svc.Shutdown:
				if !stopping {
					if logs.Write(runlog.Stopping) != nil {
						logFailed = true
					}
					stopping = true
					running = svc.Status{State: svc.StopPending, WaitHint: 90000}
					status <- running
					cancel()
				}
			}
		}
	}
}

// serviceStartFailure records WHERE startup stopped, as a distinct service exit
// code (sc.exe query) and in the Windows Application event log. Errors are
// fixed sentinels from managed/runlog/deviceclient and carry no secrets.
func serviceStartFailure(code uint32, step string, cause error) uint32 {
	msg := fmt.Sprintf("Agente CRMF não iniciou (código %d): etapa %s", code, step)
	if cause != nil {
		msg += "; " + privatefs.Detail(cause)
		if detail := managed.SetupFailureStep(cause); detail != "" {
			msg += " [" + detail + "]"
		}
	}
	if l, e := eventlog.Open("CRMFAgent"); e == nil {
		_ = l.Error(code, msg)
		_ = l.Close()
	}
	return code
}

// bestEffortLog never fails the service; the first write error is reported once.
type bestEffortLog struct {
	mu       sync.Mutex
	l        *runlog.Log
	warned   bool
	failures failureLimiter
}

func (b *bestEffortLog) Failure(stage, reason string) {
	b.failures.report(stage, reason, time.Now(), applicationFailure)
}

func (b *bestEffortLog) Write(event runlog.Event) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if event == runlog.CycleFailed {
		applicationFailure(100, "Agente CRMF: falha na etapa ciclo; nova tentativa agendada, salvo estado que exige inspeção.")
	}
	if b.l == nil {
		return nil
	}
	if e := b.l.Write(event); e != nil && !b.warned {
		b.warned = true
		serviceWarning("etapa log_abrir; " + privatefs.Detail(e))
	}
	return nil
}

func (b *bestEffortLog) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.l != nil {
		_ = b.l.Close()
	}
	return nil
}

func applicationFailure(id uint32, message string) {
	if l, e := eventlog.Open("CRMFAgent"); e == nil {
		_ = l.Error(id, message)
		_ = l.Close()
	}
}
func serviceRuntimeFailure(cause error) uint32 {
	step := "fechamento"
	var staged cycleStageError
	if errors.As(cause, &staged) {
		switch staged.stage {
		case "ciclo", "heartbeat":
			step = staged.stage
		}
	}
	applicationFailure(102, "Agente CRMF interrompido: etapa "+step+"; "+privatefs.Detail(cause)+"; estado local exige inspeção. Preserve configuração e spool.")
	return 1
}

func serviceWarning(msg string) {
	if l, e := eventlog.Open("CRMFAgent"); e == nil {
		_ = l.Warning(1, "Agente CRMF: "+msg)
		_ = l.Close()
	}
}
