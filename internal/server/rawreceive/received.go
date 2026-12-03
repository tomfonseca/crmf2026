package rawreceive

import (
	"context"
	"time"

	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/crmf/crmf/internal/rawbatch"
	"github.com/crmf/crmf/internal/server/deviceauth"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ReadReceived is the central processor's bridge to an already conserved batch.
// All destination IDs/metadata come from the authenticated registry. It accepts
// neither a path nor tenant/store selectors and never retries an uncertain PUT.
func (s *Service) ReadReceived(ctx context.Context, token string, id uuid.UUID) (rawbatch.Reference, batchmeta.Announcement, []byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var ref rawbatch.Reference
	var announcement batchmeta.Announcement
	var data []byte
	if id == uuid.Nil {
		return ref, announcement, nil, ErrInvalid
	}
	_, e := s.auth.WithSession(ctx, token, func(tx pgx.Tx, p deviceauth.Principal) error {
		r, e := load(ctx, tx, p, id, false)
		if e != nil {
			return e
		}
		if r.status.State != "raw_received" {
			return ErrConflict
		}
		data, e = s.raw.ReadVerified(ctx, r.ref)
		if e != nil {
			return ErrUncertain
		}
		ref = r.ref
		announcement = r.status.Announcement
		return nil
	})
	if e != nil {
		return rawbatch.Reference{}, batchmeta.Announcement{}, nil, e
	}
	return ref, announcement, data, nil
}
