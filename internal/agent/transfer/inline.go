package transfer

import (
	"context"
	"errors"
	"math/rand/v2"
	"time"

	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/crmf/crmf/internal/shared/deviceclient"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
)

func PrepareInline(ctx context.Context, s *spool.Store, id string, c *deviceclient.RawClient, a batchmeta.Announcement, maxAttempts int) (spool.InlineRecord, error) {
	if s == nil || c == nil {
		return spool.InlineRecord{}, ErrUnconfirmed
	}
	return s.PrepareInline(ctx, id, target(c), a, maxAttempts)
}
func inlineBackoff(attempts int) time.Duration {
	ceiling := time.Second
	for i := 1; i < attempts && ceiling < 30*time.Second; i++ {
		ceiling *= 2
	}
	if ceiling > 30*time.Second {
		ceiling = 30 * time.Second
	}
	return ceiling/2 + time.Duration(rand.Int64N(int64(ceiling/2)+1))
}
func waitInline(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// SendInline alone permits retries: E08 binds a durable UUID to the exact v2
// announcement and sealed bytes. A lost response cannot justify a new UUID,
// recapture, legacy Send, or a replay when local identity/hash is unprovable.
// The durable budget includes attempts lost to process termination.
func SendInline(ctx context.Context, s *spool.Store, id string, c *deviceclient.RawClient, token string) (spool.InlineRecord, error) {
	return sendInline(ctx, s, id, c, token, waitInline)
}
func sendInline(ctx context.Context, s *spool.Store, id string, c *deviceclient.RawClient, token string, wait func(context.Context, time.Duration) error) (spool.InlineRecord, error) {
	var zero spool.InlineRecord
	if s == nil || c == nil {
		return zero, ErrUnconfirmed
	}
	records, e := s.InlineTransfers(ctx)
	if e != nil {
		return zero, ErrUnconfirmed
	}
	var r spool.InlineRecord
	for _, candidate := range records {
		if candidate.LocalID == id && candidate.Target == target(c) {
			r = candidate
		}
	}
	if r.LocalID == "" {
		return zero, ErrUnconfirmed
	}
	if r.InlineState == "processed" {
		return r, nil
	}
	if r.InlineState != "pending" {
		return r, ErrUnconfirmed
	}
	for r.Attempts < r.MaxAttempts {
		if r.Attempts > 0 {
			if e = wait(ctx, inlineBackoff(r.Attempts)); e != nil {
				return r, e
			}
		}
		receipt, data, e := s.ReadReady(ctx, id)
		if e != nil || receipt.SHA256 != r.Announcement.SHA256 || receipt.Bytes != r.Announcement.Size || receipt.Rows != r.Announcement.RowCount {
			return r, ErrUnconfirmed
		}
		r, e = s.UpdateInline(ctx, r, "pending", rawprotocol.Processing{})
		if e != nil {
			return zero, ErrUnconfirmed
		}
		p, e := c.Inline(ctx, token, r.RequestID, r.Announcement, data)
		if e == nil {
			return s.UpdateInline(ctx, r, "processed", p)
		}
		if ctx.Err() != nil {
			return r, ctx.Err()
		}
		if !errors.Is(e, deviceclient.ErrInlineRetryable) {
			updated, saveErr := s.UpdateInline(ctx, r, "inspection", rawprotocol.Processing{})
			if saveErr != nil {
				return r, ErrUnconfirmed
			}
			return updated, e
		}
	}
	r, e = s.UpdateInline(ctx, r, "inspection", rawprotocol.Processing{})
	if e != nil {
		return zero, ErrUnconfirmed
	}
	return r, ErrUnconfirmed
}
