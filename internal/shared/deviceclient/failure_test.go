package deviceclient

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/google/uuid"
)

func TestColdAndHeartbeatRetainHTTPStatusWithoutResponseText(t *testing.T) {
	for _, status := range []int{401, 404, 429, 503} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			server, roots := tlsFixture(t, func(w http.ResponseWriter, r *http.Request) {
				// Intentionally invalid protocol/HTML, as with a missing edge route.
				w.WriteHeader(status)
				_, _ = fmt.Fprint(w, "synthetic ERP PASSWORD; never log")
			})
			defer server.Close()
			config := Config{Origin: server.URL, RootCAs: roots}
			raw, e := NewRaw(config, observationFixture().Identity)
			if e != nil {
				t.Fatal(e)
			}
			defer raw.Close()
			generation, _ := uuid.NewV7()
			_, e = raw.ColdStatus(t.Context(), "synthetic", "2026-12-02", generation.String())
			want := fmt.Sprintf("http_%d", status)
			if FailureReason(e) != want || !errors.Is(e, ErrUnavailable) {
				t.Fatal(e, FailureReason(e))
			}
			op, e := NewOperational(config, observationFixture().Identity)
			if e != nil {
				t.Fatal(e)
			}
			defer op.Close()
			_, e = op.Configuration(t.Context(), "synthetic")
			if FailureReason(e) != want || !errors.Is(e, ErrUnavailable) {
				t.Fatal(e, FailureReason(e))
			}
		})
	}
	if FailureReason(errors.New("synthetic secret")) != "local_state" {
		t.Fatal("untrusted error exposed")
	}
}
