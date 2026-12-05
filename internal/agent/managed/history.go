package managed

import (
	"context"
	"errors"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/crmf/crmf/internal/agent/history"
	"github.com/crmf/crmf/internal/agent/source"
	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/crmf/crmf/internal/shared/deviceclient"
	"github.com/crmf/crmf/internal/shared/rawsales"
)

// RunCold owns a separate spool, sender and retry clock.
// It never refreshes auth or writes hot telemetry. Hot/presence supply confirmed
// policy and their memory token; absence/expiry simply delays cold work.
func (o *ObservationSession) RunCold(ctx context.Context, pause time.Duration, report func(string)) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(o.life, cancel)
	defer stop()
	if pause <= 0 {
		pause = 30 * time.Second
	}
	var failures int
	for {
		reason := o.coldStep(ctx)
		if ctx.Err() != nil {
			return
		}
		if reason != "" && report != nil {
			report(reason)
		}
		delay := pause
		if reason != "" && !strings.HasPrefix(reason, "day:") {
			failures = min(failures+1, 7)
			delay = coldRetryDelay(failures, rand.Float64())
		} else {
			failures = 0
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-o.life.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}
func (o *ObservationSession) coldStep(ctx context.Context) (reason string) {
	if !o.mu.TryLock() {
		return ""
	}
	if o.closed || !o.api.HistoryCold() || o.token == "" {
		o.mu.Unlock()
		return ""
	}
	s := o.owner
	stepped := false
	defer func() {
		if reason == "" || stepped {
			return
		}
		stage, code := "cold_send", "unavailable"
		if detail, ok := strings.CutPrefix(reason, "send:"); ok {
			code = detail
		} else {
			switch reason {
			case "state", "spool", "read":
				stage, code = "cold_"+reason, "local_state"
			case "day_still_hot", "checksum_mismatch", "invalid":
				stage, code = "cold_receipt", reason
			}
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		s.recordOperationalFailure(ctx, "cold", stage, code)
	}()
	if !s.mu.TryLock() {
		o.mu.Unlock()
		return ""
	}
	config := s.lastConfig
	profile := s.config
	token := o.token
	version := o.agentVersion
	if !config.Valid() || !config.CaptureAuthorized || config.HistoryFrom == nil {
		s.mu.Unlock()
		o.mu.Unlock()
		return ""
	}
	s.tokenMu.Lock()
	accessReady := s.accessCache.token == token && s.accessCache.identity == o.identity && time.Until(s.accessCache.expiry) > 30*time.Second
	s.tokenMu.Unlock()
	if !accessReady {
		s.mu.Unlock()
		o.mu.Unlock()
		return ""
	}
	key, pw, e := s.secrets()
	clear(key)
	s.mu.Unlock()
	o.mu.Unlock()
	if e != nil {
		return "state"
	}
	defer clear(pw)
	root := s.root + ".history" // Additive sidecar; strict installation inventory stays unchanged.
	var local *spool.Store
	if _, e = os.Lstat(root); errors.Is(e, os.ErrNotExist) {
		local, e = spool.Create(ctx, root, profile.Source.SourceStore)
	} else if e == nil {
		local, e = spool.Open(ctx, root, profile.Source.SourceStore)
	}
	if e != nil || local == nil {
		return "spool"
	}
	defer func() {
		if local.Close() != nil {
			quarantined.Store(local, true)
			reason = "spool"
		}
	}()
	target := spool.TransferTarget{Origin: profile.Origin, Identity: o.identity}
	if e = local.EnableHistory(ctx, target); e != nil {
		return "spool"
	}
	client, e := deviceclient.NewRaw(s.deviceConfig(o.roots), o.identity)
	if e != nil {
		return "send:" + deviceclient.FailureReason(e)
	}
	defer client.Close()
	// Clock sampling is itself a cold ERP read, and therefore uses the gate.
	readCtx, release, ok := s.erpGate.Cold(ctx)
	if !ok {
		return ""
	}
	clock, e := source.ProbeClock(readCtx, profile.Source, pw)
	hotReady := false
	if e == nil && s.mu.TryLock() {
		hot, he := spool.Open(readCtx, filepath.Join(s.root, "spool"), profile.Source.SourceStore)
		if he == nil {
			hotReady, he = hot.InitialHotReady(readCtx, clock.LocalDate)
			if hot.Close() != nil {
				he = spool.ErrState
			}
		}
		s.mu.Unlock()
		if he != nil {
			e = he
		}
	}
	preempted := readCtx.Err() != nil
	release()
	if e != nil {
		if preempted {
			return ""
		}
		return "read"
	}
	runner := history.Runner{Local: local, Target: target, Sender: client, Token: token, Version: version}
	runner.Capture = func(ctx context.Context, day string, consume func([]rawsales.Row) error) (bool, error) {
		readCtx, release, ok := s.erpGate.Cold(ctx)
		if !ok {
			return false, nil
		}
		defer release()
		// Re-sample ERP date immediately before the frontier check and day read.
		clock, e := source.ProbeClock(readCtx, profile.Source, pw)
		if e != nil {
			return false, e
		}
		if !s.mu.TryLock() {
			return false, nil
		}
		hot, e := spool.Open(readCtx, filepath.Join(s.root, "spool"), profile.Source.SourceStore)
		if e != nil {
			s.mu.Unlock()
			return false, e
		}
		initialReady, ie := hot.InitialHotReady(readCtx, clock.LocalDate)
		if ie != nil || day[:7] < clock.LocalDate[:7] && !initialReady {
			ce := hot.Close()
			s.mu.Unlock()
			if ie != nil || ce != nil {
				return false, spool.ErrState
			}
			return false, nil
		}
		ready, e := hot.HandOffCold(readCtx, day, clock.LocalDate)
		ce := hot.Close()
		s.mu.Unlock()
		if e != nil || ce != nil {
			return false, spool.ErrState
		}
		if !ready {
			return false, nil
		}
		e = source.ReadDaySnapshot(readCtx, profile.Source, pw, day, consume)
		// Preemption is ordinary scheduling; partial generation is never sent.
		if readCtx.Err() != nil && ctx.Err() == nil {
			return false, nil
		}
		return e == nil, e
	}
	stepped = true
	defer func() {
		if reason != "" {
			reason = "day:" + reason
		}
	}()
	_, e = runner.Step(ctx, clock.LocalDate, *config.HistoryFrom)
	days, de := local.HistoryDays(ctx)
	if de == nil {
		summary, initial, pe := history.Progress(clock.LocalDate, *config.HistoryFrom, profile.Source.Timezone, days)
		if pe == nil {
			s.mu.Lock()
			s.historySummary = summary
			s.historyInitial = initial || !hotReady
			s.mu.Unlock()
		}
	}
	if e != nil {
		if errors.Is(e, history.ErrInvalid) {
			return "invalid"
		}
		if errors.Is(e, history.ErrDayHot) {
			return "day_still_hot"
		}
		if errors.Is(e, history.ErrChecksum) {
			return "checksum_mismatch"
		}
		if errors.Is(e, spool.ErrState) || errors.Is(e, spool.ErrLimit) {
			return "spool"
		}
		if errors.Is(e, source.ErrCapture) || errors.Is(e, source.ErrConnection) {
			return "read"
		}
		return "send:" + deviceclient.FailureReason(e)
	}
	return ""
}
