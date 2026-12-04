package managed

import (
	"context"
	"crypto/x509"
	"path/filepath"
	"time"

	"github.com/crmf/crmf/internal/agent/source"
	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/crmf/crmf/internal/agent/transfer"
	"github.com/crmf/crmf/internal/shared/deviceclient"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
)

// Capture is date-explicit and requires a matching live server authorization
// before ERP business I/O. No Windows-clock date or implicit source binding.
func (s *Store) Capture(ctx context.Context, day string, roots *x509.CertPool) (spool.Receipt, error) {
	return s.captureAuthorized(ctx, day, "", "", roots)
}
func (s *Store) captureAuthorized(ctx context.Context, day, track, connector string, roots *x509.CertPool) (result spool.Receipt, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var zero spool.Receipt
	state, e := s.status(ctx)
	if e != nil || state.Phase != "paired" {
		return zero, ErrState
	}
	key, pw, e := s.secrets()
	clear(key)
	if e != nil {
		return zero, ErrState
	}
	defer clear(pw)
	local, e := spool.Open(ctx, filepath.Join(s.root, "spool"), s.config.Source.SourceStore)
	if e != nil {
		s.uncertain = true
		return zero, ErrState
	}
	defer func() {
		if local.Close() != nil {
			quarantined.Store(local, true)
			s.uncertain = true
			result = zero
			err = ErrState
		}
	}()
	report, e := local.Inspect(ctx)
	if e != nil {
		return zero, ErrState
	}
	// A pending or uncertain prior lot must be resolved, not bypassed by reextracting.
	complete := map[string]bool{}
	for _, r := range report.Transfers {
		if r.Target.Origin != s.config.Origin || r.Target.Identity != state.Identity {
			return zero, ErrState
		}
		complete[r.LocalID] = r.State == "raw_received"
	}
	for _, lot := range report.Lots {
		if lot.State != "abandoned" && !complete[lot.ID] {
			return zero, ErrState
		}
	}
	token, identity, e := s.access(ctx, roots)
	if e != nil {
		return zero, ErrState
	}
	api, e := deviceclient.NewRaw(s.deviceConfig(roots), identity)
	if e != nil {
		return zero, ErrState
	}
	defer api.Close()
	grant, e := api.CaptureAuthorization(ctx, token)
	if e != nil || grant.Day != day || grant.SourceStore != s.config.Source.SourceStore || track != "" && grant.Track != track || connector != "" && grant.Connector != connector {
		return zero, ErrState
	}
	receipt, e := source.CaptureLocal(ctx, s.config.Source, pw, day, local)
	if e != nil {
		return zero, ErrState
	}
	return receipt, nil
}
func (s *Store) Transfer(ctx context.Context, id, action, track, connector string, roots *x509.CertPool) (record spool.TransferRecord, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var zero spool.TransferRecord
	state, e := s.status(ctx)
	if e != nil || state.Phase != "paired" {
		return zero, ErrState
	}
	identity := state.Identity
	token := ""
	if action != "prepare" {
		token, identity, e = s.access(ctx, roots)
		if e != nil {
			return zero, ErrState
		}
	}
	client, e := deviceclient.NewRaw(s.deviceConfig(roots), identity)
	if e != nil {
		return zero, ErrState
	}
	defer client.Close()
	local, e := spool.Open(ctx, filepath.Join(s.root, "spool"), s.config.Source.SourceStore)
	if e != nil {
		s.uncertain = true
		return zero, ErrState
	}
	defer func() {
		if local.Close() != nil {
			quarantined.Store(local, true)
			s.uncertain = true
			record = zero
			err = ErrState
		}
	}()
	var result spool.TransferRecord
	switch action {
	case "prepare":
		result, e = transfer.Prepare(ctx, local, id, client, track, connector)
	case "send":
		result, e = transfer.Send(ctx, local, id, client, token)
	case "upload-reserved":
		result, e = transfer.UploadReserved(ctx, local, id, client, token)
	case "reconcile":
		result, e = transfer.Reconcile(ctx, local, id, client, token)
	case "complete":
		result, e = transfer.Complete(ctx, local, id, client, token)
	default:
		return zero, ErrState
	}
	if e != nil {
		return zero, ErrState
	}
	return result, nil
}

