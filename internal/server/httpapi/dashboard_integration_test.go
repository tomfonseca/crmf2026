//go:build integration

package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/crmf/crmf/internal/server/app"
	"github.com/crmf/crmf/internal/server/auth"
	"github.com/crmf/crmf/internal/server/tenancy"
	"github.com/google/uuid"
)

type dashReadFunc func(context.Context, string, string, uuid.UUID) (app.DashReport, error)

func (f dashReadFunc) Read(c context.Context, from, to string, id uuid.UUID) (app.DashReport, error) {
	return f(c, from, to, id)
}
func TestDashHTTPSLiveScopeAndStrictFilters(t *testing.T) {
	f := newHTTPFixture(t, false)
	calls := 0
	unavailable := false
	backend := dashReadFunc(func(ctx context.Context, from, to string, id uuid.UUID) (app.DashReport, error) {
		calls++
		scope, ok := auth.Principal(ctx)
		if !ok || scope.Realm() != auth.Tenant || scope.UserID() != f.user || scope.TenantID() != f.tenant {
			t.Fatal("untrusted principal supplied to dashboard")
		}
		if unavailable {
			return app.DashReport{}, tenancy.ErrUnavailable
		}
		if id != uuid.Nil && scope.RequireStore(id) != nil {
			return app.DashReport{}, auth.ErrStoreNotFound
		}
		return app.DashReport{UserID: scope.UserID(), From: from, To: to, ProjectionStatus: "unvalidated", Stores: []app.DashStore{}}, nil
	})
	// Retain the real authentication engine, secure cookie jar and TLS transport.
	router, err := NewAuthenticated(nil, slog.New(slog.NewTextHandler(io.Discard, nil)), AuthOptions{Backend: f.engine, Dashboard: backend, Development: true, TenantOrigin: "http://localhost:5174", PlatformOrigin: "http://localhost:5173"})
	if err != nil {
		t.Fatal(err)
	}
	f.server.Close()
	f.server = httptest.NewTLSServer(router)
	t.Cleanup(f.server.Close)
	f.client.Transport = f.server.Client().Transport
	path := "/v1/dash/report?from=2026-01-01&to=2026-01-31"
	if r, _ := f.request(t, "GET", path, nil, false); r.StatusCode != 401 || calls != 0 {
		t.Fatal("anonymous dashboard")
	}
	f.login(t)
	r, body := f.request(t, "GET", path, nil, false)
	if r.StatusCode != 200 || r.Header.Get("Cache-Control") != "no-store" || r.Header.Get("Referrer-Policy") != "no-referrer" || calls != 1 {
		t.Fatal("dashboard headers/auth", r.StatusCode)
	}
	var report app.DashReport
	if json.Unmarshal(body, &report) != nil || report.UserID != f.user || len(report.Stores) != 0 {
		t.Fatal("dashboard contract")
	}
	for _, bad := range []string{path + "&schema=other", path + "&seller=colleague", path + "&from=2026-01-02", path + "&store=", path + "&store=" + uuid.Nil.String(), path + "&store=" + uuid.NewString() + "&store=" + uuid.NewString(), "/v1/dash/report?from=2026-02-30&to=2026-03-01", "/v1/dash/report?from=2026-01-01&to=2027-01-02"} {
		before := calls
		r, _ := f.request(t, "GET", bad, nil, false)
		if r.StatusCode != 400 || calls != before {
			t.Fatal("invalid filter reached backend", bad, r.StatusCode)
		}
	}
	if r, _ := f.request(t, "GET", path, map[string]string{"seller": "colleague"}, false); r.StatusCode != 400 {
		t.Fatal("GET body accepted")
	}
	if r, _ := f.request(t, "GET", path+"&store="+uuid.NewString(), nil, false); r.StatusCode != 404 {
		t.Fatal("foreign store not hidden")
	}
	request, _ := http.NewRequest("GET", f.server.URL+path, nil)
	request.Header.Set("Origin", "http://localhost:5173")
	response, err := f.client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != 403 || response.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("platform origin allowed tenant report")
	}
	unavailable = true
	if r, body := f.request(t, "GET", path, nil, false); r.StatusCode != 503 || json.Valid(body) == false {
		t.Fatal("storage error became empty success", r.StatusCode)
	}
	unavailable = false
	if _, err = f.admin.Exec(context.Background(), "UPDATE core.stores SET status='inactive' WHERE id=$1", f.store); err != nil {
		t.Fatal(err)
	}
	before := calls
	if r, _ := f.request(t, "GET", path, nil, false); r.StatusCode != 403 || calls != before {
		t.Fatal("live store authorization bypassed", r.StatusCode)
	}
	if _, err = f.admin.Exec(context.Background(), "UPDATE core.stores SET status='active' WHERE id=$1", f.store); err != nil {
		t.Fatal(err)
	}
	if _, err = f.admin.Exec(context.Background(), "UPDATE auth.users SET status='disabled' WHERE id=$1", f.user); err != nil {
		t.Fatal(err)
	}
	if r, _ := f.request(t, "GET", path, nil, false); r.StatusCode != 403 || calls != before {
		t.Fatal("disabled identity reached dashboard", r.StatusCode)
	}
}

