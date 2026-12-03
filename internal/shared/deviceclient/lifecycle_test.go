package deviceclient_test

import (
	"context"
	"io"
	"net/http"
	"sync"
	"testing"

	"github.com/crmf/crmf/internal/shared/apiclient/ingestcontract"
	"github.com/crmf/crmf/internal/shared/deviceclient"
	"github.com/google/uuid"
)

func TestDeviceClientUsesFreshConnectionsAndCanceledContextSendsNothing(t *testing.T) {
	var mu sync.Mutex
	peers := make(map[string]bool)
	calls := 0
	s, roots := tlsFixture(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		mu.Lock()
		peers[r.RemoteAddr] = true
		calls++
		mu.Unlock()
		if r.TLS.DidResume {
			t.Error("unexpected TLS resumption")
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = io.WriteString(w, challengeJSON)
	})
	c, e := deviceclient.New(deviceclient.Config{Origin: s.URL, RootCAs: roots})
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	for range 2 {
		if challenge(t, c) != nil {
			t.Fatal("fresh connection request failed")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e = c.ChallengeDeviceWithResponse(ctx, ingestcontract.DeviceChallengeInput{DeviceId: uuid.New()}); e != deviceclient.ErrUnavailable {
		t.Fatal("canceled request accepted")
	}
	mu.Lock()
	defer mu.Unlock()
	if calls != 2 || len(peers) != 2 {
		t.Fatal("connection pooled, canceled request sent or request repeated")
	}
}
