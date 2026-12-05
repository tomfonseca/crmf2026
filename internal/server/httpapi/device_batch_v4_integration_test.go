//go:build integration

package httpapi

import (
	"crypto/sha256"
	"encoding/json"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/server/app"
	"github.com/crmf/crmf/internal/server/db/control"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func checkDeviceBatchV4(t *testing.T, f *httpFixture, store, device, hot uuid.UUID) {
	t.Helper()
	ctx := t.Context()
	copyFixture := *f
	copyFixture.store = store
	t.Cleanup(func() { cleanDeviceSourceBindings(t, &copyFixture) })
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, e := f.admin.Exec(ctx, sql, args...); e != nil {
			t.Fatal(e)
		}
	}
	exec(`UPDATE core.device_observations SET schema_version=4,telemetry='{"sync":{"interval_seconds":30,"mode":"delta","cycles":"appafr"}}' WHERE device_id=$1`, device)
	// F4: replacing the binding does not change the custody of existing batches.
	for _, id := range []uuid.UUID{device, uuid.New()} {
		pairing := uuid.New()
		hash := sha256.Sum256([]byte(pairing.String()))
		exec(`INSERT INTO core.pairing_codes(id,code_hash,store_id,store_version,expires_at)SELECT $1,$2,id,version,statement_timestamp()+interval '1 hour' FROM core.stores WHERE id=$3`, pairing, hash[:], store)
		exec(`INSERT INTO core.device_enrollments(id,store_id,tenant_id,name,pairing_id,created_by,status,source_store)VALUES($1,$2,$3,'Recreated source binding',$4,$5,'paired',4)`, id, store, f.tenant, pairing, f.user)
	}
	ids := []uuid.UUID{hot}
	now := time.Now().In(time.FixedZone("BRT", -3*3600))
	for _, tc := range []struct {
		name, state, reason string
		offset              int
	}{{"history", "applied", "", -60}, {"initial", "applied", "", 0}, {"still_hot", "rejected", "day_still_hot", -1}, {"checksum", "rejected", "checksum_mismatch", -2}, {"old_initial", "applied", "", -60}} {
		day := now.AddDate(0, 0, tc.offset).Format(time.DateOnly)
		created := now
		if tc.name == "old_initial" {
			created = now.AddDate(0, -2, 0)
			day = created.Format(time.DateOnly)
		}
		generation, batch := uuid.New(), uuid.New()
		ids = append(ids, batch)
		encoded, _ := json.Marshal(map[string]any{"schema_version": 3, "track": "cold", "mode": "snapshot", "window_from": day, "window_to": day, "row_count": 3, "day_rows": 3, "generation": generation.String(), "part": 1, "parts": 1})
		exec(`INSERT INTO core.cold_generations(device_id,tenant_id,store_id,day,generation,announcement,state,reason,finished_at,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,NULLIF($8,''),$9,$10)`, device, f.tenant, store, day, generation, encoded, tc.state, tc.reason, now, created)
		// Conserved parts created before 00042 legitimately have no receipt timestamp.
		exec(`INSERT INTO core.cold_parts(device_id,day,generation,part,batch_id,request_id,announcement,received_at) VALUES($1,$2,$3,1,$4,$5,$6,NULL)`, device, day, generation, batch, uuid.New(), encoded)
		exec(`INSERT INTO core.cold_reception_events(device_id,generation,outcome)VALUES($1,$2,'received'),($1,$2,$3)`, device, generation, tc.state)
		r, body := f.request(t, "GET", "/v1/hq/stores/"+store.String()+"/devices/"+device.String()+"/batches/"+batch.String(), nil, false)
		var detail app.DeviceBatchDetail
		if r.StatusCode != 200 || json.Unmarshal(body, &detail) != nil {
			t.Fatalf("%s null receipt HTTP %d %s", tc.name, r.StatusCode, body)
		}
		if (tc.name == "initial" || tc.name == "old_initial") && detail.Type != "initial" || tc.name == "history" && detail.Type != "history" {
			t.Fatalf("%s: wrong batch type %+v", tc.name, detail)
		}
		if detail.ReceivedAt != nil || detail.Status != tc.state || detail.Reason != tc.reason {
			t.Fatalf("%s: %+v", tc.name, detail)
		}
	}
	// Coverage wins over a refused generation; complete zero differs from unknown.
	for _, tc := range []struct {
		offset int
		status string
		rows   int
	}{{-2, "complete", 7}, {-3, "complete", 0}, {-4, "partial", 2}} {
		exec(`INSERT INTO store_day_coverage(store_id,business_date,status,source_row_count,processed_at,coverage_from,coverage_until) VALUES($1,$2,$3,$4,$5::timestamptz,$5::timestamptz-interval '1 day',$5::timestamptz)`, store, now.AddDate(0, 0, tc.offset).Format(time.DateOnly), tc.status, tc.rows, now)
	}
	r, body := f.request(t, "GET", "/v1/hq/stores/"+store.String()+"/devices/"+device.String()+"/sync", nil, false)
	var sync app.DeviceSyncDetail
	if r.StatusCode != 200 || json.Unmarshal(body, &sync) != nil {
		t.Fatalf("v4 history HTTP %d %s", r.StatusCode, body)
	}
	if len(sync.HistoryDays) != 40 || sync.Cycles != "appafr" || len(sync.CycleLog) != 0 {
		t.Fatalf("v4 details: %s", body)
	}
	for _, listed := range sync.Batches {
		r, body := f.request(t, "GET", "/v1/hq/stores/"+store.String()+"/devices/"+device.String()+"/batches/"+listed.ID.String(), nil, false)
		var detail app.DeviceBatchDetail
		if r.StatusCode != 200 || json.Unmarshal(body, &detail) != nil || detail.Type != listed.Type {
			t.Fatalf("listed batch/detail mismatch: %+v HTTP %d %s", listed, r.StatusCode, body)
		}
	}
	for _, d := range sync.HistoryDays {
		switch d.Day {
		case now.AddDate(0, 0, -1).Format(time.DateOnly):
			if d.Result != "failed" || d.Reason != "day_still_hot" {
				t.Fatalf("central refusal: %+v", d)
			}
		case now.AddDate(0, 0, -2).Format(time.DateOnly):
			if d.Result != "applied" || d.Rows == nil || *d.Rows != 7 || d.Reason != "" {
				t.Fatalf("coverage priority: %+v", d)
			}
		case now.AddDate(0, 0, -3).Format(time.DateOnly):
			if d.Result != "empty" || d.Rows == nil || *d.Rows != 0 {
				t.Fatalf("zero proof: %+v", d)
			}
		case now.AddDate(0, 0, -4).Format(time.DateOnly):
			if d.Result != "pending" {
				t.Fatalf("partial: %+v", d)
			}
		default:
			if d.Result == "missing" && (d.At != nil || d.Rows != nil) {
				t.Fatalf("invented unknown day: %+v", d)
			}
		}
	}
	// A stale v5 failure cannot overwrite central coverage. A local failure
	// without a generation can supplement an unknown day in the same window.
	localDay := now.AddDate(0, 0, -5).Format(time.DateOnly)
	coveredDay := now.AddDate(0, 0, -2).Format(time.DateOnly)
	telemetry, _ := json.Marshal(map[string]any{"sync": map[string]any{"interval_seconds": 30, "mode": "delta", "cycles": "appafr", "history_days": []map[string]any{
		{"day": coveredDay, "at": now.Format(time.RFC3339), "rows": 0, "result": "failed"},
		{"day": localDay, "at": now.Format(time.RFC3339), "rows": 0, "result": "failed"},
	}}})
	exec(`UPDATE core.device_observations SET schema_version=5,telemetry=$2::jsonb WHERE device_id=$1`, device, telemetry)
	r, body = f.request(t, "GET", "/v1/hq/stores/"+store.String()+"/devices/"+device.String()+"/sync", nil, false)
	var enriched app.DeviceSyncDetail
	if r.StatusCode != 200 || json.Unmarshal(body, &enriched) != nil {
		t.Fatalf("v5 enrichment HTTP %d %s", r.StatusCode, body)
	}
	for _, d := range enriched.HistoryDays {
		if d.Day == coveredDay && (d.Result != "applied" || d.Rows == nil || *d.Rows != 7) {
			t.Fatalf("v5 replaced central proof: %+v", d)
		}
		if d.Day == localDay && d.Result != "failed" {
			t.Fatalf("v5 local failure lost: %+v", d)
		}
	}
	// Reproduce a pre-00042 control schema, not a NULL in the new column.
	exec(`ALTER TABLE core.cold_parts RENAME COLUMN received_at TO fixture_future_receipt`)
	defer exec(`ALTER TABLE core.cold_parts RENAME COLUMN fixture_future_receipt TO received_at`)
	_, err := control.New(f.admin).HQDeviceBatch(ctx, control.HQDeviceBatchParams{StoreID: pgtype.UUID{Bytes: store, Valid: true}, DeviceID: pgtype.UUID{Bytes: device, Valid: true}, BatchID: pgtype.UUID{Bytes: hot, Valid: true}})
	if err != nil {
		t.Fatalf("optional receipt metadata broke lookup: %v", err)
	}
	for _, batch := range ids {
		r, body := f.request(t, "GET", "/v1/hq/stores/"+store.String()+"/devices/"+device.String()+"/batches/"+batch.String(), nil, false)
		if r.StatusCode != 200 {
			t.Errorf("pre-00042 batch detail HTTP %d %s", r.StatusCode, body)
		}
	}
}
