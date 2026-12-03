package deviceclient

import (
	"context"
	"net/http"
	"sync/atomic"
	"testing"
	"time"
)

func TestOperationalCloseCancelsActiveBodyWithoutRetry(t *testing.T) {
	config := observationFixture()
	entered := make(chan struct{})
	var calls atomic.Int32
	s, roots := tlsFixture(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		close(entered)
		<-r.Context().Done()
	})
	client, e := NewOperational(Config{Origin: s.URL, RootCAs: roots}, config.Identity)
	if e != nil {
		t.Fatal(e)
	}
	defer client.Close()
	done := make(chan error, 1)
	go func() { _, e := client.Configuration(context.Background(), "synthetic-token"); done <- e }()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("request did not start")
	}
	client.Close()
	select {
	case e := <-done:
		if e == nil || calls.Load() != 1 {
			t.Fatal("body completed or replayed after close")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("active body not canceled")
	}
}
