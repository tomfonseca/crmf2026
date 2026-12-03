package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/crmf/crmf/internal/server/auth"
)

// Regression written but not executed: suites remain deferred. Exercise the
// real authRoute/authSecurity seam; no session or pairing issuer is fabricated.
func TestDevicePairingRouteSecurity(t *testing.T) {
	const path = "/v1/hq/stores/00000000-0000-7000-8000-000000000001/enrollments/00000000-0000-7000-8000-000000000002/pairing"
	const qg = "https://qg.example.test"
	const dash = "https://dash.example.test"
	realm, methods, ok := authRoute(path)
	if !ok || realm != auth.Platform || methods != "GET, POST" {
		t.Fatal("pairing route missing from platform security registry")
	}
	if _, _, ok := authRoute(path + "/extra"); ok {
		t.Fatal("overbroad pairing security route")
	}
	for _, tc := range []struct {
		name, method, origin, preflight, headers, csrf string
		status                                         int
		calls                                          int
		cors                                           bool
	}{
		{"metadata gets credentialed platform CORS", "GET", qg, "", "", "", 202, 1, true},
		{"renewal preflight", "OPTIONS", qg, "POST", "content-type,x-crmf-request", "", 204, 0, true},
		{"metadata preflight", "OPTIONS", qg, "GET", "", "", 204, 0, true},
		{"delete preflight denied", "OPTIONS", qg, "DELETE", "", "", 403, 0, true},
		{"foreign origin denied", "GET", "https://other.example.test", "", "", "", 403, 0, false},
		{"tenant origin denied", "GET", dash, "", "", "", 403, 0, false},
		{"unsupported header denied", "OPTIONS", qg, "POST", "authorization", "", 403, 0, true},
		{"renewal missing marker denied", "POST", qg, "", "", "", 403, 0, true},
		{"renewal missing origin denied", "POST", "", "", "", "1", 403, 0, false},
		{"valid write transport reaches existing auth gates", "POST", qg, "", "", "1", 202, 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			called := 0
			h := &handler{auth: &AuthOptions{PlatformOrigin: qg, TenantOrigin: dash}}
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called++; w.WriteHeader(202) })
			r := httptest.NewRequest(tc.method, path, nil)
			if tc.origin != "" {
				r.Header.Set("Origin", tc.origin)
			}
			if tc.preflight != "" {
				r.Header.Set("Access-Control-Request-Method", tc.preflight)
			}
			if tc.headers != "" {
				r.Header.Set("Access-Control-Request-Headers", tc.headers)
			}
			if tc.csrf != "" {
				r.Header.Set("X-CRMF-Request", tc.csrf)
			}
			w := httptest.NewRecorder()
			h.authSecurity(next).ServeHTTP(w, r)
			if w.Code != tc.status || called != tc.calls {
				t.Fatalf("transport status=%d next_calls=%d", w.Code, called)
			}
			want := ""
			if tc.cors {
				want = qg
			}
			if w.Header().Get("Access-Control-Allow-Origin") != want {
				t.Fatal("wrong origin allowance")
			}
			if tc.cors && w.Header().Get("Access-Control-Allow-Credentials") != "true" {
				t.Fatal("missing credentialed CORS")
			}
		})
	}
}
