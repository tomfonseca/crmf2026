//go:build integration

package httpapi

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/server/app"
	"github.com/crmf/crmf/internal/server/deviceauth"
	"github.com/crmf/crmf/internal/shared/deviceproof"
	"github.com/crmf/crmf/internal/testpasskey"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Only called after the enclosing test verifies the disposable cluster marker.
// The owner temporarily disables the immutable-history trigger solely for fixture
// teardown; production/application roles cannot perform this operation.
func cleanDeviceSourceBindings(t *testing.T, f *httpFixture) {
	t.Helper()
	ctx := context.Background()
	tx, err := f.admin.Begin(ctx)
	if err != nil {
		t.Error(err)
		return
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, q := range []string{
		`ALTER TABLE core.device_source_bindings DISABLE TRIGGER preserve_device_source_registry`,
		`DELETE FROM core.device_source_bindings WHERE store_id=$1`,
		`ALTER TABLE core.device_source_bindings ENABLE TRIGGER preserve_device_source_registry`,
	} {
		var args []any
		if q == `DELETE FROM core.device_source_bindings WHERE store_id=$1` {
			args = []any{f.store}
		}
		if _, err = tx.Exec(ctx, q, args...); err != nil {
			t.Error(err)
			return
		}
	}
	if err = tx.Commit(ctx); err != nil {
		t.Error(err)
	}
}

func exerciseDeviceReplacement(t *testing.T, f *httpFixture, in app.DeviceEnrollmentInput, first app.DeviceEnrollmentReceipt, passkey *testpasskey.Authenticator) {
	t.Helper()
	ctx := context.Background()
	execSQL := func(q string, args ...any) {
		t.Helper()
		if _, err := f.admin.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	path := "/v1/hq/stores/" + f.store.String() + "/enrollments"
	create := func() app.DeviceEnrollmentReceipt {
		t.Helper()
		r, b := f.request(t, "POST", path, in, true)
		var out app.DeviceEnrollmentReceipt
		if r.StatusCode != 201 || json.Unmarshal(b, &out) != nil || len(out.Code) != 8 || out.Device.ID == first.Device.ID || out.Code == first.Code {
			t.Fatalf("replacement status=%d, invalid receipt=%t", r.StatusCode, out.Device.ID == uuid.Nil)
		}
		return out
	}
	if r, b := f.request(t, "POST", path, in, true); r.StatusCode != 409 || strings.Contains(string(b), `"conflict"`) {
		t.Fatal("active device not protected or unrelated conflict disclosed", r.StatusCode)
	}
	for _, q := range []string{
		`UPDATE core.device_source_bindings SET source_store=99 WHERE store_id=$1`,
		`UPDATE core.device_source_bindings SET store_id=gen_random_uuid() WHERE store_id=$1`,
		`DELETE FROM core.device_source_bindings WHERE store_id=$1`,
	} {
		if _, err := f.admin.Exec(ctx, q, f.store); err == nil {
			t.Fatal("permanent registry mutated")
		}
	}

	other := uuid.New()
	execSQL(`INSERT INTO core.stores(id,tenant_id,code,name,status,cnpj) VALUES($1,$2,'other','Other synthetic store','active','00000000000272')`, other, f.tenant)
	t.Cleanup(func() {
		if _, err := f.admin.Exec(ctx, `DELETE FROM core.stores WHERE id=$1`, other); err != nil {
			t.Error(err)
		}
	})
	// A foreign store must get a business conflict, with the whole transaction rolled back.
	r, body := f.request(t, "POST", "/v1/hq/stores/"+other.String()+"/enrollments", app.DeviceEnrollmentInput{Name: in.Name, SourceStore: in.SourceStore, StoreVersion: 1}, true)
	var conflict struct {
		Conflict struct {
			Reason    string    `json:"reason"`
			StoreID   uuid.UUID `json:"store_id"`
			StoreCode string    `json:"store_code"`
			StoreName string    `json:"store_name"`
		} `json:"conflict"`
	}
	if r.StatusCode != 409 || json.Unmarshal(body, &conflict) != nil || conflict.Conflict.Reason != "source_store_taken" || conflict.Conflict.StoreID != f.store || conflict.Conflict.StoreCode != "fixture" || conflict.Conflict.StoreName != "Synthetic HTTP store" {
		t.Fatal("foreign store source conflict metadata", r.StatusCode, string(body))
	}
	var count int
	if err := f.admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM core.device_enrollments WHERE store_id=$1)+(SELECT count(*) FROM core.pairing_codes WHERE store_id=$1)+(SELECT count(*) FROM core.audit_log WHERE action='hq.device_enrollment_created' AND detail->>'store_id'=$1::text)`, other).Scan(&count); err != nil || count != 0 {
		t.Fatal("conflict left partial state", err)
	}

	execSQL(`UPDATE core.devices SET status='revoked',revoked_at=clock_timestamp() WHERE id=$1`, first.Device.ID)
	second := create()
	// Exercise the real signature-based pairing service against the application role.
	core, err := pgxpool.New(ctx, networkControl)
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	_, signing, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := deviceauth.NewSigner(signing, uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	service, err := deviceauth.New(core, signer)
	if err != nil {
		t.Fatal(err)
	}
	pair := func(receipt app.DeviceEnrollmentReceipt) {
		t.Helper()
		public, private, e := ed25519.GenerateKey(rand.Reader)
		if e != nil {
			t.Fatal(e)
		}
		p, e := service.Pair(ctx, f.ip, receipt.Code, public, ed25519.Sign(private, deviceproof.PairMessage(receipt.Code, public)))
		if e != nil || p.DeviceID() != receipt.Device.ID || p.StoreID() != f.store || p.TenantID() != f.tenant {
			t.Fatal("replacement code did not pair reserved identity", e)
		}
	}
	pair(second)
	execSQL(`UPDATE core.devices SET status='revoked',revoked_at=clock_timestamp() WHERE id=$1`, second.Device.ID)
	cancelled := create()
	exerciseEnrollmentCancellation(t, f, cancelled, service, passkey)
	if e := f.admin.QueryRow(ctx, `SELECT version FROM core.stores WHERE id=$1`, f.store).Scan(&in.StoreVersion); e != nil {
		t.Fatal(e)
	}
	// Cancellation must not release the permanent ERP branch to another store.
	if r, b := f.request(t, "POST", "/v1/hq/stores/"+other.String()+"/enrollments", app.DeviceEnrollmentInput{Name: in.Name, SourceStore: in.SourceStore, StoreVersion: 1}, true); r.StatusCode != 409 || !strings.Contains(string(b), `"source_store_taken"`) {
		t.Fatal("cancellation erased branch binding", r.StatusCode)
	}
	fourth := create()
	if r, _ := f.request(t, "DELETE", path+"/"+cancelled.Device.ID.String(), nil, true); r.StatusCode != 204 {
		t.Fatal("retry cancelled enrollment after replacement", r.StatusCode)
	}
	if fourth.Code == cancelled.Code {
		t.Fatal("cancelled code reused")
	}
	pair(fourth)
	if err = f.admin.QueryRow(ctx, `SELECT count(*) FROM core.device_enrollments WHERE store_id=$1`, f.store).Scan(&count); err != nil || count != 4 {
		t.Fatal("enrollment history lost", err)
	}

	execSQL(`UPDATE core.devices SET status='revoked',revoked_at=clock_timestamp() WHERE id=$1`, fourth.Device.ID)
	exerciseEnrollmentCancelPairRace(t, f, create(), service)

	// The identical ERP number in a different tenant is independent.
	g := newHTTPFixture(t, false)
	catalogPlatform(t, g, "platform_admin", nil)
	for _, q := range []string{
		`UPDATE core.tenants SET schema_version=2 WHERE id=$1`,
		`INSERT INTO core.tenant_provisioning(tenant_id,state,secret_version) VALUES($1,'ready','synthetic-replacement')`,
	} {
		if _, err = g.admin.Exec(ctx, q, g.tenant); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = g.admin.Exec(ctx, `INSERT INTO core.subscriptions(id,tenant_id,plan_id,status) SELECT $1,$2,plan_id,'active' FROM core.subscriptions WHERE tenant_id=$3`, uuid.New(), g.tenant, f.tenant); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanDeviceSourceBindings(t, g)
		for _, cleanup := range []struct {
			query string
			id    uuid.UUID
		}{
			{`DELETE FROM core.device_enrollments WHERE store_id=$1`, g.store},
			{`DELETE FROM core.pairing_codes WHERE store_id=$1`, g.store},
			{`DELETE FROM core.subscriptions WHERE tenant_id=$1`, g.tenant},
			{`DELETE FROM core.tenant_provisioning WHERE tenant_id=$1`, g.tenant},
		} {
			if _, err := g.admin.Exec(ctx, cleanup.query, cleanup.id); err != nil {
				t.Error(err)
			}
		}
	})
	r, _ = g.request(t, "POST", "/v1/hq/stores/"+g.store.String()+"/enrollments", app.DeviceEnrollmentInput{Name: in.Name, SourceStore: in.SourceStore, StoreVersion: 1}, true)
	if r.StatusCode != 201 {
		t.Fatal("different tenant could not reuse source number", r.StatusCode)
	}
}
