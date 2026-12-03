package app

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// BatchAttempt carries operational metadata only, never payloads or secrets.
type BatchAttempt struct {
	Step       string    `json:"step"`
	Outcome    string    `json:"outcome"`
	Code       string    `json:"code"`
	OccurredAt time.Time `json:"occurred_at"`
	DurationMS int32     `json:"duration_ms"`
}

// SalesBatch is the operational view of a raw reception for the QG monitor.
// Attempts are the 20 newest reception events, newest first. Durable receipt
// and tenant processing take precedence over errors from subsequent retries.
type SalesBatch struct {
	Attempts         []BatchAttempt `json:"attempts"`
	LastErrorCode    string         `json:"last_error_code,omitempty"`
	ID               uuid.UUID      `json:"id"`
	TenantID         uuid.UUID      `json:"tenant_id"`
	NetworkName      string         `json:"network_name"`
	StoreID          uuid.UUID      `json:"store_id"`
	StoreCode        string         `json:"store_code"`
	StoreName        string         `json:"store_name"`
	DeviceID         uuid.UUID      `json:"device_id"`
	DeviceName       string         `json:"device_name"`
	State            string         `json:"state"`
	ReceivedAt       time.Time      `json:"received_at"`
	ProcessedAt      *time.Time     `json:"processed_at,omitempty"`
	WindowFrom       string         `json:"window_from"`
	WindowTo         string         `json:"window_to"`
	SizeBytes        int64          `json:"size_bytes"`
	RowCount         int64          `json:"row_count"`
	ConnectorVersion string         `json:"connector_version"`
	SHA256           string         `json:"sha256"`
}

type SalesBatchFilter struct {
	TenantID, StoreID uuid.UUID
	From, To          time.Time
}

type SalesBatchPage struct {
	Items     []SalesBatch `json:"items"`
	Truncated bool         `json:"truncated"`
}

var ErrSalesBatchNotFound = errors.New("sales batch not found")

const salesBatchLimit = 500
const salesBatchMaxRange = 31 * 24 * time.Hour

const salesBatchSelect = `SELECT r.id,r.tenant_id,COALESCE(NULLIF(np.data->>'display_name',''),t.legal_name)::text,
 r.store_id,s.code,s.name,r.device_id,COALESCE(e.name,'Dispositivo')::text,r.state,r.created_at,
 COALESCE(r.announcement->>'window_from',''),COALESCE(r.announcement->>'window_to',''),r.size_bytes,
 COALESCE((r.announcement->>'row_count')::bigint,0),COALESCE(r.announcement->>'connector_version',''),r.sha256,
 COALESCE((SELECT jsonb_agg(a.event ORDER BY a.occurred_at DESC,a.id DESC) FROM (
 SELECT ev.id,ev.occurred_at,jsonb_build_object('step',ev.step,'outcome',ev.outcome,'code',ev.code,
 'occurred_at',ev.occurred_at,'duration_ms',ev.duration_ms) AS event
 FROM core.raw_reception_events ev
 WHERE ev.tenant_id=r.tenant_id AND ev.store_id=r.store_id AND ev.device_id=r.device_id
 AND (ev.reception_id=r.id OR ev.request_id=r.request_id)
 ORDER BY ev.occurred_at DESC,ev.id DESC LIMIT 20) a),'[]'::jsonb)
 FROM core.raw_receptions r JOIN core.stores s ON s.id=r.store_id AND s.tenant_id=r.tenant_id
 JOIN core.tenants t ON t.id=r.tenant_id LEFT JOIN core.network_profiles np ON np.tenant_id=t.id
 LEFT JOIN core.device_enrollments e ON e.id=r.device_id `

func scanSalesBatch(row pgx.Row) (SalesBatch, error) {
	var b SalesBatch
	var attempts []byte
	e := row.Scan(&b.ID, &b.TenantID, &b.NetworkName, &b.StoreID, &b.StoreCode, &b.StoreName, &b.DeviceID, &b.DeviceName, &b.State, &b.ReceivedAt,
		&b.WindowFrom, &b.WindowTo, &b.SizeBytes, &b.RowCount, &b.ConnectorVersion, &b.SHA256, &attempts)
	if e != nil {
		return b, e
	}
	if e = json.Unmarshal(attempts, &b.Attempts); e != nil {
		return b, e
	}
	b.State, b.LastErrorCode = batchState(b.State, b.ReceivedAt, b.Attempts, time.Now())
	b.ReceivedAt = b.ReceivedAt.UTC()
	return b, e
}

