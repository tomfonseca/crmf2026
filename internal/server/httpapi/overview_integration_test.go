//go:build integration

package httpapi

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http/httptest"
	"testing"

	"github.com/crmf/crmf/internal/server/app"
	"github.com/crmf/crmf/internal/server/auth"
	"github.com/google/uuid"
)

type overviewReadFunc func(context.Context, string, string, []uuid.UUID) (app.Overview, error)

func (f overviewReadFunc) Read(c context.Context, from, to string, ids []uuid.UUID) (app.Overview, error) {
	return f(c, from, to, ids)
}
func TestOverviewHTTPSStrictFiltersAndErrors(t *testing.T) {
	f := newHTTPFixture(t, false)
	calls := 0
	var failure error
	backend := overviewReadFunc(func(ctx context.Context, from, to string, ids []uuid.UUID) (app.Overview, error) {
		calls++
		p, ok := auth.Principal(ctx)
		if !ok || p.UserID() != f.user || p.TenantID() != f.tenant {
			t.Fatal("untrusted overview principal")
		}
		if failure != nil {
			return app.Overview{}, failure
		}
		for _, id := range ids {
			if p.RequireStore(id) != nil {
				return app.Overview{}, auth.ErrStoreNotFound
			}
		}
		return app.Overview{From: from, To: to}, nil
	})
	router, e := NewAuthenticated(nil, slog.New(slog.NewTextHandler(io.Discard, nil)), AuthOptions{Backend: f.engine, Overview: backend, Development: true, TenantOrigin: "http://localhost:5174", PlatformOrigin: "http://localhost:5173"})
	if e != nil {
		t.Fatal(e)
	}
	f.server.Close()
	f.server = httptest.NewTLSServer(router)
	t.Cleanup(f.server.Close)
	f.client.Transport = f.server.Client().Transport
	path := "/v1/dash/overview?from=2026-11-01&to=2026-11-30"
	if r, _ := f.request(t, "GET", path, nil, false); r.StatusCode != 401 || calls != 0 {
		t.Fatal("anonymous overview")
	}
	f.login(t)
	if r, _ := f.request(t, "GET", path, nil, false); r.StatusCode != 200 || r.Header.Get("Cache-Control") != "no-store" || r.Header.Get("Referrer-Policy") != "no-referrer" {
		t.Fatal("overview headers", r.StatusCode)
	}
	for _, bad := range []string{path + "&schema=other", path + "&seller=other", path + "&stores=", path + "&stores=" + uuid.Nil.String(), path + "&stores=" + f.store.String() + "," + f.store.String(), path + "&stores=" + f.store.String() + "&stores=" + f.store.String(), path + "&to=2026-11-29", "/v1/dash/overview?from=2026-11-01&to=2026-12-01"} {
		before := calls
		if r, _ := f.request(t, "GET", bad, nil, false); r.StatusCode != 400 || calls != before {
			t.Fatal("invalid filter", bad, r.StatusCode)
		}
	}
	if r, _ := f.request(t, "GET", path, map[string]string{"stores": "other"}, false); r.StatusCode != 400 {
		t.Fatal("GET body accepted")
	}
	if r, _ := f.request(t, "GET", path+"&stores="+uuid.NewString(), nil, false); r.StatusCode != 404 {
		t.Fatal("foreign store", r.StatusCode)
	}
	for _, v := range []struct {
		err    error
		status int
	}{{auth.ErrForbidden, 403}, {app.ErrModuleNotInPlan, 403}, {app.ErrPlanUnavailable, 503}, {errors.New("synthetic storage failure"), 503}} {
		failure = v.err
		if r, _ := f.request(t, "GET", path, nil, false); r.StatusCode != v.status {
			t.Fatal("error conversion", r.StatusCode, v.status)
		}
	}
}
