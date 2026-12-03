//go:build integration

package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/server/auth"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func invitationFixture(t *testing.T, maxUsers any) *httpFixture {
	t.Helper()
	// Constructor validation does not contact Mailpit; creation only queues mail.
	f := newHTTPFixture(t, false, "http://localhost:18025")
	directoryRole(t, f, "network_admin")
	plan := uuid.Must(uuid.NewV7())
	if _, err := f.admin.Exec(context.Background(), "INSERT INTO core.plans(id,code,name,price_cents,sync_interval_seconds,max_users,history_months) VALUES($1,$2,'Synthetic invitation plan',0,180,$3,6)", plan, "p_"+strings.ReplaceAll(plan.String(), "-", ""), maxUsers); err != nil {
		t.Fatal(err)
	}
	if _, err := f.admin.Exec(context.Background(), "INSERT INTO core.subscriptions(id,tenant_id,plan_id,status) VALUES($1,$2,$3,'active')", uuid.Must(uuid.NewV7()), f.tenant, plan); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := f.admin.Exec(context.Background(), "DELETE FROM core.subscriptions WHERE tenant_id=$1", f.tenant); err != nil {
			t.Error(err)
		}
		if _, err := f.admin.Exec(context.Background(), "DELETE FROM core.plans WHERE id=$1", plan); err != nil {
			t.Error(err)
		}
	})
	f.login(t)
	return f
}
func inviteBody(email string, store uuid.UUID) auth.InviteInput {
	return auth.InviteInput{Email: email, Name: "Synthetic invited user", Grants: []auth.NetworkUserGrant{{Role: "store_manager", StoreID: &store}}}
}
func cleanInvitations(t *testing.T, f *httpFixture, emails []string) {
	t.Helper()
	t.Cleanup(func() {
		if _, err := f.admin.Exec(context.Background(), "DELETE FROM auth.users WHERE email::text=ANY($1::text[])", emails); err != nil {
			t.Error("clean invited fixtures")
		}
	})
}
func TestNetworkInvitationCreationIsAtomicAndSecretFree(t *testing.T) {
	f := invitationFixture(t, 10)
	email := uuid.Must(uuid.NewV7()).String() + "@example.invalid"
	cleanInvitations(t, f, []string{email})
	input := inviteBody(email, f.store)
	if r, _ := f.request(t, "POST", "/v1/users", input, false); r.StatusCode != 403 {
		t.Fatal("invitation CSRF bypass")
	}
	r, body := f.request(t, "POST", "/v1/users", input, true)
	if r.StatusCode != 201 {
		t.Fatalf("create %d %s", r.StatusCode, body)
	}
	if r.Header.Get("Cache-Control") != "no-store" || len(r.Cookies()) != 0 {
		t.Fatal("created session or cacheable invitation")
	}
	var receipt auth.InviteReceipt
	if err := json.Unmarshal(body, &receipt); err != nil || receipt.UserID == uuid.Nil || receipt.DeliveryStatus != "pending" || time.Until(receipt.ExpiresAt) < 71*time.Hour || time.Until(receipt.ExpiresAt) > 72*time.Hour {
		t.Fatal("wrong receipt")
	}
	for _, secret := range []string{"token", "password", "challenge", "recipient", email} {
		if bytes.Contains(body, []byte(secret)) {
			t.Fatal("secret in receipt")
		}
	}
	var status string
	var password *string
	var tokens, grants, deliveries, audits int
	var hash, payload []byte
	var lifetime int64
	err := f.admin.QueryRow(context.Background(), "SELECT status,password_hash FROM auth.users WHERE id=$1", receipt.UserID).Scan(&status, &password)
	if err != nil || status != "invited" || password != nil {
		t.Fatal("created active identity/password")
	}
	if err = f.admin.QueryRow(context.Background(), "SELECT count(*) FROM auth.user_grants WHERE user_id=$1 AND tenant_id=$2", receipt.UserID, f.tenant).Scan(&grants); err != nil || grants != 1 {
		t.Fatal("grant missing")
	}
	if err = f.admin.QueryRow(context.Background(), "SELECT count(*) FROM auth.user_tokens WHERE user_id=$1 AND kind='invite' AND realm='tenant' AND used_at IS NULL", receipt.UserID).Scan(&tokens); err != nil || tokens != 1 {
		t.Fatal("token missing")
	}
	if err = f.admin.QueryRow(context.Background(), "SELECT token_hash,extract(epoch FROM expires_at-created_at)::bigint FROM auth.user_tokens WHERE user_id=$1", receipt.UserID).Scan(&hash, &lifetime); err != nil || len(hash) != 32 || lifetime != 259200 {
		t.Fatal("proof hash/TTL")
	}
	if err = f.admin.QueryRow(context.Background(), "SELECT count(*) FROM auth.invitation_deliveries WHERE user_id=$1 AND state='pending'", receipt.UserID).Scan(&deliveries); err != nil || deliveries != 1 {
		t.Fatal("delivery missing")
	}
	if err = f.admin.QueryRow(context.Background(), "SELECT payload_enc FROM auth.invitation_deliveries WHERE user_id=$1", receipt.UserID).Scan(&payload); err != nil || len(payload) == 0 || bytes.Contains(payload, []byte(email)) {
		t.Fatal("plaintext delivery")
	}
	if err = f.admin.QueryRow(context.Background(), "SELECT count(*) FROM core.audit_log WHERE actor_user_id=$1 AND target=$2 AND action='auth.invitation_created'", f.user, receipt.UserID.String()).Scan(&audits); err != nil || audits != 1 {
		t.Fatal("audit missing")
	}
	if r, _ := f.request(t, "POST", "/v1/users", input, true); r.StatusCode != 409 {
		t.Fatal("duplicate silently adopted")
	}
	if r, _ := f.request(t, "POST", "/v1/auth/login", map[string]string{"email": email, "password": oldAccountPassword}, true); r.StatusCode != 401 {
		t.Fatal("unaccepted invitation logged in")
	}
}
func TestNetworkInvitationRejectsEscalationAndRollsBack(t *testing.T) {
	f := invitationFixture(t, 10)
	foreign := newHTTPFixture(t, false)
	emails := []string{}
	for i := 0; i < 7; i++ {
		emails = append(emails, uuid.Must(uuid.NewV7()).String()+"@example.invalid")
	}
	cleanInvitations(t, f, emails)
	cases := []auth.InviteInput{
		inviteBody(emails[0], foreign.store),
		{Email: emails[1], Name: "Synthetic", Grants: []auth.NetworkUserGrant{{Role: "platform_admin"}}},
		{Email: emails[2], Name: "Synthetic", Grants: []auth.NetworkUserGrant{{Role: "platform_support"}}},
		{Email: emails[3], Name: "Synthetic", Grants: []auth.NetworkUserGrant{{Role: "employee", StoreID: &f.store}}},
		{Email: emails[4], Name: "Synthetic", Grants: []auth.NetworkUserGrant{{Role: "store_manager", StoreID: &f.store}, {Role: "store_manager", StoreID: &f.store}}},
		{Email: emails[5], Name: "Synthetic", Grants: []auth.NetworkUserGrant{{Role: "network_admin", StoreID: &f.store}}},
		{Email: emails[6], Name: "Synthetic", Grants: []auth.NetworkUserGrant{{Role: "network_admin"}, {Role: "store_manager", StoreID: &f.store}}},
		inviteBody("not-disposable@example.invalid", f.store),
	}
	for _, in := range cases {
		if r, b := f.request(t, "POST", "/v1/users", in, true); r.StatusCode != 400 {
			t.Fatalf("bad grant accepted %d %s", r.StatusCode, b)
		}
	}
	var count int
	if err := f.admin.QueryRow(context.Background(), "SELECT count(*) FROM auth.users WHERE email::text=ANY($1::text[])", emails).Scan(&count); err != nil || count != 0 {
		t.Fatal("partial identity committed")
	}
	for _, role := range []string{"store_manager", "employee"} {
		directoryRole(t, f, role)
		f.login(t)
		if r, _ := f.request(t, "POST", "/v1/users", inviteBody(emails[0], f.store), true); r.StatusCode != 403 {
			t.Fatal("unprivileged invitation", role, r.StatusCode)
		}
	}
}
func TestNetworkInvitationConcurrentQuota(t *testing.T) {
	f := invitationFixture(t, 3) // Two administrators consume two places.
	peer := newHTTPFixture(t, false, "http://localhost:18025")
	if _, err := peer.admin.Exec(context.Background(), "UPDATE auth.user_grants SET role='network_admin',tenant_id=$2,store_id=NULL,seller_code=NULL WHERE user_id=$1", peer.user, f.tenant); err != nil {
		t.Fatal(err)
	}
	peer.login(t)
	emails := make([]string, 4)
	for i := range emails {
		emails[i] = uuid.Must(uuid.NewV7()).String() + "@example.invalid"
	}
	cleanInvitations(t, f, emails)
	var wg sync.WaitGroup
	codes := make(chan int, 4)
	for index, email := range emails {
		actor := f
		if index%2 == 1 {
			actor = peer
		}
		wg.Add(1)
		go func(email string, actor *httpFixture) {
			defer wg.Done()
			raw, _ := json.Marshal(inviteBody(email, f.store))
			req, _ := http.NewRequest("POST", actor.server.URL+"/v1/users", bytes.NewReader(raw))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Origin", "http://localhost:5174")
			req.Header.Set("X-CRMF-Request", "1")
			res, err := actor.client.Do(req)
			if err != nil {
				codes <- 0
				return
			}
			_, _ = io.Copy(io.Discard, res.Body)
			_ = res.Body.Close()
			codes <- res.StatusCode
		}(email, actor)
	}
	wg.Wait()
	close(codes)
	successes, limits := 0, 0
	for code := range codes {
		switch code {
		case 201:
			successes++
		case 409:
			limits++
		default:
			t.Errorf("unexpected concurrent admission %d", code)
		}
	}
	if successes != 1 || limits != 3 {
		t.Fatal("non-atomic quota", successes, limits)
	}
	var count int
	if err := f.admin.QueryRow(context.Background(), "SELECT count(DISTINCT user_id) FROM auth.user_grants WHERE tenant_id=$1", f.tenant).Scan(&count); err != nil || count != 3 {
		t.Fatal("quota exceeded")
	}
	// Disabled identities still consume quota; there is no invite-disable bypass.
	if _, err := f.admin.Exec(context.Background(), "UPDATE auth.users SET status='disabled' WHERE email::text=ANY($1::text[])", emails); err != nil {
		t.Fatal(err)
	}
	if r, b := f.request(t, "POST", "/v1/users", inviteBody(emails[0], f.store), true); r.StatusCode != 409 || !bytes.Contains(b, []byte("plan_limit")) {
		t.Fatal("disabled identity freed quota")
	}
	// A null override explicitly makes the quota unlimited.
	if _, err := f.admin.Exec(context.Background(), `UPDATE core.subscriptions SET overrides='{"max_users":null}' WHERE tenant_id=$1`, f.tenant); err != nil {
		t.Fatal(err)
	}
	for _, email := range emails {
		if r, _ := f.request(t, "POST", "/v1/users", inviteBody(email, f.store), true); r.StatusCode != 201 && r.StatusCode != 409 {
			t.Fatal("null quota rejected")
		}
	}
	if err := f.admin.QueryRow(context.Background(), "SELECT count(DISTINCT user_id) FROM auth.user_grants WHERE tenant_id=$1", f.tenant).Scan(&count); err != nil || count != 6 {
		t.Fatal("null quota did not admit remaining identities", count)
	}
}
func TestInvitationPolicyInvalidFailsClosedAndRoleStaysRestricted(t *testing.T) {
	f := invitationFixture(t, nil)
	email := uuid.Must(uuid.NewV7()).String() + "@example.invalid"
	cleanInvitations(t, f, []string{email})
	if _, err := f.admin.Exec(context.Background(), `UPDATE core.subscriptions SET overrides='{"unexpected":1}' WHERE tenant_id=$1`, f.tenant); err != nil {
		t.Fatal(err)
	}
	if r, _ := f.request(t, "POST", "/v1/users", inviteBody(email, f.store), true); r.StatusCode != 503 {
		t.Fatal("invalid policy admitted identity")
	}
	// The new capability locks policy but cannot alter commercial metadata.
	conn, err := pgx.Connect(context.Background(), "postgres://crmf_auth:crmf_local_auth_only@localhost:55432/crmf_control?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(context.Background()) }()
	for _, query := range []string{fmt.Sprintf("UPDATE core.tenants SET status='active' WHERE id='%s'", f.tenant), fmt.Sprintf("UPDATE core.subscriptions SET status='active' WHERE tenant_id='%s'", f.tenant), "SELECT gateway_customer_id FROM core.subscriptions LIMIT 1"} {
		if _, err := conn.Exec(context.Background(), query); err == nil || !strings.Contains(err.Error(), "42501") {
			t.Fatal("auth role gained commercial write/billing access")
		}
	}
}
