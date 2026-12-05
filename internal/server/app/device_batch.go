package app

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/crmf/crmf/internal/server/db/control"
	"github.com/crmf/crmf/internal/shared/rawsales"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type DeviceBatchEvent struct {
	At      time.Time `json:"at"`
	Stage   string    `json:"stage"`
	Outcome string    `json:"outcome"`
	Reason  string    `json:"reason"`
	MS      int32     `json:"ms"`
	Scope   string    `json:"scope"`
}
type DeviceBatchDetail struct {
	ID              uuid.UUID                 `json:"id"`
	Type            string                    `json:"type,omitempty"`
	Day             string                    `json:"day,omitempty"`
	WindowFrom      string                    `json:"window_from"`
	WindowTo        string                    `json:"window_to"`
	Generation      string                    `json:"generation,omitempty"`
	Part            int                       `json:"part,omitempty"`
	Parts           int                       `json:"parts,omitempty"`
	Rows            int64                     `json:"rows"`
	CreatedAt       time.Time                 `json:"created_at"`
	ReceivedAt      *time.Time                `json:"received_at,omitempty"`
	AppliedAt       *time.Time                `json:"applied_at,omitempty"`
	Status          string                    `json:"status"`
	Reason          string                    `json:"reason,omitempty"`
	Events          []DeviceBatchEvent        `json:"events"`
	EventsTruncated bool                      `json:"events_truncated"`
	Validation      *rawsales.ValidationIssue `json:"validation,omitempty"`
}

func (s *StoreCatalog) DeviceBatch(ctx context.Context, store, device, batch uuid.UUID) (DeviceBatchDetail, error) {
	out := DeviceBatchDetail{Events: []DeviceBatchEvent{}}
	if e := RequirePlatform(ctx, false); e != nil {
		return out, e
	}
	if store == uuid.Nil || device == uuid.Nil || batch == uuid.Nil {
		return out, ErrStoreInvalid
	}
	q := control.New(s.pool)
	r, e := q.HQDeviceBatch(ctx, control.HQDeviceBatchParams{StoreID: planUUID(store), DeviceID: planUUID(device), BatchID: planUUID(batch)})
	if errors.Is(e, pgx.ErrNoRows) {
		return out, ErrStoreNotFound
	}
	if e != nil {
		return out, ErrStoreUnavailable
	}
	var a batchmeta.Announcement
	if json.Unmarshal(r.Announcement, &a) != nil {
		return out, ErrStoreUnavailable
	}
	out.ID = batch
	out.CreatedAt = r.CreatedAt.Time.UTC()
	out.ReceivedAt = stamp(r.ReceivedAt)
	out.AppliedAt = stamp(r.AppliedAt)
	out.WindowFrom = a.WindowFrom
	out.WindowTo = a.WindowTo
	out.Rows = a.RowCount
	out.Status = r.State
	out.Reason = r.Reason
	if a.WindowFrom == a.WindowTo {
		out.Day = a.WindowFrom
	}
	if a.Version == 3 {
		if _, e := time.Parse(time.DateOnly, a.WindowFrom); e != nil {
			return out, ErrStoreUnavailable
		}
		var diagnostic []byte
		if e := s.pool.QueryRow(ctx, `SELECT validation FROM core.cold_generations WHERE store_id=$1 AND device_id=$2 AND day=$3::date AND generation=$4`, store, device, a.WindowFrom, a.Generation).Scan(&diagnostic); e != nil {
			return out, ErrStoreUnavailable
		}
		if len(diagnostic) > 0 && json.Unmarshal(diagnostic, &out.Validation) != nil {
			return out, ErrStoreUnavailable
		}
		out.Generation = a.Generation
		out.Part = a.Part
		out.Parts = a.Parts
		out.Type = "history"
		if a.WindowFrom[:7] == out.CreatedAt.In(coldZone()).Format("2006-01") {
			out.Type = "initial"
		}
	} else {
		switch a.Mode {
		case "delta", "repair", "initial", "history":
			out.Type = a.Mode
		}
		if s.batchPools == nil {
			return out, ErrStoreUnavailable
		}
		e = s.batchPools.ReadStore(ctx, store, func(tx pgx.Tx) error {
			var at time.Time
			e := tx.QueryRow(ctx, "SELECT processed_at FROM ingested_sales_batches WHERE store_id=$1 AND batch_id=$2", store, batch).Scan(&at)
			if errors.Is(e, pgx.ErrNoRows) {
				return nil
			}
			if e != nil {
				return e
			}
			at = at.UTC()
			out.AppliedAt = &at
			out.Status = "applied"
			return nil
		})
		if e != nil {
			return out, ErrStoreUnavailable
		}
	}
	events, e := q.HQDeviceBatchEvents(ctx, control.HQDeviceBatchEventsParams{StoreID: pgtype.UUID{Bytes: store, Valid: true}, DeviceID: planUUID(device), BatchID: planUUID(batch)})
	if e != nil {
		return out, ErrStoreUnavailable
	}
	if len(events) > 200 {
		out.EventsTruncated = true
		events = events[:200]
	}
	// Select the newest window, then present it oldest first, with stable ID ties.
	for _, ev := range events {
		out.Events = append(out.Events, DeviceBatchEvent{At: ev.At.Time.UTC(), Stage: ev.Step, Outcome: ev.Outcome, Reason: ev.Code, MS: ev.DurationMs, Scope: ev.Scope})
	}
	slices.Reverse(out.Events)
	if a.Version != 3 && out.AppliedAt == nil {
		for _, ev := range out.Events {
			if ev.Outcome == "refused" || ev.Outcome == "error" {
				out.Reason = ev.Reason
			}
			if ev.Outcome == "refused" {
				out.Status = "rejected"
			}
		}
	}
	return out, nil
}
