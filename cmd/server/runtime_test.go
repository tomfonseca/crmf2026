package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/server/config"
)

type readyTransport func(*http.Request) (*http.Response, error)

func (f readyTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestPilotRuntimePoolBudgetAndRedaction(t *testing.T) {
	for _, profile := range []string{config.ProfilePilotDash, config.ProfilePilotControl, config.ProfileFoundation} {
		cfg, err := runtimePoolConfig("postgres://synthetic:never-print@localhost/db?pool_max_conns=17&pool_min_conns=3", profile)
		if err != nil {
			t.Fatal("pool parse")
		}
		if profile != config.ProfileFoundation && (cfg.MaxConns != 4 || cfg.MinConns != 0) {
			t.Fatal("unbounded pilot pools")
		}
		if profile == config.ProfileFoundation && (cfg.MaxConns != 17 || cfg.MinConns != 3) {
			t.Fatal("foundation pool contract changed")
		}
	}
	_, err := runtimePoolConfig("postgres://synthetic:never-print@%invalid", config.ProfilePilotDash)
	if err == nil || strings.Contains(err.Error(), "never-print") {
		t.Fatal("pool configuration leaked")
	}
}
func TestLocalReadinessFixedAndHonest(t *testing.T) {
	for _, status := range []int{200, 302, 503} {
		client := &http.Client{Transport: readyTransport(func(r *http.Request) (*http.Response, error) {
			if r.URL.String() != "http://127.0.0.1:8080/readyz" || r.Method != "GET" || len(r.Header) != 0 || r.Body != nil {
				t.Error("readiness target/credentials changed")
			}
			return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("private diagnostic not forwarded"))}, nil
		})}
		if err := requestReady(context.Background(), client); (err == nil) != (status == 200) {
			t.Fatal("readiness fabricated")
		}
	}
	client := &http.Client{Transport: readyTransport(func(*http.Request) (*http.Response, error) { return nil, errors.New("never-print-diagnostic") })}
	if err := requestReady(context.Background(), client); err == nil || strings.Contains(err.Error(), "never-print") {
		t.Fatal("probe error leaked")
	}
	if err := run(context.Background(), []string{"check-ready", "http://never-allowed"}, slog.New(slog.NewTextHandler(io.Discard, nil))); err == nil {
		t.Fatal("arbitrary health URL accepted")
	}
}
