package app

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/crmf/crmf/internal/server/db/control"
	tenantdb "github.com/crmf/crmf/internal/server/db/tenant"
	"github.com/crmf/crmf/internal/shared/agentcontrol"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type SyncStore struct {
	ID   uuid.UUID `json:"id"`
	Code string    `json:"code"`
	Name string    `json:"name"`
}
type SyncDevice struct {
	ID            *uuid.UUID `json:"id,omitempty"`
	Name          string     `json:"name,omitempty"`
	Status        string     `json:"status"`
	AgentVersion  *string    `json:"agent_version,omitempty"`
	OS            *string    `json:"os,omitempty"`
	LastContactAt *time.Time `json:"last_contact_at,omitempty"`
}
type DeviceOverviewRow struct {
	Store            SyncStore  `json:"store"`
	SourceStore      *int32     `json:"source_store,omitempty"`
	Device           SyncDevice `json:"device"`
	RevokedCount     int64      `json:"revoked_count"`
	SyncState        string     `json:"sync_state"`
	DataAgeSeconds   *int64     `json:"data_age_seconds,omitempty"`
	IntervalSeconds  *int       `json:"interval_seconds,omitempty"`
	Realtime         *bool      `json:"realtime,omitempty"`
	HistoryPercent   *int       `json:"history_percent,omitempty"`
	InspectionCount  int        `json:"inspection_count"`
	PairingExpiresAt *time.Time `json:"pairing_expires_at,omitempty"`
}
type DeviceOverview struct {
	Items      []DeviceOverviewRow `json:"items"`
	Counters   map[string]int      `json:"counters"`
	NextCursor string              `json:"next_cursor,omitempty"`
}
type DeviceOverviewFilter struct {
	TenantID              uuid.UUID
	Query, Status, Cursor string
}
type SyncBatch struct {
	ID         uuid.UUID `json:"id"`
	ReceivedAt time.Time `json:"received_at"`
	Type       string    `json:"type,omitempty"`
	WindowFrom string    `json:"window_from"`
	WindowTo   string    `json:"window_to"`
	Rows       int64     `json:"rows"`
	Status     string    `json:"status"`
}
type DeviceSyncDetail struct {
	*agentcontrol.SyncTelemetry
	HistoryDays      []DeviceHistoryDay `json:"history_days"`
	HistoryOldestDay *string            `json:"history_oldest_day,omitempty"`
	HistoryLastError *HistoryLastError  `json:"history_last_error,omitempty"`
	SyncState        string             `json:"sync_state"`
	DataAgeSeconds   *int64             `json:"data_age_seconds,omitempty"`
	PlanName         *string            `json:"plan_name,omitempty"`
	Realtime         *bool              `json:"realtime,omitempty"`
	InspectionCount  int                `json:"inspection_count"`
	Batches          []SyncBatch        `json:"batches"`
	RevokedAt        *time.Time         `json:"revoked_at,omitempty"`
}

// SyncState is the sole priority rule for overview and detail. Unknown age is
// never late; legacy devices have no history and can never imply initial.
func SyncState(status string, now time.Time, contact *time.Time, interval int, age *int64, inspection int, history *int) string {
	if status == "none" {
		return "none"
	}
	if status == "pending" {
		return "pending"
	}
	if contact == nil || now.Sub(*contact).Seconds() > float64(max(300, 3*int64(interval))) {
		return "no_contact"
	}
	if inspection > 0 {
		return "inspection"
	}
	if age != nil && *age > max(60, 2*int64(interval)) {
		return "late"
	}
	if history != nil && *history < 100 {
		return "initial"
	}
	return "ok"
}
func syncAge(now time.Time, sync *agentcontrol.SyncTelemetry, applied *time.Time) *int64 {
	if sync != nil && sync.DataThrough != "" {
		if t, e := time.Parse(time.RFC3339, sync.DataThrough); e == nil {
			applied = &t
		}
	}
	if applied == nil {
		return nil
	}
	n := max(int64(0), int64(now.Sub(*applied).Seconds()))
	return &n
}
func syncTelemetry(data []byte) *agentcontrol.SyncTelemetry {
	var t agentcontrol.Telemetry
	_ = json.Unmarshal(data, &t)
	return t.Sync
}
func stamp(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	v := t.Time.UTC()
	return &v
}
func syncPriority(s string) int {
	return slices.Index([]string{"no_contact", "inspection", "late", "initial", "pending", "none", "ok"}, s)
}
func attention(s string) bool {
	return s == "no_contact" || s == "inspection" || s == "late" || s == "initial"
}

