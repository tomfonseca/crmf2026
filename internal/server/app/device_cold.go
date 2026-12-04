package app

import (
	"context"
	"encoding/json"
	"time"

	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/crmf/crmf/internal/server/db/control"
	tenantdb "github.com/crmf/crmf/internal/server/db/tenant"
	"github.com/crmf/crmf/internal/shared/agentcontrol"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// Cold coverage is analytical proof, never inferred from a received part. One
// tenant read serves the network, including empty covered days. Old devices
// without cold activity retain their existing unknown/telemetry behavior.
func (s *StoreCatalog) addColdEvidence(ctx context.Context, tenant uuid.UUID, stores []pgtype.UUID, now time.Time, result *syncEvidence) error {
	rows, e := s.pool.Query(ctx, `WITH ranked AS (
 SELECT g.device_id,g.store_id,g.state,g.created_at,p.batch_id,p.announcement,
 row_number() OVER(PARTITION BY g.device_id ORDER BY g.created_at DESC,p.part DESC) n
 FROM core.cold_generations g JOIN core.cold_parts p USING(device_id,day,generation)
 WHERE g.tenant_id=$1 AND g.created_at<=$2)
 SELECT device_id,store_id,state,created_at,batch_id,announcement FROM ranked WHERE n<=10`, tenant, now)
	if e != nil {
		return ErrStoreUnavailable
	}
	active := map[uuid.UUID]bool{}
	for rows.Next() {
		var device, store, batch uuid.UUID
		var state string
		var at time.Time
		var encoded []byte
		if e = rows.Scan(&device, &store, &state, &at, &batch, &encoded); e != nil {
			break
		}
		active[store] = true
		var a batchmeta.Announcement
		if e = json.Unmarshal(encoded, &a); e != nil {
			break
		}
		if len(a.WindowFrom) != 10 {
			rows.Close()
			return ErrStoreUnavailable
		}
		status := "inspection"
		switch state {
		case "applied":
			status = "applied"
		case "rejected":
			status = "rejected"
		}
		kind := "history"
		if a.WindowFrom[:7] == now.In(coldZone()).Format("2006-01") {
			kind = "initial"
		}
		result.batches[device] = append(result.batches[device], SyncBatch{ID: batch, ReceivedAt: at, Type: kind, WindowFrom: a.WindowFrom, WindowTo: a.WindowTo, Rows: a.RowCount, Status: status})
	}
	rows.Close()
	if e != nil || rows.Err() != nil {
		return ErrStoreUnavailable
	}
	if len(active) == 0 {
		return nil
	}
	if s.batchPools == nil || len(stores) == 0 {
		return ErrStoreUnavailable
	}
	plan, e := control.New(s.pool).TenantPlan(ctx, planUUID(tenant))
	if e != nil {
		return ErrStoreUnavailable
	}
	limits, e := calculateLimits(plan)
	if e != nil {
		return e
	}
	from, e := historyFrom(now, limits.HistoryMonths())
	if e != nil {
		return e
	}
	until := time.Date(now.In(coldZone()).Year(), now.In(coldZone()).Month(), 1, 0, 0, 0, 0, coldZone())
	start, e := time.ParseInLocation(time.DateOnly, from, coldZone())
	if e != nil {
		return e
	}
	for store := range active {
		result.history[store] = agentcontrol.SyncHistory{MonthsTarget: limits.HistoryMonths()}
	}
	e = s.batchPools.ReadStore(ctx, uuid.UUID(stores[0].Bytes), func(tx pgx.Tx) error {
		progress, e := tenantdb.New(tx).ColdHistoryProgress(ctx, tenantdb.ColdHistoryProgressParams{StoreIds: stores, PeriodFrom: pgtype.Timestamptz{Time: start, Valid: true}, PeriodTo: pgtype.Timestamptz{Time: until, Valid: true}})
		if e != nil {
			return e
		}
		for _, v := range progress {
			store := uuid.UUID(v.StoreID.Bytes)
			if active[store] {
				result.history[store] = agentcontrol.SyncHistory{MonthsTarget: limits.HistoryMonths(), MonthsDone: int(v.MonthsDone), Percent: int(v.Percent)}
			}
		}
		return nil
	})
	if e != nil {
		return ErrStoreUnavailable
	}
	return nil
}
func coldZone() *time.Location { zone, _ := time.LoadLocation("America/Sao_Paulo"); return zone }
