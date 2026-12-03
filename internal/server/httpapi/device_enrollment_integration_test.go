//go:build integration

package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/server/app"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestDeviceAdministrationEnrollmentIsNamedScopedAndOneTime(t *testing.T) {
	if os.Getenv("CRMF_DEVICE_ADMIN_TEST") != "1" {
		t.Skip("requires isolated device-admin fixture")
	}
	ctx := context.Background()
	probe, e := pgxpool.New(ctx, networkControl)
	if e != nil {
		t.Fatal(e)
	}
	var marker string
	e = probe.QueryRow(ctx, "SELECT current_setting('cluster_name')").Scan(&marker)
	probe.Close()
	if e != nil || marker != "crmf-device-admin-fixture" {
		t.Fatal("refusing persistent database")
	}
	f := newHTTPFixture(t, false)
	path := "/v1/hq/stores/" + f.store.String() + "/enrollments"
	if r, _ := f.request(t, "GET", path, nil, false); r.StatusCode != 401 {
		t.Fatal("anonymous enrollment visible")
	}
	catalogPlatform(t, f, "platform_admin", nil)
	plan := uuid.New()
	for _, s := range []struct {
		sql  string
		args []any
	}{
		{"UPDATE core.tenants SET schema_version=2 WHERE id=$1", []any{f.tenant}},
		{"INSERT INTO core.plans(id,code,name,price_cents,sync_interval_seconds,max_stores,max_users,history_months,modules)VALUES($1,$2,'Synthetic installer',0,5400,3,15,6,ARRAY['core'])", []any{plan, "enroll_" + strings.ReplaceAll(plan.String(), "-", "")}},
		{"INSERT INTO core.subscriptions(id,tenant_id,plan_id,status)VALUES($1,$2,$3,'active')", []any{uuid.New(), f.tenant, plan}},
		{"INSERT INTO core.tenant_provisioning(tenant_id,state,secret_version)VALUES($1,'ready','synthetic-installer')", []any{f.tenant}},
	} {
		if _, e = f.admin.Exec(ctx, s.sql, s.args...); e != nil {
			t.Fatal(e)
		}
	}
	t.Cleanup(func() {
		for _, sql := range []string{"DELETE FROM core.device_observations WHERE device_id IN (SELECT id FROM core.devices WHERE store_id=$1)", "DELETE FROM core.devices WHERE store_id=$1", "DELETE FROM core.device_enrollments WHERE store_id=$1", "DELETE FROM core.pairing_codes WHERE store_id=$1"} {
			if _, e := f.admin.Exec(ctx, sql, f.store); e != nil {
				t.Error(e)
			}
		}
		for _, sql := range []string{"DELETE FROM core.subscriptions WHERE tenant_id=$1", "DELETE FROM core.tenant_provisioning WHERE tenant_id=$1"} {
			if _, e := f.admin.Exec(ctx, sql, f.tenant); e != nil {
				t.Error(e)
			}
		}
		if _, e := f.admin.Exec(ctx, "DELETE FROM core.plans WHERE id=$1", plan); e != nil {
			t.Error(e)
		}
	})
	var revision int32
	if f.admin.QueryRow(ctx, "SELECT version FROM core.stores WHERE id=$1", f.store).Scan(&revision) != nil {
		t.Fatal("store revision")
	}
	sourceStore := int32(17) // Synthetic; never infer an ERP key from the store code.
	input := app.DeviceEnrollmentInput{Name: "Servidor sintético", StoreVersion: revision, SourceStore: &sourceStore}
	if r, _ := f.request(t, "POST", path, input, false); r.StatusCode != 403 {
		t.Fatal("missing write intent accepted")
	}
	requestedMail := input
	requestedMail.SendEmail = true
	if r, _ := f.request(t, "POST", path, requestedMail, true); r.StatusCode != 503 {
		t.Fatal("mail absence fabricated as delivery")
	}
	r, b := f.request(t, "POST", path, input, true)
	if r.StatusCode != 201 {
		t.Fatalf("creation status=%d", r.StatusCode)
	}
	var receipt app.DeviceEnrollmentReceipt
	if json.Unmarshal(b, &receipt) != nil || len(receipt.Code) != 8 || receipt.Device.Status != "pending" || receipt.Device.Name != input.Name {
		t.Fatal("reservation response invalid")
	}
	if r, _ := f.request(t, "POST", path, input, true); r.StatusCode != 409 {
		t.Fatal("second pending extractor accepted")
	}
	r, b = f.request(t, "GET", path, nil, false)
	if r.StatusCode != 200 || strings.Contains(string(b), receipt.Code) {
		t.Fatal("list disclosed one-time code")
	}
	var page app.DeviceRegistrationPage
	if json.Unmarshal(b, &page) != nil || len(page.Items) != 1 || page.Items[0].ID != receipt.Device.ID {
		t.Fatal("reservation not visible")
	}
	r, b = f.request(t, "GET", path+"/"+receipt.Device.ID.String()+"/profile", nil, false)
	if r.StatusCode != 200 || strings.Contains(string(b), receipt.Code) {
		t.Fatal("profile failed or disclosed code")
	}
	var profile app.DeviceSetupProfile
	if json.Unmarshal(b, &profile) != nil || profile.DeviceID != receipt.Device.ID || profile.StoreID != f.store || profile.TenantID != f.tenant || profile.Interval != 5400 || profile.ERP != "linx_big" || profile.Schema != 2 || profile.SourceStore == nil || *profile.SourceStore != sourceStore {
		t.Fatal("profile not bound to server-owned store/plan")
	}
	if _, err := f.admin.Exec(ctx, `UPDATE core.device_enrollments SET source_store=18 WHERE id=$1`, receipt.Device.ID); err == nil {
		t.Fatal("original source binding mutated")
	}
	if _, err := f.admin.Exec(ctx, `UPDATE core.device_enrollments SET source_store=NULL WHERE id=$1`, receipt.Device.ID); err == nil {
		t.Fatal("original source binding erased")
	}
	otherPair := uuid.New()
	if _, err := f.admin.Exec(ctx, `INSERT INTO core.pairing_codes(id,code_hash,store_id,expires_at) VALUES($1,$2,$3,clock_timestamp()+interval '5 minutes')`, otherPair, []byte(strings.Repeat("z", 32)), f.store); err != nil {
		t.Fatal(err)
	}
	_, duplicate := f.admin.Exec(ctx, `INSERT INTO core.device_enrollments(id,store_id,tenant_id,name,pairing_id,status,created_by,source_store) SELECT $2,store_id,tenant_id,name,$3,'cancelled',created_by,source_store FROM core.device_enrollments WHERE id=$1`, receipt.Device.ID, uuid.New(), otherPair)
	var constraint *pgconn.PgError
	if !errors.As(duplicate, &constraint) || constraint.Code != "23505" || constraint.ConstraintName != "device_source_binding_unique" {
		t.Fatal("historical binding duplicated", duplicate)
	}
	if _, e = f.admin.Exec(ctx, `INSERT INTO core.devices(id,tenant_id,store_id,public_key,status,agent_version,last_heartbeat_at,paired_at)VALUES($1,$2,$3,$4,'active','0.1.0',clock_timestamp(),clock_timestamp())`, receipt.Device.ID, f.tenant, f.store, make([]byte, 32)); e != nil {
		t.Fatal(e)
	}
	if _, e = f.admin.Exec(ctx, `UPDATE core.device_enrollments SET status='paired' WHERE id=$1`, receipt.Device.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = f.admin.Exec(ctx, `INSERT INTO core.device_observations(device_id,heartbeat_at,schema_version,telemetry)VALUES($1,clock_timestamp(),3,'{"inventory":{"schema_version":1,"os":null,"processor":null,"memory_bytes":null,"volumes":null}}')`, receipt.Device.ID); e != nil {
		t.Fatal(e)
	}
	r, b = f.request(t, "GET", path, nil, false)
	if r.StatusCode != 200 || json.Unmarshal(b, &page) != nil || len(page.Items) != 1 || page.Items[0].Inventory == nil || page.Items[0].LastContact == nil || page.Items[0].AgentVersion == nil || *page.Items[0].AgentVersion != "0.1.0" || strings.Contains(string(b), "public_key") {
		t.Fatal("operational inventory lost binding or leaked keys")
	}
	foreign := uuid.New()
	if r, _ := f.request(t, "GET", path+"/"+foreign.String()+"/profile", nil, false); r.StatusCode != 404 {
		t.Fatal("foreign profile exposed")
	}
}
