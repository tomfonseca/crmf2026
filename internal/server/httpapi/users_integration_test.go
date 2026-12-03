//go:build integration

package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"github.com/crmf/crmf/internal/server/httpapi/appcontract"
	"github.com/crmf/crmf/internal/testpasskey"
	"github.com/google/uuid"
)

func directoryRole(t *testing.T, f *httpFixture, role string) {
	t.Helper()
	var store any = f.store
	var seller any
	if role == "network_admin" || role == "platform_admin" || role == "platform_support" {
		store = nil
	}
	if role == "employee" {
		seller = "fixture"
	}
	var tenant any = f.tenant
	if role == "platform_admin" || role == "platform_support" {
		tenant = nil
	}
	if _, err := f.admin.Exec(context.Background(), "UPDATE auth.user_grants SET role=$2,tenant_id=$3,store_id=$4,seller_code=$5 WHERE user_id=$1", f.user, role, tenant, store, seller); err != nil {
		t.Fatal(err)
	}
}
func TestNetworkUsersHTTPSIsolationAndLiveAuthorization(t *testing.T) {
	f := newHTTPFixture(t, false)
	if r, _ := f.request(t, "GET", "/v1/users", nil, false); r.StatusCode != 401 {
		t.Fatal("anonymous directory")
	}
	for _, role := range []string{"employee", "store_manager"} {
		directoryRole(t, f, role)
		f.login(t)
		if r, _ := f.request(t, "GET", "/v1/users", nil, false); r.StatusCode != 403 {
			t.Fatal("non-admin directory", role, r.StatusCode)
		}
	}
	directoryRole(t, f, "network_admin")
	f.login(t)
	other := newHTTPFixture(t, false)
	var ids []uuid.UUID
	t.Cleanup(func() {
		if _, err := f.admin.Exec(context.Background(), "DELETE FROM auth.users WHERE id=ANY($1::uuid[])", ids); err != nil {
			t.Error("clean directory fixtures")
		}
	})
	for i := 0; i < 101; i++ {
		id := uuid.Must(uuid.NewV7())
		ids = append(ids, id)
		status := "invited"
		if i == 0 {
			status = "disabled"
		}
		if _, err := f.admin.Exec(context.Background(), "INSERT INTO auth.users(id,email,name,status) VALUES($1,$2,$3,$4)", id, id.String()+"@example.invalid", fmt.Sprintf("Synthetic directory %d", i), status); err != nil {
			t.Fatal(err)
		}
		if _, err := f.admin.Exec(context.Background(), "INSERT INTO auth.user_grants(id,user_id,role,tenant_id,store_id) VALUES($1,$2,'store_manager',$3,$4)", uuid.Must(uuid.NewV7()), id, f.tenant, f.store); err != nil {
			t.Fatal(err)
		}
	}
	// Multiple grants do not duplicate directory entries.
	if _, err := f.admin.Exec(context.Background(), "INSERT INTO auth.user_grants(id,user_id,role,tenant_id,store_id,seller_code) VALUES($1,$2,'employee',$3,$4,'synthetic')", uuid.Must(uuid.NewV7()), ids[1], f.tenant, f.store); err != nil {
		t.Fatal(err)
	}
	seen := map[uuid.UUID]bool{}
	path := "/v1/users"
	for pageNumber := 0; pageNumber < 2; pageNumber++ {
		r, body := f.request(t, "GET", path, nil, false)
		if r.StatusCode != 200 || r.Header.Get("Cache-Control") != "no-store" || r.Header.Get("Referrer-Policy") != "no-referrer" {
			t.Fatalf("directory status/headers %d", r.StatusCode)
		}
		for _, secret := range []string{"password", "token", "credential", "locked_until", "failed_logins", "mfa_secret", other.user.String(), other.tenant.String()} {
			if bytes.Contains(body, []byte(secret)) {
				t.Fatal("directory leaked private or foreign data", secret)
			}
		}
		var page appcontract.NetworkUserPage
		if err := json.Unmarshal(body, &page); err != nil {
			t.Fatal(err)
		}
		want := 100
		if pageNumber == 1 {
			want = 2
		}
		if len(page.Items) != want {
			t.Fatalf("page size %d != %d", len(page.Items), want)
		}
		for _, u := range page.Items {
			if seen[u.Id] || len(u.Grants) == 0 {
				t.Fatal("duplicate or missing grants")
			}
			seen[u.Id] = true
		}
		if pageNumber == 0 {
			if page.NextCursor == nil {
				t.Fatal("missing cursor")
			}
			path = "/v1/users?after=" + page.NextCursor.String()
		} else if page.NextCursor != nil {
			t.Fatal("invented next page")
		}
	}
	if len(seen) != 102 || !seen[f.user] {
		t.Fatal("wrong directory membership")
	}
	for _, p := range []string{"/v1/users?tenant_id=" + other.tenant.String(), "/v1/users?after=", "/v1/users?after=bad", "/v1/users?after=" + uuid.Nil.String(), "/v1/users?after=" + ids[0].String() + "&after=" + ids[1].String()} {
		if r, _ := f.request(t, "GET", p, nil, false); r.StatusCode != 400 {
			t.Fatal("selector/invalid cursor accepted", r.StatusCode)
		}
	}
	for _, tc := range []struct {
		header, value string
		status        int
	}{{"Origin", "http://localhost:5173", 403}, {"Authorization", "Bearer unsupported", 400}, {"Content-Encoding", "gzip", 400}} {
		req, _ := http.NewRequest("GET", f.server.URL+"/v1/users", nil)
		req.Header.Set(tc.header, tc.value)
		r, err := f.client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = r.Body.Close()
		if r.StatusCode != tc.status {
			t.Fatal("request guard", tc.header, r.StatusCode)
		}
	}
	if r, _ := f.request(t, "GET", "/v1/users", map[string]string{"tenant_id": other.tenant.String()}, false); r.StatusCode != 400 {
		t.Fatal("GET body accepted")
	}
	// A committed grant change invalidates the directory session immediately.
	directoryRole(t, f, "employee")
	if r, _ := f.request(t, "GET", "/v1/users", nil, false); r.StatusCode != 401 {
		t.Fatal("stale admin retained directory")
	}
	f.login(t)
	if r, _ := f.request(t, "GET", "/v1/users", nil, false); r.StatusCode != 403 {
		t.Fatal("fresh employee retained directory")
	}
}
func TestNetworkUsersSuspensionAndPlatformRealm(t *testing.T) {
	f := newHTTPFixture(t, false)
	directoryRole(t, f, "network_admin")
	f.login(t)
	if _, err := f.admin.Exec(context.Background(), "UPDATE core.tenants SET status='suspended' WHERE id=$1", f.tenant); err != nil {
		t.Fatal(err)
	}
	if r, _ := f.request(t, "GET", "/v1/users", nil, false); r.StatusCode != 403 {
		t.Fatal("suspended directory")
	}
	// Valid QG sessions cannot authorize a customer directory, even if their
	// cookie value is deliberately presented under the customer cookie name.
	for _, role := range []string{"platform_admin", "platform_support"} {
		p := newHTTPFixture(t, false)
		directoryRole(t, p, role)
		r, body := p.request(t, "POST", "/v1/hq/auth/login", map[string]string{"email": p.user.String() + "@example.invalid", "password": oldAccountPassword}, true)
		var pending appcontract.AuthOutcome
		if err := json.Unmarshal(body, &pending); err != nil || r.StatusCode != 200 || pending.PublicKey == nil {
			t.Fatal("platform login fixture")
		}
		device := testpasskey.New(t)
		if r, _ := p.request(t, "POST", "/v1/hq/auth/passkey", map[string]string{"response": device.Register(t, []byte(*pending.PublicKey), "http://localhost:5173")}, true); r.StatusCode != 200 {
			t.Fatal("platform enrollment fixture")
		}
		if r, _ := p.request(t, "GET", "/v1/hq/me", nil, false); r.StatusCode != 200 {
			t.Fatal("platform session fixture")
		}
		if r, _ := p.request(t, "GET", "/v1/users", nil, false); r.StatusCode != 401 {
			t.Fatal("platform crossed realm")
		}
		req, _ := http.NewRequest("GET", p.server.URL+"/v1/users", nil)
		u, _ := url.Parse(p.server.URL)
		for _, c := range p.client.Jar.Cookies(u) {
			if c.Name == "__Host-crmf_platform" {
				req.AddCookie(&http.Cookie{Name: "__Host-crmf_tenant", Value: c.Value})
			}
		}
		response, err := p.server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
		if response.StatusCode != 401 {
			t.Fatal("renamed platform cookie crossed realm")
		}
	}
}
