//go:build integration

package httpapi

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/netip"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/crmf/crmf/internal/server/deviceauth"
	"github.com/crmf/crmf/internal/shared/deviceproof"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestDeviceAdministrationRealMFARevokesLiveCredentials(t *testing.T) {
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
	path := "/v1/hq/stores/" + f.store.String() + "/devices"
	if r, _ := f.request(t, "GET", path, nil, false); r.StatusCode != 401 {
		t.Fatalf("anonymous device list status=%d", r.StatusCode)
	}
	f.login(t)
	if r, _ := f.request(t, "GET", path, nil, false); r.StatusCode != 401 {
		t.Fatal("tenant session crossed into QG")
	}
	passkey := catalogPlatform(t, f, "platform_admin", nil)
	if r, b := f.request(t, "GET", path, nil, false); r.StatusCode != 200 || !strings.Contains(string(b), `"items":[]`) {
		t.Fatal("absence not explicit")
	}
	plan := uuid.New()
	for _, s := range []struct {
		sql  string
		args []any
	}{
		{"UPDATE core.tenants SET schema_version=2 WHERE id=$1", []any{f.tenant}},
		{"INSERT INTO core.plans(id,code,name,price_cents,sync_interval_seconds,max_stores,max_users,history_months)VALUES($1,$2,'Synthetic',0,5400,3,15,6)", []any{plan, "da_" + strings.ReplaceAll(plan.String(), "-", "")}},
		{"INSERT INTO core.subscriptions(id,tenant_id,plan_id,status)VALUES($1,$2,$3,'active')", []any{uuid.New(), f.tenant, plan}},
		{"INSERT INTO core.tenant_provisioning(tenant_id,state,secret_version)VALUES($1,'ready','synthetic-device-admin')", []any{f.tenant}},
	} {
		if _, e := f.admin.Exec(ctx, s.sql, s.args...); e != nil {
			t.Fatal(e)
		}
	}
	t.Cleanup(func() {
		for _, sql := range []string{"DELETE FROM core.device_challenges WHERE device_id IN(SELECT id FROM core.devices WHERE store_id=$1)", "DELETE FROM core.device_sessions WHERE device_id IN(SELECT id FROM core.devices WHERE store_id=$1)", "DELETE FROM core.devices WHERE store_id=$1", "DELETE FROM core.pairing_codes WHERE store_id=$1"} {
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
	core, e := pgxpool.New(ctx, "postgres://crmf_core:crmf_local_core_only@localhost:55432/crmf_control?sslmode=disable")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(core.Close)
	_, signing, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	signer, e := deviceauth.NewSigner(signing, uuid.New())
	if e != nil {
		t.Fatal(e)
	}
	service, e := deviceauth.New(core, signer)
	if e != nil {
		t.Fatal(e)
	}
	public, private, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	code := "ABCDEFGH"
	hash := sha256.Sum256([]byte(code))
	if _, e = f.admin.Exec(ctx, "INSERT INTO core.pairing_codes(code_hash,store_id,store_version,created_at,expires_at)SELECT $1,id,version,statement_timestamp(),statement_timestamp()+interval '72 hours' FROM core.stores WHERE id=$2", hash[:], f.store); e != nil {
		t.Fatal(e)
	}
	ip := netip.MustParseAddr("192.0.2.33")
	p, e := service.Pair(ctx, ip, code, public, ed25519.Sign(private, deviceproof.PairMessage(code, public)))
	if e != nil {
		t.Fatal(e)
	}
	c, e := service.Challenge(ctx, ip, p.DeviceID())
	if e != nil {
		t.Fatal(e)
	}
	nonce, _ := base64.RawURLEncoding.DecodeString(c.Nonce)
	access, e := service.Exchange(ctx, ip, p.DeviceID(), c.ID, c.Nonce, ed25519.Sign(private, deviceproof.ChallengeMessage(p.DeviceID(), c.ID, nonce)))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = service.Authenticate(ctx, access.Token); e != nil {
		t.Fatal(e)
	}
	var page struct {
		Items []map[string]json.RawMessage `json:"items"`
	}
	r, b := f.request(t, "GET", path, nil, false)
	if r.StatusCode != 200 || json.Unmarshal(b, &page) != nil || len(page.Items) != 1 {
		t.Fatal("device metadata missing")
	}
	for key := range page.Items[0] {
		if key != "id" && key != "store_id" && key != "status" && key != "paired_at" && key != "revoked_at" {
			t.Fatal("device list exposes extra metadata")
		}
	}
	target := path + "/" + p.DeviceID().String()
	if r, _ := f.request(t, "DELETE", target, nil, false); r.StatusCode != 403 {
		t.Fatal("CSRF bypass")
	}
	if r, _ := f.request(t, "DELETE", target, map[string]string{"device_id": p.DeviceID().String()}, true); r.StatusCode != 400 {
		t.Fatal("DELETE body accepted")
	}
	if r, _ := f.request(t, "DELETE", target+"?tenant_id=x", nil, true); r.StatusCode != 400 {
		t.Fatal("selector accepted")
	}
	if r, _ := f.request(t, "DELETE", "/v1/hq/stores/"+uuid.NewString()+"/devices/"+p.DeviceID().String(), nil, true); r.StatusCode != 404 {
		t.Fatal("wrong store accepted")
	}
	catalogPlatform(t, f, "platform_support", passkey)
	if r, _ := f.request(t, "GET", path, nil, false); r.StatusCode != 200 {
		t.Fatal("support cannot read metadata")
	}
	if r, _ := f.request(t, "DELETE", target, nil, true); r.StatusCode != 403 {
		t.Fatal("support revoked device")
	}
	catalogPlatform(t, f, "platform_admin", passkey)
	if _, e = f.admin.Exec(ctx, "UPDATE core.tenants SET status='suspended' WHERE id=$1", f.tenant); e != nil {
		t.Fatal(e)
	}
	var wg sync.WaitGroup
	out := make(chan int, 4)
	for range 4 {
		wg.Go(func() { r, _ := f.request(t, "DELETE", target, nil, true); out <- r.StatusCode })
	}
	wg.Wait()
	close(out)
	wins := 0
	for status := range out {
		if status == 204 {
			wins++
		} else if status != 409 {
			t.Fatalf("revoke race status=%d", status)
		}
	}
	if wins != 1 {
		t.Fatal("revoke has multiple/no winners")
	}
	if _, e = service.Authenticate(ctx, access.Token); !errors.Is(e, deviceauth.ErrDenied) {
		t.Fatal("revoked live token accepted", e)
	}
	if _, e = service.Challenge(ctx, ip, p.DeviceID()); !errors.Is(e, deviceauth.ErrDenied) {
		t.Fatal("revoked device renewed", e)
	}
	var count int
	if e = f.admin.QueryRow(ctx, "SELECT count(*) FROM core.audit_log WHERE action='hq.device_revoked' AND actor_user_id=$1 AND tenant_id=$2 AND target=$3", f.user, f.tenant, p.DeviceID().String()).Scan(&count); e != nil || count != 1 {
		t.Fatal("revocation audit not atomic", e)
	}
	// A stale confirmation must never redirect the operation to a replacement.
	if _, e = f.admin.Exec(ctx, "UPDATE core.tenants SET status='active' WHERE id=$1", f.tenant); e != nil {
		t.Fatal(e)
	}
	code = "JKLMNPQR"
	hash = sha256.Sum256([]byte(code))
	if _, e = f.admin.Exec(ctx, "INSERT INTO core.pairing_codes(code_hash,store_id,store_version,created_at,expires_at)SELECT $1,id,version,statement_timestamp(),statement_timestamp()+interval '72 hours' FROM core.stores WHERE id=$2", hash[:], f.store); e != nil {
		t.Fatal(e)
	}
	public, private, e = ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	replacement, e := service.Pair(ctx, ip, code, public, ed25519.Sign(private, deviceproof.PairMessage(code, public)))
	if e != nil {
		t.Fatal(e)
	}
	if r, _ := f.request(t, "DELETE", target, nil, true); r.StatusCode != 409 {
		t.Fatal("stale revocation redirected to replacement")
	}
	if _, e = service.Challenge(ctx, ip, replacement.DeviceID()); e != nil {
		t.Fatal("stale revocation disabled replacement", e)
	}
}
