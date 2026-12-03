package app

import (
	"context"
	"github.com/crmf/crmf/internal/server/db/control"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"time"
)

type StoreFreshness struct {
	StoreID         uuid.UUID  `json:"store_id"`
	TenantID        uuid.UUID  `json:"tenant_id"`
	StoreCode       string     `json:"store_code"`
	StoreName       string     `json:"store_name"`
	IntervalSeconds int32      `json:"interval_seconds"`
	LastSentAt      *time.Time `json:"last_sent_at,omitempty"`
	LastEventAt     *time.Time `json:"last_event_at,omitempty"`
	LastErrorCode   string     `json:"last_error_code,omitempty"`
}
type StoreFreshnessPage struct {
	Items     []StoreFreshness `json:"items"`
	Truncated bool             `json:"truncated"`
}

func (s *StoreCatalog) StoreFreshness(ctx context.Context, tenant uuid.UUID) (StoreFreshnessPage, error) {
	if e := RequirePlatform(ctx, false); e != nil {
		return StoreFreshnessPage{}, e
	}
	rows, e := control.New(s.pool).ListHQStoreFreshness(ctx, pgtype.UUID{Bytes: tenant, Valid: tenant != uuid.Nil})
	if e != nil {
		return StoreFreshnessPage{}, ErrStoreUnavailable
	}
	page := StoreFreshnessPage{Items: []StoreFreshness{}, Truncated: len(rows) > 100}
	for _, r := range rows[:min(100, len(rows))] {
		item := StoreFreshness{StoreID: uuid.UUID(r.StoreID.Bytes), TenantID: uuid.UUID(r.TenantID.Bytes), StoreCode: r.StoreCode, StoreName: r.StoreName, IntervalSeconds: r.IntervalSeconds, LastErrorCode: r.LastErrorCode}
		if r.LastSentAt.Valid {
			at := r.LastSentAt.Time.UTC()
			item.LastSentAt = &at
		}
		if r.LastEventAt.Valid {
			at := r.LastEventAt.Time.UTC()
			item.LastEventAt = &at
		}
		page.Items = append(page.Items, item)
	}
	return page, nil
}
