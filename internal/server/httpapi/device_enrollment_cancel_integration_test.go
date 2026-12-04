//go:build integration

package httpapi

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"github.com/crmf/crmf/internal/server/auth"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/server/app"
	"github.com/crmf/crmf/internal/server/deviceauth"
	"github.com/crmf/crmf/internal/shared/deviceproof"
	"github.com/crmf/crmf/internal/testpasskey"
	"github.com/google/uuid"
)

// Invoked by the marker-guarded enrollment harness using its real platform
// cookie, application role, immutable registry and signature-based Pair service.
func exerciseEnrollmentCancellation(t *testing.T, f *httpFixture, receipt app.DeviceEnrollmentReceipt, service *deviceauth.Service, passkey *testpasskey.Authenticator) {
	t.Helper()
	ctx := context.Background()
	path := "/v1/hq/stores/" + f.store.String() + "/enrollments/" + receipt.Device.ID.String()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, e := f.admin.Exec(ctx, sql, args...); e != nil {
			t.Fatal(e)
		}
	}
	// The backend is not allowed to mutate on failed authorization or invalid transport.
	if r, _ := f.request(t, "DELETE", path, nil, false); r.StatusCode != 403 {
		t.Fatal("CSRF bypass", r.StatusCode)
	}
	for _, tt := range []struct {
		path string
		body any
		want int
	}{{path, map[string]string{"status": "cancelled"}, 400}, {path + "?x=1", nil, 400}, {path + "?", nil, 400}, {"/v1/hq/stores/" + uuid.NewString() + "/enrollments/" + receipt.Device.ID.String(), nil, 404}, {"/v1/hq/stores/" + f.store.String() + "/enrollments/" + uuid.NewString(), nil, 404}} {
		if r, _ := f.request(t, "DELETE", tt.path, tt.body, true); r.StatusCode != tt.want {
			t.Fatal("unsafe cancellation input", r.StatusCode, tt.want)
		}
	}
	// Support can read but not cancel; tenant/anonymous cookies cannot discover it.
	catalogPlatform(t, f, "platform_support", passkey)
	if r, b := f.request(t, "DELETE", path, nil, true); r.StatusCode != 403 || strings.Contains(string(b), `"conflict"`) {
		t.Fatal("support cancelled enrollment", r.StatusCode)
	}
	catalogPlatform(t, f, "platform_admin", passkey)
	u, _ := url.Parse(f.server.URL)
	saved := f.client.Jar.Cookies(u)
	restore := func() {
		for _, c := range saved {
			f.client.Jar.SetCookies(u, []*http.Cookie{{Name: c.Name, Value: c.Value, Path: "/", Secure: true, HttpOnly: true}})
		}
	}
	for _, anonymous := range []bool{false, true} {
		names := []string{cookieName(auth.Platform, false)}
		if anonymous {
			names = append(names, cookieName(auth.Tenant, false))
		}
		for _, name := range names {
			f.client.Jar.SetCookies(u, []*http.Cookie{{Name: name, Value: "", Path: "/", MaxAge: -1}})
		}
		r, b := f.request(t, "DELETE", path, nil, true)
		restore()
		if r.StatusCode != 401 || strings.Contains(string(b), `"conflict"`) {
			t.Fatal("non-platform cancelled enrollment", r.StatusCode)
		}
	}
	// An audit failure must roll back BOTH status and pairing revocation.
	func() {
		exec("ALTER TABLE core.audit_log ADD CONSTRAINT f5d_audit_fixture CHECK(action<>'hq.device_enrollment_cancelled') NOT VALID")
		defer exec("ALTER TABLE core.audit_log DROP CONSTRAINT f5d_audit_fixture")
		if r, b := f.request(t, "DELETE", path, nil, true); r.StatusCode != 503 || strings.Contains(string(b), `"conflict"`) {
			t.Fatal("audit failure not atomic", r.StatusCode)
		}
		var unchanged bool
		if e := f.admin.QueryRow(ctx, "SELECT e.status='pending' AND c.revoked_at IS NULL FROM core.device_enrollments e JOIN core.pairing_codes c ON c.id=e.pairing_id WHERE e.id=$1", receipt.Device.ID).Scan(&unchanged); e != nil || !unchanged {
			t.Fatal("failed audit left partial state", e)
		}
	}()
	// Security cleanup must work even when billing/store policy is suspended.
	exec("UPDATE core.tenants SET status='suspended' WHERE id=$1", f.tenant)
	exec("UPDATE core.stores SET status='inactive' WHERE id=$1", f.store)
	codes := make(chan int, 4)
	for range 4 {
		go func() { r, _ := f.request(t, "DELETE", path, nil, true); codes <- r.StatusCode }()
	}
	for range 4 {
		if status := <-codes; status != 204 {
			t.Fatal("idempotent cancellation race", status)
		}
	}
	exec("UPDATE core.tenants SET status='active' WHERE id=$1", f.tenant)
	exec("UPDATE core.stores SET status='active' WHERE id=$1", f.store)
	var status string
	var revoked time.Time
	var audits int
	if e := f.admin.QueryRow(ctx, "SELECT e.status,c.revoked_at,(SELECT count(*) FROM core.audit_log WHERE target=e.id::text AND action='hq.device_enrollment_cancelled') FROM core.device_enrollments e JOIN core.pairing_codes c ON c.id=e.pairing_id WHERE e.id=$1", receipt.Device.ID).Scan(&status, &revoked, &audits); e != nil || status != "cancelled" || revoked.IsZero() || audits != 1 {
		t.Fatal("cancellation not durable/audited once", e, audits)
	}
	if r, b := f.request(t, "GET", path+"/profile", nil, false); r.StatusCode != 404 || strings.Contains(string(b), receipt.Code) {
		t.Fatal("cancelled profile available")
	}
	if r, b := f.request(t, "GET", path+"/pairing", nil, false); r.StatusCode != 404 || strings.Contains(string(b), receipt.Code) {
		t.Fatal("cancelled pairing available")
	}
	public, private, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = service.Pair(ctx, f.ip, receipt.Code, public, ed25519.Sign(private, deviceproof.PairMessage(receipt.Code, public))); !errors.Is(e, deviceauth.ErrDenied) {
		t.Fatal("cancelled code usable", e)
	}
	r, b := f.request(t, "GET", "/v1/hq/stores/"+f.store.String()+"/enrollments", nil, false)
	var page app.DeviceRegistrationPage
	if r.StatusCode != 200 || json.Unmarshal(b, &page) != nil {
		t.Fatal("history unavailable")
	}
	found := false
	for _, d := range page.Items {
		if d.ID == receipt.Device.ID {
			found = d.Status == "cancelled"
		}
	}
	if !found {
		t.Fatal("cancellation erased history")
	}
	// Already paired, even when revoked, is a generic conflict with no owner metadata.
	var paired uuid.UUID
	if e := f.admin.QueryRow(ctx, "SELECT id FROM core.device_enrollments WHERE store_id=$1 AND status='paired' LIMIT 1", f.store).Scan(&paired); e != nil {
		t.Fatal(e)
	}
	pairedPath := "/v1/hq/stores/" + f.store.String() + "/enrollments/" + paired.String()
	if r, b := f.request(t, "DELETE", pairedPath, nil, true); r.StatusCode != 409 || strings.Contains(string(b), `"conflict"`) {
		t.Fatal("paired enrollment cancelled", r.StatusCode)
	}
}

