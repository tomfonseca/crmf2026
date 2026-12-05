//go:build integration

package httpapi

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/server/app"
	"github.com/google/uuid"
)

// Called only by the guarded disposable device-admin fixture, after real
// platform MFA. Production Origin is a header; requests remain local TLS only.
func checkDeviceBatchCORS(t *testing.T, f *httpFixture, store, device, batch uuid.UUID) {
	t.Helper()
	const origin = "https://qg.crmfarma.app.br"
	router, err := NewAuthenticated(nil, slog.New(slog.NewTextHandler(io.Discard, nil)), AuthOptions{
		Backend: f.engine, Stores: f.stores, PlatformOrigin: origin, TenantOrigin: "https://dash.crmfarma.app.br",
	})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewTLSServer(router)
	defer server.Close()
	client := server.Client()
	client.Jar = f.client.Jar
	path := "/v1/hq/stores/" + store.String() + "/devices/" + device.String() + "/batches/" + batch.String()
	for _, tc := range []struct {
		name, origin, method, requested string
		status                          int
	}{
		{"allowed", origin, http.MethodGet, "", http.StatusOK},
		{"foreign", "https://unexpected.example.invalid", http.MethodGet, "", http.StatusForbidden},
		{"other_realm", "https://dash.crmfarma.app.br", http.MethodGet, "", http.StatusForbidden},
		{"preflight", origin, http.MethodOptions, http.MethodGet, http.StatusNoContent},
		{"preflight_write", origin, http.MethodOptions, http.MethodPost, http.StatusForbidden},
	} {
		t.Run("batch_cors/"+tc.name, func(t *testing.T) {
			req, e := http.NewRequestWithContext(t.Context(), tc.method, server.URL+path, nil)
			if e != nil {
				t.Fatal(e)
			}
			req.Header.Set("Origin", tc.origin)
			if tc.requested != "" {
				req.Header.Set("Access-Control-Request-Method", tc.requested)
			}
			response, e := client.Do(req)
			if e != nil {
				t.Fatal("local HTTPS request: ", e)
			}
			defer response.Body.Close()
			if response.StatusCode != tc.status {
				t.Errorf("HTTP %d, want %d", response.StatusCode, tc.status)
			}
			if tc.origin == origin {
				if got := response.Header.Get("Access-Control-Allow-Origin"); got != origin {
					t.Errorf("Access-Control-Allow-Origin=%q, want %q", got, origin)
				}
				if got := response.Header.Get("Access-Control-Allow-Credentials"); got != "true" {
					t.Errorf("Access-Control-Allow-Credentials=%q, want true", got)
				}
				if !strings.Contains(response.Header.Get("Vary"), "Origin") {
					t.Error("missing Vary: Origin")
				}
			} else if response.Header.Get("Access-Control-Allow-Origin") != "" || response.Header.Get("Access-Control-Allow-Credentials") != "" {
				t.Error("untrusted Origin received CORS permission")
			}
			if tc.name == "allowed" {
				var detail app.DeviceBatchDetail
				if e = json.NewDecoder(response.Body).Decode(&detail); e != nil || detail.ID != batch || detail.Status != "applied" {
					t.Fatalf("expected real applied ledger batch: id=%s status=%s error=%v", detail.ID, detail.Status, e)
				}
			}
			if tc.name == "preflight" && response.Header.Get("Access-Control-Allow-Methods") != "GET" {
				t.Error("batch preflight must advertise GET only")
			}
		})
	}
}