func TestDashUnconfiguredIsNotEmptySuccess(t *testing.T) {
	f := newHTTPFixture(t, false)
	if r, _ := f.request(t, "GET", "/v1/dash/report?from=2026-01-01&to=2026-01-31", nil, false); r.StatusCode != 503 {
		t.Fatal("unconfigured read model returned success", r.StatusCode)
	}
}

type dashTodayFunc func(context.Context, uuid.UUID) (app.DashToday, error)

func (f dashTodayFunc) Read(c context.Context, id uuid.UUID) (app.DashToday, error) { return f(c, id) }

func TestDashTodayHTTPSScopeFiltersAndErrors(t *testing.T) {
	f := newHTTPFixture(t, false)
	calls := 0
	var failure error
	backend := dashTodayFunc(func(ctx context.Context, id uuid.UUID) (app.DashToday, error) {
		calls++
		scope, ok := auth.Principal(ctx)
		if !ok || scope.Realm() != auth.Tenant || scope.UserID() != f.user || scope.TenantID() != f.tenant {
			t.Fatal("untrusted principal supplied to today")
		}
		if failure != nil {
			return app.DashToday{}, failure
		}
		if id != uuid.Nil && scope.RequireStore(id) != nil {
			return app.DashToday{}, auth.ErrStoreNotFound
		}
		return app.DashToday{Stores: []app.DashTodayStore{}}, nil
	})
	router, err := NewAuthenticated(nil, slog.New(slog.NewTextHandler(io.Discard, nil)), AuthOptions{Backend: f.engine, DashToday: backend, Development: true, TenantOrigin: "http://localhost:5174", PlatformOrigin: "http://localhost:5173"})
	if err != nil {
		t.Fatal(err)
	}
	f.server.Close()
	f.server = httptest.NewTLSServer(router)
	t.Cleanup(f.server.Close)
	f.client.Transport = f.server.Client().Transport
	path := "/v1/dash/today"
	if r, _ := f.request(t, "GET", path, nil, false); r.StatusCode != 401 || calls != 0 {
		t.Fatal("anonymous today")
	}
	f.login(t)
	r, body := f.request(t, "GET", path, nil, false)
	var out app.DashToday
	if r.StatusCode != 200 || r.Header.Get("Cache-Control") != "no-store" || calls != 1 || json.Unmarshal(body, &out) != nil || out.Realtime || out.Stores == nil {
		t.Fatal("today headers/auth", r.StatusCode, string(body))
	}
	for _, bad := range []string{path + "?from=2026-01-01", path + "?store=", path + "?store=" + uuid.Nil.String(), path + "?store=x", path + "?store=" + uuid.NewString() + "&store=" + uuid.NewString(), path + "?seller=colleague"} {
		before := calls
		if r, _ := f.request(t, "GET", bad, nil, false); r.StatusCode != 400 || calls != before {
			t.Fatal("invalid filter reached backend", bad, r.StatusCode)
		}
	}
	if r, _ := f.request(t, "GET", path, map[string]string{"seller": "colleague"}, false); r.StatusCode != 400 {
		t.Fatal("GET body accepted")
	}
	if r, _ := f.request(t, "GET", path+"?store="+uuid.NewString(), nil, false); r.StatusCode != 404 {
		t.Fatal("foreign store not hidden")
	}
	for err, status := range map[error]int{app.ErrModuleNotInPlan: 403, app.ErrPlanUnavailable: 503, tenancy.ErrUnavailable: 503} {
		failure = err
		if r, body := f.request(t, "GET", path, nil, false); r.StatusCode != status || !json.Valid(body) {
			t.Fatal("error mapping", err, r.StatusCode)
		}
	}
}

func TestDashTodayUnconfiguredIsNotEmptySuccess(t *testing.T) {
	f := newHTTPFixture(t, false)
	if r, _ := f.request(t, "GET", "/v1/dash/today", nil, false); r.StatusCode != 503 {
		t.Fatal("unconfigured read model returned success", r.StatusCode)
	}
}
