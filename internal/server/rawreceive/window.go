package rawreceive

import (
	"context"
	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/crmf/crmf/internal/server/deviceauth"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"time"
)

// Window is a separately authorized, server-pinned first-cycle window. It
// never comes from the upload and grants no replacement of an occupied day.
// The current mapper accepts one whole civil day, at most 1000 raw rows/4 MiB.
type Window struct {
	rawprotocol.Identity
	Day   string `json:"day"`
	Track string `json:"track"`
}

// CaptureAuthorization requires an explicit server window as well as current
// device/session, subscription, store and immutable source binding admission.
func (s *Service) CaptureAuthorization(ctx context.Context, token string) (a rawprotocol.CaptureAuthorization, resultErr error) {
	started := time.Now()
	if s.window == nil {
		// Preserve the legacy denial, but never allow an uncharged event flood.
		if s.charge(ctx, token) == nil {
			s.record(ctx, token, "capture_authorization", started, ErrDenied, "", uuid.Nil, uuid.Nil)
		}
		return a, ErrDenied
	}
	if e := s.charge(ctx, token); e != nil {
		return a, e
	}
	defer func() { s.record(ctx, token, "capture_authorization", started, resultErr, "", uuid.Nil, uuid.Nil) }()
	_, e := s.auth.WithSession(ctx, token, func(tx pgx.Tx, p deviceauth.Principal) error {
		w := s.window
		announcement := batchmeta.Announcement{Version: 1, Track: w.Track, WindowFrom: w.Day, WindowTo: w.Day, ConnectorVersion: s.connector, Size: 1}
		if e := s.policy(ctx, tx, p, announcement); e != nil {
			return e
		}
		a = rawprotocol.CaptureAuthorization{Identity: rawprotocol.Identity{DeviceID: p.DeviceID(), TenantID: p.TenantID(), StoreID: p.StoreID()}, Day: w.Day, Track: w.Track, Connector: s.connector}
		if tx.QueryRow(ctx, `SELECT source_store FROM core.device_enrollments WHERE id=$1 AND tenant_id=$2 AND store_id=$3 AND status='paired' AND source_store>0`, p.DeviceID(), p.TenantID(), p.StoreID()).Scan(&a.SourceStore) != nil {
			return ErrDenied
		}
		return nil
	})
	return a, e
}

func (s *Service) WithWindow(w Window) (*Service, error) {
	day, e := time.Parse("2006-01-02", w.Day)
	if s == nil || !w.Valid() || e != nil || day.Year() < 2000 || day.Year() > 2100 || (w.Track != "hot" && w.Track != "cold") {
		return nil, ErrInvalid
	}
	copy := *s
	copy.window = &w
	return &copy, nil
}
