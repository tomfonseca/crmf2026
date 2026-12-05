//go:build integration

package integration

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/server/app"
	"github.com/crmf/crmf/internal/server/auth"
	"github.com/crmf/crmf/internal/server/httpapi"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// A real secure cookie resolves the disposable database session created by the
// parent fixture. HTTP, authorization, tenant pooling and SQL are not mocked.
// Password/WebAuthn ceremonies have their own actual cryptographic tests.
func assertDashboardHTTPS(t *testing.T, ctx context.Context, d *app.Dashboard, sessions *auth.Service, pool *pgxpool.Pool, token, from, to string, store uuid.UUID) {
	t.Helper()
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	engine, err := auth.NewEngine(ctx, sessions, key, "http://localhost:5174", "http://localhost:5173")
	clear(key)
	if err != nil {
		t.Fatal(err)
	}
	router, err := httpapi.NewAuthenticated(nil, slog.New(slog.NewTextHandler(io.Discard, nil)), httpapi.AuthOptions{Backend: engine, Dashboard: d, Development: true, TenantOrigin: "http://localhost:5174", PlatformOrigin: "http://localhost:5173"})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewTLSServer(router)
	defer server.Close()
	read := func(want int) app.DashReport {
		t.Helper()
		request, err := http.NewRequestWithContext(ctx, "GET", server.URL+"/v1/dash/report?from="+from+"&to="+to+"&store="+store.String(), nil)
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Origin", "http://localhost:5174")
		request.AddCookie(&http.Cookie{Name: "__Host-crmf_tenant", Value: token})
		response, err := server.Client().Do(request)
		if err != nil {
			t.Fatal("disposable HTTPS request failed")
		}
		defer func() { _ = response.Body.Close() }()
		if response.StatusCode != want || response.Header.Get("Cache-Control") != "no-store" {
			t.Fatal("real dashboard status/headers", response.StatusCode)
		}
		var report app.DashReport
		if want == 200 && json.NewDecoder(response.Body).Decode(&report) != nil {
			t.Fatal("real dashboard JSON")
		}
		return report
	}
	report := read(200)
	if report.Metrics.Net == nil || *report.Metrics.Net != "10.0000" || report.Metrics.CMV != nil || len(report.Goals) != 0 || report.MetricBasis != "store" {
		t.Fatal("HTTPS/SQL derivation mismatch")
	}
	var schema, role string
	if err = pool.QueryRow(ctx, "SELECT current_schema(),current_user").Scan(&schema, &role); err != nil || !strings.HasPrefix(schema, "t_tn_") || !strings.HasPrefix(role, "r_tn_") || schema[2:] != role[2:] {
		t.Fatal("fault injection must target this disposable fixture")
	}
	migrator, err := pgx.Connect(ctx, tenancyAnalytics)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = migrator.Close(context.Background()) }()
	table := pgx.Identifier{schema, "store_day_coverage"}.Sanitize()
	restricted := pgx.Identifier{role}.Sanitize()
	if _, err = migrator.Exec(ctx, "REVOKE SELECT ON "+table+" FROM "+restricted); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err = migrator.Exec(context.Background(), "GRANT SELECT ON "+table+" TO "+restricted); err != nil {
			t.Error("restore disposable fault injection", err)
		}
	}()
	read(503) // A real database permission failure is not a fabricated empty 200.
}
