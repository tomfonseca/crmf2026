package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/crmf/crmf/internal/server/auth"
)

func TestDeviceSyncAuthRoutes(t *testing.T) {
	for _, path := range []string{"/v1/hq/devices/overview", "/v1/hq/stores/store/devices/device/sync"} {
		realm, methods, ok := authRoute(path)
		if !ok || realm != auth.Platform || methods != "GET" {
			t.Fatalf("missing platform GET security wrapper: %s", path)
		}
	}
	for _, path := range []string{"/v1/hq/devices/overview/extra", "/v1/hq/stores/store/devices/device/sync/extra"} {
		if _, _, ok := authRoute(path); ok {
			t.Fatalf("widened route %s", path)
		}
	}
}
func TestDeviceSyncBrowserPreflight(t *testing.T) {
	handler := authTestRouter(t, &fakeAuth{})
	for _, path := range []string{"/v1/hq/devices/overview", "/v1/hq/stores/store/devices/device/sync"} {
		req := httptest.NewRequest(http.MethodOptions, path, nil)
		req.Header.Set("Origin", "http://localhost:5173")
		req.Header.Set("Access-Control-Request-Method", "GET")
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if res.Code != 204 || res.Header().Get("Access-Control-Allow-Origin") != "http://localhost:5173" {
			t.Fatalf("preflight: %s %d", path, res.Code)
		}
	}
}
