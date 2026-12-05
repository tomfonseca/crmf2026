//go:build integration

package httpapi

import (
	"encoding/json"
	"github.com/crmf/crmf/internal/server/app"
	"github.com/google/uuid"
	"strings"
	"testing"
	"time"
)

// Called only inside the guarded disposable device-admin fixture.
func checkDeviceBatchDetail(t *testing.T, f *httpFixture, store, device, batch uuid.UUID) {
	t.Helper()
	ctx := t.Context()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, e := f.admin.Exec(ctx, sql, args...); e != nil {
			t.Fatal(e)
		}
	}
	path := "/v1/hq/stores/" + store.String() + "/devices/" + device.String() + "/batches/"
	read := func(id uuid.UUID) app.DeviceBatchDetail {
		t.Helper()
		r, b := f.request(t, "GET", path+id.String(), nil, false)
		var d app.DeviceBatchDetail
		if r.StatusCode != 200 || json.Unmarshal(b, &d) != nil {
			t.Fatalf("batch status %d %s", r.StatusCode, b)
		}
		return d
	}
	telemetry := `{"inventory":{"schema_version":1},"sync":{"interval_seconds":30,"mode":"blocked","cycles":"f","failures":[{"at":"2026-12-04T12:00:00Z","track":"hot","stage":"ciclo","reason":"http_429"}],"cycle_log":[{"at":"2026-12-04T12:00:00Z","ms":100,"result":"f"}],"history_days":[{"day":"2026-12-02","result":"failed","rows":0,"at":"2026-12-04T12:00:00Z"}]}}`
	exec("UPDATE core.device_observations SET schema_version=5,telemetry=$2::jsonb WHERE device_id=$1", device, telemetry)
	if r, b := f.request(t, "GET", strings.TrimSuffix(path, "/batches/")+"/sync", nil, false); r.StatusCode != 200 || !strings.Contains(string(b), `"failures"`) || !strings.Contains(string(b), `"cycle_log"`) || !strings.Contains(string(b), `"history_days"`) {
		t.Fatalf("sync detail %d %s", r.StatusCode, b)
	}
	d := read(batch)
	if d.ID != batch || d.Type != "delta" || d.Rows != 2 || d.AppliedAt != nil || len(d.Events) != 1 {
		t.Fatalf("raw was claimed applied %+v", d)
	}
	exec("INSERT INTO core.raw_reception_events(tenant_id,store_id,device_id,reception_id,step,outcome,code,duration_ms)VALUES($1,$2,$3,$4,'upload','ok','ok',5),($1,$2,$3,$4,'inspect','refused','invalid',6)", f.tenant, store, device, batch)
	d = read(batch)
	if d.Status != "rejected" || d.Reason != "invalid" || d.ReceivedAt == nil || len(d.Events) != 3 || d.Events[2].Reason != "invalid" {
		t.Fatalf("missing refusal %+v", d)
	}
	exec("INSERT INTO ingested_sales_batches(batch_id,store_id,processed_at)VALUES($1,$2,statement_timestamp())", batch, store)
	d = read(batch)
	if d.AppliedAt == nil || d.Status != "applied" {
		t.Fatal("ledger not read", d)
	}
	for _, bad := range []string{path + uuid.NewString(), strings.Replace(path, store.String(), uuid.NewString(), 1) + batch.String(), strings.Replace(path, device.String(), uuid.NewString(), 1) + batch.String()} {
		if r, _ := f.request(t, "GET", bad, nil, false); r.StatusCode != 404 {
			t.Fatal("cross binding/missing batch", r.StatusCode)
		}
	}
	if r, _ := f.request(t, "GET", path+batch.String()+"?extra=x", nil, false); r.StatusCode != 400 {
		t.Fatal("query accepted")
	}
	exec("INSERT INTO core.raw_reception_events(tenant_id,store_id,device_id,reception_id,step,outcome,code,duration_ms)SELECT $1,$2,$3,$4,'inspect','ok','ok',1 FROM generate_series(1,205)", f.tenant, store, device, batch)
	d = read(batch)
	if !d.EventsTruncated || len(d.Events) != 200 {
		t.Fatal("unbounded events")
	}
	for i := 1; i < len(d.Events); i++ {
		if d.Events[i].At.Before(d.Events[i-1].At) {
			t.Fatal("unordered events")
		}
	}
	generation := uuid.New()
	cold := uuid.New()
	day := time.Now().In(time.FixedZone("BRT", -3*3600)).AddDate(0, 0, -60).Format(time.DateOnly)
	announcement := `{"schema_version":3,"track":"cold","mode":"snapshot","window_from":"` + day + `","window_to":"` + day + `","row_count":0,"generation":"` + generation.String() + `","part":1,"parts":2}`
	exec("INSERT INTO core.cold_generations(device_id,tenant_id,store_id,day,generation,announcement,state,reason,finished_at)VALUES($1,$2,$3,$4,$5,$6::jsonb,'rejected','checksum_mismatch',statement_timestamp())", device, f.tenant, store, day, generation, announcement)
	exec("INSERT INTO core.cold_parts(device_id,day,generation,part,batch_id,request_id,announcement)VALUES($1,$2,$3,1,$4,$5,$6::jsonb)", device, day, generation, cold, uuid.New(), announcement)
	exec("INSERT INTO core.cold_reception_events(device_id,generation,outcome)VALUES($1,$2,'received'),($1,$2,'rejected')", device, generation)
	d = read(cold)
	if d.Type != "history" || d.Day != day || d.Generation != generation.String() || d.Part != 1 || d.Parts != 2 || d.Rows != 0 || d.AppliedAt != nil || d.Reason != "checksum_mismatch" || len(d.Events) != 2 || d.Events[1].Scope != "generation" || d.ReceivedAt == nil {
		t.Fatalf("cold rejection %+v", d)
	}
	exec("UPDATE core.cold_generations SET state='applied',reason=NULL,finished_at=statement_timestamp() WHERE device_id=$1 AND generation=$2", device, generation)
	d = read(cold)
	if d.AppliedAt == nil || d.Status != "applied" {
		t.Fatal("cold applied missing", d)
	}
	exec("DELETE FROM core.cold_reception_events WHERE device_id=$1", device)
	exec("DELETE FROM core.cold_parts WHERE device_id=$1", device)
	exec("DELETE FROM core.cold_generations WHERE device_id=$1", device)
}