// batchState never downgrades durable raw receipt, even on a later failed retry.
func batchState(raw string, created time.Time, attempts []BatchAttempt, now time.Time) (string, string) {
	last, code := created, ""
	if len(attempts) > 0 {
		last = attempts[0].OccurredAt
		if attempts[0].Outcome != "ok" {
			code = attempts[0].Code
		}
	}
	if raw == "raw_received" {
		return "received", code
	}
	if code != "" {
		return "failed", code
	}
	if now.Sub(last) > 15*time.Minute {
		return "stalled", code
	}
	return "receiving", code
}

// SalesBatches lists the newest receptions in [From, To) for the QG monitor.
func (s *StoreCatalog) SalesBatches(ctx context.Context, f SalesBatchFilter) (SalesBatchPage, error) {
	if e := RequirePlatform(ctx, false); e != nil {
		return SalesBatchPage{}, e
	}
	if f.From.IsZero() || f.To.IsZero() || !f.From.Before(f.To) || f.To.Sub(f.From) > salesBatchMaxRange {
		return SalesBatchPage{}, ErrStoreInvalid
	}
	var tenant, store any
	if f.TenantID != uuid.Nil {
		tenant = f.TenantID
	}
	if f.StoreID != uuid.Nil {
		store = f.StoreID
	}
	rows, e := s.pool.Query(ctx, salesBatchSelect+`WHERE r.created_at>=$1 AND r.created_at<$2
 AND ($3::uuid IS NULL OR r.tenant_id=$3) AND ($4::uuid IS NULL OR r.store_id=$4)
 ORDER BY r.created_at DESC,r.id DESC LIMIT $5`, f.From, f.To, tenant, store, salesBatchLimit+1)
	if e != nil {
		return SalesBatchPage{}, ErrStoreUnavailable
	}
	items := []SalesBatch{}
	for rows.Next() {
		b, e := scanSalesBatch(rows)
		if e != nil {
			rows.Close()
			return SalesBatchPage{}, ErrStoreUnavailable
		}
		items = append(items, b)
	}
	if rows.Err() != nil {
		return SalesBatchPage{}, ErrStoreUnavailable
	}
	page := SalesBatchPage{Items: items[:min(salesBatchLimit, len(items))], Truncated: len(items) > salesBatchLimit}
	s.markProcessed(ctx, page.Items)
	return page, nil
}

// SalesBatch returns one reception with its processing state.
func (s *StoreCatalog) SalesBatch(ctx context.Context, id uuid.UUID) (SalesBatch, error) {
	if e := RequirePlatform(ctx, false); e != nil {
		return SalesBatch{}, e
	}
	if id == uuid.Nil {
		return SalesBatch{}, ErrSalesBatchNotFound
	}
	b, e := scanSalesBatch(s.pool.QueryRow(ctx, salesBatchSelect+`WHERE r.id=$1`, id))
	if errors.Is(e, pgx.ErrNoRows) {
		return SalesBatch{}, ErrSalesBatchNotFound
	}
	if e != nil {
		return SalesBatch{}, ErrStoreUnavailable
	}
	items := []SalesBatch{b}
	s.markProcessed(ctx, items)
	return items[0], nil
}

// markProcessed consults each store's tenant ledger once. Without tenant read
// pools (or on a read error) received batches simply stay "received".
func (s *StoreCatalog) markProcessed(ctx context.Context, items []SalesBatch) {
	if s.batchPools == nil {
		return
	}
	byStore := map[uuid.UUID][]string{}
	for _, b := range items {
		if b.State == "received" {
			byStore[b.StoreID] = append(byStore[b.StoreID], b.ID.String())
		}
	}
	processed := map[uuid.UUID]time.Time{}
	for store, ids := range byStore {
		_ = s.batchPools.ReadStore(ctx, store, func(tx pgx.Tx) error {
			rows, e := tx.Query(ctx, `SELECT batch_id,processed_at FROM ingested_sales_batches WHERE store_id=$1 AND batch_id=ANY($2::uuid[])`, store, ids)
			if e != nil {
				return e
			}
			defer rows.Close()
			for rows.Next() {
				var id uuid.UUID
				var at time.Time
				if rows.Scan(&id, &at) == nil {
					processed[id] = at.UTC()
				}
			}
			return rows.Err()
		})
	}
	for i := range items {
		if at, ok := processed[items[i].ID]; ok {
			items[i].State = "processed"
			items[i].ProcessedAt = &at
		}
	}
}