type syncEvidence struct {
	batches    map[uuid.UUID][]SyncBatch
	inspection map[uuid.UUID]int
	applied    map[uuid.UUID]*time.Time
	history    map[uuid.UUID]agentcontrol.SyncHistory
}

// One restricted tenant ledger read for the whole network, not one per store.
// A missing processing reader cannot turn raw receipt into proven application.
func (s *StoreCatalog) syncEvidence(ctx context.Context, tenant uuid.UUID, stores []pgtype.UUID, now time.Time) (syncEvidence, error) {
	result := syncEvidence{batches: map[uuid.UUID][]SyncBatch{}, inspection: map[uuid.UUID]int{}, applied: map[uuid.UUID]*time.Time{}, history: map[uuid.UUID]agentcontrol.SyncHistory{}}
	raw, e := control.New(s.pool).HQSyncReceptions(ctx, control.HQSyncReceptionsParams{TenantID: planUUID(tenant), AsOf: pgtype.Timestamptz{Time: now, Valid: true}})
	if e != nil {
		return result, ErrStoreUnavailable
	}
	ledger := map[uuid.UUID]time.Time{}
	if len(raw) > 0 && len(stores) > 0 {
		if s.batchPools == nil {
			return result, ErrStoreUnavailable
		}
		e = s.batchPools.ReadStore(ctx, uuid.UUID(stores[0].Bytes), func(tx pgx.Tx) error {
			rows, e := tenantdb.New(tx).HQSyncLedger(ctx, tenantdb.HQSyncLedgerParams{StoreIds: stores, AsOf: pgtype.Timestamptz{Time: now, Valid: true}})
			if e != nil {
				return e
			}
			for _, r := range rows {
				ledger[uuid.UUID(r.BatchID.Bytes)] = r.ProcessedAt.Time
			}
			return nil
		})
		if e != nil {
			return result, ErrStoreUnavailable
		}
	}
	for _, r := range raw {
		if r.State != "raw_received" && r.Outcome != "refused" && r.Outcome != "error" {
			continue
		}
		d := uuid.UUID(r.DeviceID.Bytes)
		id := uuid.UUID(r.ID.Bytes)
		var a batchmeta.Announcement
		if json.Unmarshal(r.Announcement, &a) != nil {
			return result, ErrStoreUnavailable
		}
		b := SyncBatch{ID: id, ReceivedAt: r.CreatedAt.Time.UTC(), WindowFrom: a.WindowFrom, WindowTo: a.WindowTo, Rows: a.RowCount, Status: "inspection"}
		// v1 has no semantic purpose; do not invent initial/history/repair from track.
		if a.Mode == "delta" || a.Mode == "repair" || a.Mode == "initial" || a.Mode == "history" {
			b.Type = a.Mode
		}
		if at, ok := ledger[id]; ok {
			b.Status = "applied"
			if result.applied[d] == nil || at.After(*result.applied[d]) {
				v := at.UTC()
				result.applied[d] = &v
			}
		} else if r.State != "raw_received" && r.Outcome == "refused" {
			b.Status = "rejected"
		}
		if b.Status == "inspection" {
			result.inspection[d]++
		}
		if len(result.batches[d]) < 10 {
			result.batches[d] = append(result.batches[d], b)
		}
	}
	if e = s.addColdEvidence(ctx, tenant, stores, now, &result); e != nil {
		return result, e
	}
	for device, batches := range result.batches {
		sort.Slice(batches, func(i, j int) bool { return batches[i].ReceivedAt.After(batches[j].ReceivedAt) })
		if len(batches) > 10 {
			batches = batches[:10]
		}
		result.batches[device] = batches
	}
	return result, nil
}
func (s *StoreCatalog) syncPlan(ctx context.Context, tenant uuid.UUID) (*int, *bool, *string, error) {
	q := control.New(s.pool)
	r, e := q.TenantPlan(ctx, planUUID(tenant))
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, nil, nil, nil
	}
	if e != nil {
		return nil, nil, nil, ErrStoreUnavailable
	}
	l, e := calculateLimits(r)
	if e != nil {
		return nil, nil, nil, e
	}
	n := l.SyncIntervalSeconds()
	rt := l.RequireModule("realtime") == nil
	name, e := q.HQSyncPlanName(ctx, planUUID(tenant))
	if e != nil {
		return nil, nil, nil, ErrStoreUnavailable
	}
	return &n, &rt, &name, nil
}
func (s *StoreCatalog) DeviceOverview(ctx context.Context, f DeviceOverviewFilter) (DeviceOverview, error) {
	out := DeviceOverview{Items: []DeviceOverviewRow{}, Counters: map[string]int{"ok": 0, "late": 0, "no_contact": 0, "pending": 0, "inspection": 0, "all": 0, "attention": 0, "revoked": 0}}
	if e := RequirePlatform(ctx, false); e != nil {
		return out, e
	}
	if f.Status == "" {
		f.Status = "all"
	}
	if f.TenantID == uuid.Nil || len(f.Query) > 200 || !slices.Contains([]string{"all", "attention", "pending", "revoked"}, f.Status) {
		return out, ErrStoreInvalid
	}
	now := time.Now().UTC()
	q := control.New(s.pool)
	var exists bool
	if s.pool.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM core.tenants WHERE id=$1)", f.TenantID).Scan(&exists) != nil {
		return out, ErrStoreUnavailable
	}
	if !exists {
		return out, ErrStoreNotFound
	}
	rows, e := q.HQDeviceOverview(ctx, planUUID(f.TenantID))
	if e != nil {
		return out, ErrStoreUnavailable
	}
	interval, rt, _, e := s.syncPlan(ctx, f.TenantID)
	if e != nil {
		return out, e
	}
	ids := make([]pgtype.UUID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.StoreID)
	}
	evidence, e := s.syncEvidence(ctx, f.TenantID, ids, now)
	if e != nil {
		return out, e
	}
	all := []DeviceOverviewRow{}
	for _, r := range rows {
		d := uuid.UUID(r.DeviceID.Bytes)
		v := DeviceOverviewRow{Store: SyncStore{uuid.UUID(r.StoreID.Bytes), r.Code, r.Name}, Device: SyncDevice{Status: r.DeviceStatus, Name: r.DeviceName, LastContactAt: stamp(r.LastHeartbeatAt)}, RevokedCount: r.RevokedCount, IntervalSeconds: interval, Realtime: rt, InspectionCount: evidence.inspection[d]}
		if r.DeviceID.Valid {
			v.Device.ID = &d
		}
		if r.SourceStore.Valid {
			v.SourceStore = &r.SourceStore.Int32
		}
		if r.AgentVersion.Valid {
			v.Device.AgentVersion = &r.AgentVersion.String
		}
		var t agentcontrol.Telemetry
		_ = json.Unmarshal(r.Telemetry, &t)
		v.Device.OS = t.WindowsVersion
		if t.Inventory != nil && t.Inventory.OS != nil {
			os := t.Inventory.OS.Name
			v.Device.OS = &os
		}
		if r.DeviceStatus == "pending" {
			v.PairingExpiresAt = stamp(r.PairingExpiresAt)
		}
		if t.Sync != nil && t.Sync.History != nil {
			v.HistoryPercent = &t.Sync.History.Percent
		}
		if h, ok := evidence.history[v.Store.ID]; ok && v.Device.Status == "active" {
			percent := h.Percent
			v.HistoryPercent = &percent
		}
		v.DataAgeSeconds = syncAge(now, t.Sync, evidence.applied[d])
		n := 0
		if interval != nil {
			n = *interval
		}
		v.SyncState = SyncState(v.Device.Status, now, v.Device.LastContactAt, n, v.DataAgeSeconds, v.InspectionCount, v.HistoryPercent)
		out.Counters["all"]++
		if _, ok := out.Counters[v.SyncState]; ok && v.SyncState != "pending" {
			out.Counters[v.SyncState]++
		}
		if v.Device.Status == "pending" {
			out.Counters["pending"]++
		}
		if attention(v.SyncState) {
			out.Counters["attention"]++
		}
		if v.RevokedCount > 0 {
			out.Counters["revoked"]++
		}
		matches := f.Status == "all" || f.Status == "attention" && attention(v.SyncState) || f.Status == "pending" && v.Device.Status == "pending" || f.Status == "revoked" && v.RevokedCount > 0
		search := r.Code + " " + r.Name + " " + r.DeviceName
		if v.SourceStore != nil {
			search += fmt.Sprint(" ", *v.SourceStore)
		}
		if matches && strings.Contains(strings.ToLower(search), strings.ToLower(f.Query)) {
			all = append(all, v)
		}
	}
	sort.Slice(all, func(i, j int) bool {
		a, b := all[i], all[j]
		if a.SyncState != b.SyncState {
			return syncPriority(a.SyncState) < syncPriority(b.SyncState)
		}
		if a.Store.Name != b.Store.Name {
			return a.Store.Name < b.Store.Name
		}
		return a.Store.ID.String() < b.Store.ID.String()
	})
	// Cursor binds selectors and the final ordering key, not an unstable offset.
	key := func(v DeviceOverviewRow) string {
		return fmt.Sprintf("%d\x00%s\x00%s", syncPriority(v.SyncState), v.Store.Name, v.Store.ID)
	}
	prefix := fmt.Sprintf("%x:", sha256.Sum256([]byte(f.TenantID.String()+"\x00"+f.Query+"\x00"+f.Status)))
	after := ""
	if f.Cursor != "" {
		b, e := base64.RawURLEncoding.DecodeString(f.Cursor)
		if e != nil || !strings.HasPrefix(string(b), prefix) || len(b) > 1024 {
			return out, ErrStoreInvalid
		}
		after = strings.TrimPrefix(string(b), prefix)
	}
	for _, v := range all {
		if after != "" && key(v) <= after {
			continue
		}
		if len(out.Items) == 50 {
			out.NextCursor = base64.RawURLEncoding.EncodeToString([]byte(prefix + key(out.Items[49])))
			break
		}
		out.Items = append(out.Items, v)
	}
	return out, nil
}
func (s *StoreCatalog) DeviceSync(ctx context.Context, store, device uuid.UUID) (DeviceSyncDetail, error) {
	out := DeviceSyncDetail{Batches: []SyncBatch{}}
	if e := RequirePlatform(ctx, false); e != nil {
		return out, e
	}
	if store == uuid.Nil || device == uuid.Nil {
		return out, ErrStoreInvalid
	}
	r, e := control.New(s.pool).HQDeviceSync(ctx, control.HQDeviceSyncParams{StoreID: planUUID(store), ID: planUUID(device)})
	if errors.Is(e, pgx.ErrNoRows) {
		return out, ErrStoreNotFound
	}
	if e != nil {
		return out, ErrStoreUnavailable
	}
	now := time.Now().UTC()
	out.RevokedAt = stamp(r.RevokedAt)
	if out.RevokedAt != nil {
		now = *out.RevokedAt
	}
	interval, rt, name, e := s.syncPlan(ctx, uuid.UUID(r.TenantID.Bytes))
	if e != nil {
		return out, e
	}
	out.Realtime = rt
	out.PlanName = name
	ev, e := s.syncEvidence(ctx, uuid.UUID(r.TenantID.Bytes), []pgtype.UUID{planUUID(store)}, now)
	if e != nil {
		return out, e
	}
	out.SyncTelemetry = syncTelemetry(r.Telemetry)
	if h, ok := ev.history[store]; ok && out.SyncTelemetry != nil && out.RevokedAt == nil {
		out.History = &h
	}
	out.InspectionCount = ev.inspection[device]
	if b := ev.batches[device]; b != nil {
		out.Batches = b
	}
	out.DataAgeSeconds = syncAge(now, out.SyncTelemetry, ev.applied[device])
	var h *int
	if out.SyncTelemetry != nil && out.History != nil {
		h = &out.History.Percent
	}
	n := 0
	if interval != nil {
		n = *interval
	}
	// A revoked detail is evaluated at revocation, against its frozen observation.
	status := "active"
	if r.Status == "pending" {
		status = "pending"
	}
	out.SyncState = SyncState(status, now, stamp(r.LastHeartbeatAt), n, out.DataAgeSeconds, out.InspectionCount, h)
	if e := s.deviceHistoryDays(ctx, store, device, now, &out); e != nil {
		return out, e
	}
	return out, nil
}
