//go:build integration

package httpapi

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/crmf/crmf/internal/server/httpapi/appcontract"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestDeviceAdministrationPagingRollbackAndRevokedHumanSession(t *testing.T) {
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
	catalogPlatform(t, f, "platform_admin", nil)
	path := "/v1/hq/stores/" + f.store.String() + "/devices"
	t.Cleanup(func() {
		_, e := f.admin.Exec(ctx, "DELETE FROM core.devices WHERE store_id=$1", f.store)
		if e != nil {
			t.Error(e)
		}
	})
	active := uuid.Must(uuid.NewV7())
	if _, e = f.admin.Exec(ctx, "INSERT INTO core.devices(id,tenant_id,store_id,public_key,status,paired_at)VALUES($1,$2,$3,$4,'active',statement_timestamp())", active, f.tenant, f.store, make([]byte, 32)); e != nil {
		t.Fatal(e)
	}
	for range 101 {
		if _, e = f.admin.Exec(ctx, "INSERT INTO core.devices(id,tenant_id,store_id,public_key,status,paired_at,revoked_at)VALUES($1,$2,$3,$4,'revoked',statement_timestamp(),statement_timestamp())", uuid.Must(uuid.NewV7()), f.tenant, f.store, make([]byte, 32)); e != nil {
			t.Fatal(e)
		}
	}
	var page struct {
		Items []appcontract.StoreDevice `json:"items"`
		Next  *uuid.UUID                `json:"next_cursor"`
	}
	r, b := f.request(t, "GET", path, nil, false)
	if r.StatusCode != 200 || json.Unmarshal(b, &page) != nil || len(page.Items) != 100 || page.Next == nil || *page.Next != page.Items[99].Id {
		t.Fatal("bounded page/cursor invalid")
	}
	last := *page.Next
	if r.Header.Get("Cache-Control") != "no-store" {
		t.Fatal("cacheable device metadata")
	}
	for i := 1; i < len(page.Items); i++ {
		if page.Items[i-1].Id.String() >= page.Items[i].Id.String() {
			t.Fatal("unstable keyset ordering")
		}
	}
	page.Items = nil
	page.Next = nil
	r, b = f.request(t, "GET", path+"?after="+last.String(), nil, false)
	if r.StatusCode != 200 || json.Unmarshal(b, &page) != nil || len(page.Items) != 2 || page.Next != nil || page.Items[0].Id.String() <= last.String() {
		t.Fatal("second page repeated/omitted records")
	}
	for _, suffix := range []string{"?tenant_id=x", "?after=", "?after=" + last.String() + "&after=" + last.String(), "?"} {
		if r, _ := f.request(t, "GET", path+suffix, nil, false); r.StatusCode != 400 {
			t.Fatal("invalid pagination selector accepted")
		}
	}
	if r, _ := f.request(t, "GET", path, map[string]int{"extra": 1}, false); r.StatusCode != 400 {
		t.Fatal("GET body accepted")
	}
	if _, e = f.admin.Exec(ctx, "REVOKE SELECT ON core.devices FROM crmf_core"); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		_, err := f.admin.Exec(ctx, "GRANT SELECT ON core.devices TO crmf_core")
		if err != nil {
			t.Error(err)
		}
	})
	if r, _ := f.request(t, "GET", path, nil, false); r.StatusCode != 503 {
		t.Fatal("database read failure became empty success")
	}
	if _, e = f.admin.Exec(ctx, "GRANT SELECT ON core.devices TO crmf_core"); e != nil {
		t.Fatal(e)
	}
	target := path + "/" + active.String()
	if _, e = f.admin.Exec(ctx, "UPDATE core.stores SET status='inactive' WHERE id=$1", f.store); e != nil {
		t.Fatal(e)
	}
	if _, e = f.admin.Exec(ctx, "REVOKE INSERT ON core.audit_log FROM crmf_core"); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		if _, e := f.admin.Exec(ctx, "GRANT INSERT ON core.audit_log TO crmf_core"); e != nil {
			t.Error(e)
		}
	})
	if r, _ := f.request(t, "DELETE", target, nil, true); r.StatusCode != 503 {
		t.Fatal("audit failure reported success")
	}
	var status string
	if e = f.admin.QueryRow(ctx, "SELECT status FROM core.devices WHERE id=$1", active).Scan(&status); e != nil || status != "active" {
		t.Fatal("failed audit did not roll back revocation", e)
	}
	if _, e = f.admin.Exec(ctx, "GRANT INSERT ON core.audit_log TO crmf_core"); e != nil {
		t.Fatal(e)
	}
	if r, _ := f.request(t, "DELETE", target, nil, true); r.StatusCode != 204 {
		t.Fatal("inactive store blocked security revocation")
	}
	if r, _ := f.request(t, "POST", "/v1/hq/auth/logout", nil, true); r.StatusCode != 204 {
		t.Fatalf("logout status=%d", r.StatusCode)
	}
	if r, _ := f.request(t, "GET", path, nil, false); r.StatusCode != 401 {
		t.Fatal("revoked human session read devices")
	}
	if r, _ := f.request(t, "DELETE", target, nil, true); r.StatusCode != 401 {
		t.Fatal("revoked human session mutated device")
	}
}
