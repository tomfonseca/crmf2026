// Package transfer coordinates durable raw conservation. Legacy writes remain
// single-attempt; only E08 inline idempotency permits bounded identical replay.
// It never extracts, deletes, re-pairs or trusts negative lookups as retry authority.
package transfer

import (
	"context"
	"errors"

	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/crmf/crmf/internal/shared/deviceclient"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
)

var ErrUnconfirmed = errors.New("transfer unconfirmed; preserve sealed local batch and original identity; inspect explicitly; no automatic write retry")

func target(c *deviceclient.RawClient) spool.TransferTarget {
	return spool.TransferTarget{Origin: c.Origin(), Identity: c.Identity()}
}
func record(ctx context.Context, s *spool.Store, id string, c *deviceclient.RawClient) (spool.TransferRecord, error) {
	var zero spool.TransferRecord
	if s == nil || c == nil {
		return zero, ErrUnconfirmed
	}
	records, e := s.Transfers(ctx)
	if e != nil {
		return zero, ErrUnconfirmed
	}
	for _, r := range records {
		if r.LocalID == id && !r.Inline && r.Target == target(c) {
			return r, nil
		}
	}
	return zero, ErrUnconfirmed
}
func matches(r spool.TransferRecord, status rawprotocol.Status) bool {
	return status.Identity == r.Target.Identity && status.RequestID == r.RequestID && status.Announcement == r.Announcement && status.RawOnly && !status.DeletionAuthorized && (r.BatchID == uuid.Nil || status.BatchID == r.BatchID)
}

// Prepare pins destination/device and allocates the request UUID in SQLite. No
// network. The caller supplies a deliberate local-only connector label/track.
func Prepare(ctx context.Context, s *spool.Store, id string, c *deviceclient.RawClient, track, connector string) (spool.TransferRecord, error) {
	if s == nil || c == nil {
		return spool.TransferRecord{}, ErrUnconfirmed
	}
	r, e := s.PrepareTransfer(ctx, id, target(c), track, connector)
	if e != nil {
		return spool.TransferRecord{}, ErrUnconfirmed
	}
	return r, nil
}

// Send starts ONLY a prepared transfer, persists intent before EACH write and
// attempts POST/PUT once. Existing uncertain/reserved transfers require explicit
// Reconcile or UploadReserved, never a scheduler replay of Send.
func Send(ctx context.Context, s *spool.Store, id string, c *deviceclient.RawClient, token string) (spool.TransferRecord, error) {
	var zero spool.TransferRecord
	r, e := record(ctx, s, id, c)
	if e != nil || r.State != "prepared" {
		return zero, ErrUnconfirmed
	}
	r, e = s.AdvanceTransfer(ctx, r, "reserve_attempted", uuid.Nil)
	if e != nil {
		return zero, ErrUnconfirmed
	}
	status, e := c.Reserve(ctx, token, r.RequestID, r.Announcement)
	if e != nil || !matches(r, status) || status.State != "reserved" {
		return zero, ErrUnconfirmed
	}
	if _, e = s.AdvanceTransfer(ctx, r, "reserved", status.BatchID); e != nil {
		return zero, ErrUnconfirmed
	}
	return UploadReserved(ctx, s, id, c, token)
}

// UploadReserved is explicit transfer continuation, NOT capture/page restart.
// Only a durably reserved lot with NO upload intent may send its sealed bytes.
func UploadReserved(ctx context.Context, s *spool.Store, id string, c *deviceclient.RawClient, token string) (spool.TransferRecord, error) {
	var zero spool.TransferRecord
	r, e := record(ctx, s, id, c)
	if e != nil || r.State != "reserved" {
		return zero, ErrUnconfirmed
	}
	receipt, data, e := s.ReadReady(ctx, id)
	if e != nil || receipt.SHA256 != r.Announcement.SHA256 || receipt.Bytes != r.Announcement.Size || receipt.Rows != r.Announcement.RowCount {
		return zero, ErrUnconfirmed
	}
	r, e = s.AdvanceTransfer(ctx, r, "upload_attempted", r.BatchID)
	if e != nil {
		return zero, ErrUnconfirmed
	}
	status, e := c.Upload(ctx, token, r.BatchID, data)
	if e != nil || !matches(r, status) || status.State != "raw_received" || !status.RawVerified {
		return zero, ErrUnconfirmed
	}
	r, e = s.AdvanceTransfer(ctx, r, "raw_received", r.BatchID)
	if e != nil {
		return zero, ErrUnconfirmed
	}
	return r, nil
}

// Reconcile performs ONE explicit GET, then records positive matching evidence.
// Missing/uncertain results never reset intent, reuse a UUID, resend a body or
// complete the server transaction implicitly. A fully conserved local record is
// still reverified remotely; it never authorizes source deletion.
func Reconcile(ctx context.Context, s *spool.Store, id string, c *deviceclient.RawClient, token string) (spool.TransferRecord, error) {
	var zero spool.TransferRecord
	r, e := record(ctx, s, id, c)
	if e != nil || r.State == "prepared" {
		return zero, ErrUnconfirmed
	}
	var status rawprotocol.Status
	if r.State == "reserve_attempted" {
		status, e = c.InspectByRequest(ctx, token, r.RequestID)
	} else {
		status, e = c.Inspect(ctx, token, r.BatchID)
	}
	if e != nil || !matches(r, status) {
		return zero, ErrUnconfirmed
	}
	switch r.State {
	case "reserve_attempted":
		if status.State != "reserved" {
			return zero, ErrUnconfirmed
		}
		r, e = s.AdvanceTransfer(ctx, r, "reserved", status.BatchID)
	case "reserved":
		if status.State != "reserved" {
			return zero, ErrUnconfirmed
		}
	case "upload_attempted":
		if status.State != "raw_received" || !status.RawVerified {
			return zero, ErrUnconfirmed
		}
		r, e = s.AdvanceTransfer(ctx, r, "raw_received", r.BatchID)
	case "raw_received":
		if status.State != "raw_received" || !status.RawVerified {
			return zero, ErrUnconfirmed
		}
	default:
		return zero, ErrUnconfirmed
	}
	if e != nil {
		return zero, ErrUnconfirmed
	}
	return r, nil
}

// Complete explicitly requests metadata reconciliation ONLY after a matching
// sealed receipt was observed. It never PUTs bytes or promotes missing/orphans.
func Complete(ctx context.Context, s *spool.Store, id string, c *deviceclient.RawClient, token string) (spool.TransferRecord, error) {
	var zero spool.TransferRecord
	r, e := record(ctx, s, id, c)
	if e != nil || r.State != "upload_attempted" {
		return zero, ErrUnconfirmed
	}
	status, e := c.Inspect(ctx, token, r.BatchID)
	if e != nil || !matches(r, status) || !status.RawVerified || status.State != "uploading" && status.State != "raw_received" {
		return zero, ErrUnconfirmed
	}
	status, e = c.Complete(ctx, token, r.BatchID)
	if e != nil || !matches(r, status) || !status.RawVerified || status.State != "raw_received" {
		return zero, ErrUnconfirmed
	}
	r, e = s.AdvanceTransfer(ctx, r, "raw_received", r.BatchID)
	if e != nil {
		return zero, ErrUnconfirmed
	}
	return r, nil
}