// QueueOnce executes an explicitly armed first cycle, or retains prepared-only
// behavior when unarmed. Any uncertain attempt stops. No POST/PUT replay,
// implicit enrollment recovery, open-ended capture or source deletion.
func (s *Store) QueueOnce(ctx context.Context, roots *x509.CertPool) error {
	release, ge := s.erpGate.Hot(ctx)
	if ge != nil {
		return ge
	}
	defer release()
	armed, e := s.hasCycle()
	if e != nil {
		return e
	}
	if armed {
		_, e = s.CycleOnce(ctx, roots)
		return e
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lastConfig.CaptureAuthorized {
		token, identity, e := s.access(ctx, roots)
		if e != nil {
			return e
		}
		interval := time.Duration(s.config.IntervalSeconds) * time.Second
		interval = selectQueueInterval(interval, s.lastConfig.HotInterval)
		return s.continuous(ctx, roots, token, identity, interval)
	}
	return s.queueOnce(ctx, roots, func(ctx context.Context) (string, rawprotocol.Identity, error) { return s.access(ctx, roots) })
}

// Caller holds s.mu. Session providers cannot reenter Store methods.
func (s *Store) queueOnce(ctx context.Context, roots *x509.CertPool, access func(context.Context) (string, rawprotocol.Identity, error)) error {
	return s.queueOnceWithOpener(ctx, roots, access, spool.Open)
}
func (s *Store) queueOnceWithOpener(ctx context.Context, roots *x509.CertPool, access func(context.Context) (string, rawprotocol.Identity, error), openExisting func(context.Context, string, int32) (*spool.Store, error)) (err error) {
	state, e := s.status(ctx)
	if e != nil || state.Phase != "paired" {
		return ErrState
	}
	// Existing-spool Open only validates lease/SQLite identity/integrity. Finish
	// this bounded local preflight even if Stop arrives mid-open: conflating its
	// cancellation with an unknown storage failure poisons otherwise intact
	// custody. Actual inspection/auth/transfer keep the ORIGINAL cancel context.
	preflight, finishPreflight := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	local, e := openExisting(preflight, filepath.Join(s.root, "spool"), s.config.Source.SourceStore)
	finishPreflight()
	if e != nil {
		s.uncertain = true
		return ErrState
	}
	defer func() {
		if local.Close() != nil {
			quarantined.Store(local, true)
			s.uncertain = true
			err = ErrState
		}
	}()
	if e = ctx.Err(); e != nil {
		return e
	}
	report, e := local.Inspect(ctx)
	if e != nil {
		return ErrState
	}
	records := map[string]spool.TransferRecord{}
	for _, r := range report.Transfers {
		records[r.LocalID] = r
		if r.State != "prepared" && r.State != "raw_received" {
			return ErrState
		}
	}
	for _, lot := range report.Lots {
		if lot.State == "abandoned" {
			continue
		}
		if lot.State != "ready" {
			return ErrState
		}
		if _, ok := records[lot.ID]; !ok {
			return ErrState
		}
	}
	prepared := false
	for _, r := range records {
		prepared = prepared || !r.Inline && r.State == "prepared"
	}
	if !prepared {
		return nil
	}
	token, identity, e := access(ctx)
	if e != nil || identity != state.Identity {
		return ErrState
	}
	client, e := deviceclient.NewRaw(s.deviceConfig(roots), identity)
	if e != nil {
		return ErrState
	}
	defer client.Close()
	for _, lot := range report.Lots {
		if record, ok := records[lot.ID]; ok && !record.Inline && record.State == "prepared" {
			if _, e = transfer.Send(ctx, local, lot.ID, client, token); e != nil {
				return ErrState
			}
		}
	}
	return nil
}
