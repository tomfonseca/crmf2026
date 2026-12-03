package httpapi

import (
	"io"
	"log/slog"
	"net/http/httptest"
	"testing"
)

func TestRawReceiverRequiresExplicitCapability(t *testing.T) {
	if g, e := NewRawReceiverHandler(nil, nil); e == nil || g != nil {
		t.Fatal("nil receiver accepted")
	}
	router := New(nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	for _, target := range []struct{ method, path string }{{"POST", "/v1/batches"}, {"GET", "/v1/batches/by-request/00000000-0000-0000-0000-000000000001"}, {"PUT", "/v1/batches/00000000-0000-0000-0000-000000000001/content"}, {"POST", "/v1/batches/00000000-0000-0000-0000-000000000001/complete"}} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(target.method, target.path, nil))
		if w.Code != 404 {
			t.Fatal("raw receiver activated on ordinary router", target.path, w.Code)
		}
	}
}