func exerciseEnrollmentCancelPairRace(t *testing.T, f *httpFixture, receipt app.DeviceEnrollmentReceipt, service *deviceauth.Service) {
	t.Helper()
	ctx := context.Background()
	path := "/v1/hq/stores/" + f.store.String() + "/enrollments/" + receipt.Device.ID.String()
	public, private, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	start := make(chan struct{})
	pair := make(chan error, 1)
	cancel := make(chan int, 1)
	go func() {
		<-start
		_, err := service.Pair(ctx, f.ip, receipt.Code, public, ed25519.Sign(private, deviceproof.PairMessage(receipt.Code, public)))
		pair <- err
	}()
	go func() { <-start; r, _ := f.request(t, "DELETE", path, nil, true); cancel <- r.StatusCode }()
	close(start)
	pairErr, cancelStatus := <-pair, <-cancel
	if !(pairErr == nil && cancelStatus == 409 || errors.Is(pairErr, deviceauth.ErrDenied) && cancelStatus == 204) {
		t.Fatal("pair/cancel race has no exclusive winner", pairErr, cancelStatus)
	}
	var status string
	var used, revoked bool
	var devices, audits int
	if e := f.admin.QueryRow(ctx, "SELECT e.status,c.used_at IS NOT NULL,c.revoked_at IS NOT NULL,(SELECT count(*) FROM core.devices WHERE id=e.id),(SELECT count(*) FROM core.audit_log WHERE target=e.id::text AND action='hq.device_enrollment_cancelled') FROM core.device_enrollments e JOIN core.pairing_codes c ON c.id=e.pairing_id WHERE e.id=$1", receipt.Device.ID).Scan(&status, &used, &revoked, &devices, &audits); e != nil {
		t.Fatal(e)
	}
	if cancelStatus == 204 {
		if status != "cancelled" || used || !revoked || devices != 0 || audits != 1 {
			t.Fatal("cancellation winner left paired state")
		}
	} else {
		if status != "paired" || !used || revoked || devices != 1 || audits != 0 {
			t.Fatal("pairing winner left cancelled state")
		}
	}
}
