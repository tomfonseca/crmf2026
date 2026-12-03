//go:build integration

package httpapi

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/server/auth"
	"github.com/crmf/crmf/internal/server/httpapi/appcontract"
	"github.com/crmf/crmf/internal/testpasskey"
	"github.com/google/uuid"
)

// Only disposable control fixtures; no existing tenant/custody or ERP is used.
func firstAdminFixture(t *testing.T) *httpFixture {
	t.Helper()
	f := newHTTPFixture(t, false)
	catalogPlatform(t, f, "platform_admin", nil)
	ctx := context.Background()
	plan := uuid.Must(uuid.NewV7())
	for _, statement := range []struct {
		sql  string
		args []any
	}{
		{"UPDATE core.tenants SET schema_version=2,require_mfa=true WHERE id=$1", []any{f.tenant}},
		{"INSERT INTO core.tenant_provisioning(tenant_id,state,secret_version) VALUES($1,'ready','synthetic-pin')", []any{f.tenant}},
		{"INSERT INTO core.plans(id,code,name,price_cents,sync_interval_seconds,max_users,history_months) VALUES($1,$2,'Synthetic first-admin plan',1000,180,1,6)", []any{plan, "fa_" + strings.ReplaceAll(plan.String(), "-", "")}},
		{"INSERT INTO core.subscriptions(id,tenant_id,plan_id,status) VALUES($1,$2,$3,'active')", []any{uuid.Must(uuid.NewV7()), f.tenant, plan}},
	} {
		if _, err := f.admin.Exec(ctx, statement.sql, statement.args...); err != nil {
			t.Fatal(err)
		}
	}
	for _, code := range []string{"fixture2", "fixture3"} {
		if _, err := f.admin.Exec(ctx, "INSERT INTO core.stores(id,tenant_id,code,name,status,cnpj) VALUES($1,$2,$3,'Synthetic store','active','00000000000191')", uuid.Must(uuid.NewV7()), f.tenant, code); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		if _, err := f.admin.Exec(ctx, "DELETE FROM core.stores WHERE tenant_id=$1", f.tenant); err != nil {
			t.Error(err)
		}
		var user uuid.UUID
		err := f.admin.QueryRow(ctx, "DELETE FROM auth.first_network_admin_admissions WHERE tenant_id=$1 RETURNING user_id", f.tenant).Scan(&user)
		if err == nil {
			if _, err = f.admin.Exec(ctx, "DELETE FROM auth.users WHERE id=$1", user); err != nil {
				t.Error(err)
			}
		}
		for _, sql := range []string{"DELETE FROM core.subscriptions WHERE tenant_id=$1", "DELETE FROM core.tenant_provisioning WHERE tenant_id=$1"} {
			if _, err := f.admin.Exec(ctx, sql, f.tenant); err != nil {
				t.Error(err)
			}
		}
		if _, err := f.admin.Exec(ctx, "DELETE FROM core.plans WHERE id=$1", plan); err != nil {
			t.Error(err)
		}
	})
	return f
}
func firstAdminBody() auth.FirstAdminInput {
	return auth.FirstAdminInput{Email: uuid.NewString() + "@example.test", Name: "Synthetic network administrator"}
}
func issueFirstAdmin(t *testing.T, f *httpFixture, in auth.FirstAdminInput) auth.FirstAdminReceipt {
	t.Helper()
	r, raw := f.request(t, "POST", "/v1/hq/tenants/"+f.tenant.String()+"/first-admin", in, true)
	if r.StatusCode != 201 {
		t.Fatalf("first admin issue status=%d", r.StatusCode)
	}
	if r.Header.Get("Cache-Control") != "no-store" || len(r.Cookies()) != 0 {
		t.Fatal("cacheable proof or manufactured session")
	}
	var receipt auth.FirstAdminReceipt
	if json.Unmarshal(raw, &receipt) != nil || len(receipt.Token) != 43 || receipt.Revision != in.ExpectedRevision+1 || time.Until(receipt.ExpiresAt) < 71*time.Hour || time.Until(receipt.ExpiresAt) > 72*time.Hour {
		t.Fatal("invalid first admin receipt")
	}
	return receipt
}
func TestFirstAdminHTTPSOneUseRenewalAndMFA(t *testing.T) {
	f := firstAdminFixture(t)
	ctx := context.Background()
	in := firstAdminBody()
	path := "/v1/hq/tenants/" + f.tenant.String() + "/first-admin"
	if r, _ := f.request(t, "POST", path, in, false); r.StatusCode != 403 {
		t.Fatal("CSRF bypass")
	}
	first := issueFirstAdmin(t, f, in)
	if r, raw := f.request(t, "GET", path, nil, false); r.StatusCode != 200 || strings.Contains(string(raw), first.Token) || strings.Contains(string(raw), in.Email) {
		t.Fatal("state reveals proof or identity")
	}
	if r, _ := f.request(t, "POST", path, in, true); r.StatusCode != 409 {
		t.Fatal("stale issuance was repeated")
	}
	in.ExpectedRevision = 1
	second := issueFirstAdmin(t, f, in)
	accept := func(token, password string) int {
		r, _ := f.request(t, "POST", "/v1/auth/first-admin/accept", map[string]string{"token": token, "new_password": password}, true)
		return r.StatusCode
	}
	password := "A synthetic recipient's own password! 2026"
	if accept(first.Token, password) != 400 {
		t.Fatal("superseded proof accepted")
	}
	if r, _ := f.request(t, "POST", "/v1/auth/password/reset", map[string]string{"token": second.Token, "new_password": password}, true); r.StatusCode != 400 {
		t.Fatal("admission accepted as reset")
	}
	if accept(second.Token, "too short") != 400 {
		t.Fatal("password policy bypass")
	}
	var user uuid.UUID
	var hash []byte
	var grants, sessions int
	var invited bool
	if err := f.admin.QueryRow(ctx, "SELECT a.user_id,a.proof_hash,u.status='invited' AND u.password_hash IS NULL FROM auth.first_network_admin_admissions a JOIN auth.users u ON u.id=a.user_id WHERE tenant_id=$1", f.tenant).Scan(&user, &hash, &invited); err != nil || !invited || len(hash) != 32 || string(hash) == second.Token {
		t.Fatal("admission did not reserve a hash-only invited identity")
	}
	if err := f.admin.QueryRow(ctx, "SELECT count(*) FROM auth.user_grants WHERE user_id=$1 AND tenant_id=$2 AND role='network_admin' AND seller_code IS NULL AND store_id IS NULL", user, f.tenant).Scan(&grants); err != nil || grants != 1 {
		t.Fatal("wrong administrator scope")
	}
	statuses := make(chan int, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); statuses <- accept(second.Token, password) }()
	}
	wg.Wait()
	close(statuses)
	successes, rejected := 0, 0
	for status := range statuses {
		if status == 204 {
			successes++
		}
		if status == 400 {
			rejected++
		}
	}
	if successes != 1 || rejected != 1 {
		t.Fatal("acceptance was not atomic single-use")
	}
	if accept(second.Token, password) != 400 {
		t.Fatal("proof replay")
	}
	if err := f.admin.QueryRow(ctx, "SELECT count(*) FROM auth.user_sessions WHERE user_id=$1", user).Scan(&sessions); err != nil || sessions != 0 {
		t.Fatal("acceptance bypassed ordinary login/MFA")
	}
	if r, _ := f.request(t, "POST", path, in, true); r.StatusCode != 409 {
		t.Fatal("active administrator was reissued/adopted")
	}
	r, raw := f.request(t, "POST", "/v1/auth/login", map[string]string{"email": in.Email, "password": password}, true)
	var outcome appcontract.AuthOutcome
	if r.StatusCode != 200 || json.Unmarshal(raw, &outcome) != nil || outcome.Status != appcontract.EnrollmentRequired || outcome.PublicKey == nil {
		t.Fatal("first login did not require real passkey enrollment")
	}
	device := testpasskey.New(t)
	registration := device.Register(t, []byte(*outcome.PublicKey), "http://localhost:5174")
	r, raw = f.request(t, "POST", "/v1/auth/passkey", map[string]string{"response": registration}, true)
	if r.StatusCode != 200 || json.Unmarshal(raw, &outcome) != nil || outcome.Status != appcontract.Authenticated {
		t.Fatal("real recipient passkey enrollment failed")
	}
	r, raw = f.request(t, "GET", "/v1/me", nil, false)
	var identity appcontract.Identity
	if r.StatusCode != 200 || json.Unmarshal(raw, &identity) != nil || identity.UserId != user || identity.TenantId == nil || *identity.TenantId != f.tenant || len(identity.StoreIds) != 3 || len(identity.Grants) != 1 || identity.Grants[0].Role != "network_admin" || identity.Grants[0].SellerCode != nil {
		t.Fatal("administrator did not receive exactly the network scope without seller identity")
	}
	var issued, accepted, platformGrants int
	if err := f.admin.QueryRow(ctx, "SELECT count(*) FILTER(WHERE action='auth.first_admin_issued'),count(*) FILTER(WHERE action='auth.first_admin_accepted') FROM core.audit_log WHERE tenant_id=$1", f.tenant).Scan(&issued, &accepted); err != nil || issued != 2 || accepted != 1 {
		t.Fatal("transactional audit missing")
	}
	if err := f.admin.QueryRow(ctx, "SELECT count(*) FROM auth.user_grants WHERE user_id=$1 AND role='platform_admin' AND tenant_id IS NULL", f.user).Scan(&platformGrants); err != nil || platformGrants != 1 {
		t.Fatal("platform account changed")
	}
}
func TestFirstAdminLivePolicyExpiryAndRecentMFA(t *testing.T) {
	f := firstAdminFixture(t)
	ctx := context.Background()
	in := firstAdminBody()
	path := "/v1/hq/tenants/" + f.tenant.String() + "/first-admin"
	receipt := issueFirstAdmin(t, f, in)
	accept := func() int {
		r, _ := f.request(t, "POST", "/v1/auth/first-admin/accept", map[string]string{"token": receipt.Token, "new_password": "A different synthetic recipient password! 2026"}, true)
		return r.StatusCode
	}
	if _, err := f.admin.Exec(ctx, "UPDATE core.tenants SET status='suspended' WHERE id=$1", f.tenant); err != nil {
		t.Fatal(err)
	}
	if accept() != 400 {
		t.Fatal("suspended network admitted")
	}
	if _, err := f.admin.Exec(ctx, "UPDATE core.tenants SET status='active' WHERE id=$1", f.tenant); err != nil {
		t.Fatal(err)
	}
	if _, err := f.admin.Exec(ctx, "UPDATE core.subscriptions SET status='cancelled' WHERE tenant_id=$1", f.tenant); err != nil {
		t.Fatal(err)
	}
	if accept() != 400 {
		t.Fatal("cancelled subscription admitted")
	}
	if _, err := f.admin.Exec(ctx, "UPDATE core.subscriptions SET status='active' WHERE tenant_id=$1", f.tenant); err != nil {
		t.Fatal(err)
	}
	if _, err := f.admin.Exec(ctx, "UPDATE auth.first_network_admin_admissions SET issued_at=clock_timestamp()-interval '73 hours',expires_at=clock_timestamp()-interval '2 hours' WHERE tenant_id=$1", f.tenant); err != nil {
		t.Fatal(err)
	}
	if accept() != 400 {
		t.Fatal("expired proof accepted")
	}
	if _, err := f.admin.Exec(ctx, "UPDATE auth.user_sessions SET created_at=created_at-interval '16 minutes',expires_at=expires_at-interval '16 minutes' WHERE user_id=$1 AND realm='platform'", f.user); err != nil {
		t.Fatal(err)
	}
	in.ExpectedRevision = 1
	if r, _ := f.request(t, "POST", path, in, true); r.StatusCode != 403 {
		t.Fatal("old MFA session issued proof")
	}
	if _, err := f.admin.Exec(ctx, "DELETE FROM auth.user_grants WHERE user_id=$1", f.user); err != nil {
		t.Fatal(err)
	}
	if r, _ := f.request(t, "GET", path, nil, false); r.StatusCode != 401 {
		t.Fatal("revoked platform session accessed admission")
	}
}
