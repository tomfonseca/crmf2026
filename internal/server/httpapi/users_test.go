package httpapi

import (
	"io"
	"log/slog"
	"net/http/httptest"
	"testing"
)

func TestNetworkUsersOptionalBackendAndExactOrigin(t *testing.T) {
	for _, tc := range []struct {
		method, origin, preflight string
		disabled                  bool
		want                      int
	}{
		{"GET", "", "", true, 404},
		{"GET", "http://localhost:5174", "", false, 404},
		{"GET", "http://localhost:5173", "", false, 403},
		{"OPTIONS", "http://localhost:5174", "GET", false, 204},
		{"OPTIONS", "http://localhost:5173", "GET", false, 403},
		{"OPTIONS", "http://localhost:5174", "POST", false, 204},
	} {
		h := New(nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
		if !tc.disabled {
			h = authTestRouter(t, &fakeAuth{})
		}
		r := httptest.NewRequest(tc.method, "https://api.test/v1/users", nil)
		if tc.origin != "" {
			r.Header.Set("Origin", tc.origin)
		}
		if tc.preflight != "" {
			r.Header.Set("Access-Control-Request-Method", tc.preflight)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Fatalf("%+v: %d", tc, w.Code)
		}
		if !tc.disabled && w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("missing no-store")
		}
	}
}
