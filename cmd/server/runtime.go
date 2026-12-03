package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"time"

	"github.com/crmf/crmf/internal/server/config"
	"github.com/jackc/pgx/v5/pgxpool"
)

func runtimePoolConfig(raw, profile string) (*pgxpool.Config, error) {
	cfg, err := pgxpool.ParseConfig(raw)
	if err != nil {
		return nil, errors.New("invalid database pool configuration")
	}
	if profile == config.ProfilePilotDash || profile == config.ProfilePilotControl {
		cfg.MaxConns = 4
		cfg.MinConns = 0
		cfg.MaxConnIdleTime = 10 * time.Minute
	}
	return cfg, nil
}
func openRuntimePool(ctx context.Context, raw, profile string) (*pgxpool.Pool, error) {
	cfg, err := runtimePoolConfig(raw, profile)
	if err != nil {
		return nil, err
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, errors.New("database pool unavailable")
	}
	return pool, nil
}

// Distroless-compatible health command. Fixed loopback target, no credentials,
// no proxy/env URL, redirects or automatic retry. Readiness still runs real probes.
func checkLocalReady(ctx context.Context) error {
	transport := &http.Transport{DialContext: (&net.Dialer{Timeout: 2 * time.Second}).DialContext, DisableKeepAlives: true}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 3 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return requestReady(ctx, client)
}
func requestReady(ctx context.Context, client *http.Client) error {
	unavailable := errors.New("local readiness unavailable")
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://127.0.0.1:8080/readyz", nil)
	if err != nil {
		return unavailable
	}
	response, err := client.Do(request)
	if err != nil {
		return unavailable
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return unavailable
	}
	return nil
}
