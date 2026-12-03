package httpapi_test

import (
	"io"
	"log/slog"
	"net/http/httptest"
	"testing"

	"github.com/crmf/crmf/internal/server/httpapi"
)

func TestNormalRouterDoesNotMountPairState(t *testing.T) {
	h := httpapi.New(nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	for _, path := range []string{"/v1/devices/pair-state/challenge", "/v1/devices/pair-state/confirm"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("POST", path, nil))
		if w.Code != 404 {
			t.Fatal("normal router enabled pair-state endpoint")
		}
	}
}
