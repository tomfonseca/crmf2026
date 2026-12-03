package main

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
)

func TestPilotDashRejectsWorkerBeforeDatabaseOpen(t *testing.T) {
	values := map[string]string{"APP_ENV": "production", "RUNTIME_PROFILE": "pilot-dash", "AUTH_ENABLED": "true", "CONTROL_DATABASE_URL": "postgres://synthetic:synthetic@127.0.0.1:1/control", "ANALYTICS_DATABASE_URL": "postgres://synthetic:synthetic@127.0.0.1:1/analytics", "AUTH_DATABASE_URL": "postgres://synthetic:synthetic@127.0.0.1:1/control", "AUTH_TENANT_ORIGIN": "https://dash.example.invalid", "AUTH_PLATFORM_ORIGIN": "https://qg.example.invalid", "AUTH_KEY_PROJECTION_FILE": filepath.Join(t.TempDir(), "key.json"), "AUTH_KEY_VERSION": "018f0000-0000-7000-8000-000000000001", "AUTH_KEY_SHA256": strings.Repeat("a", 64), "DASH_CREDENTIALS_FILE": filepath.Join(t.TempDir(), "runtime.json"), "BLOB_CONNECTION_STRING": "", "AUTH_KEY_FILE": "", "AUTH_KEYVAULT_SECRET_URL": "", "AUTH_RECOVERY_MAILPIT_URL": ""}
	for key, value := range values {
		t.Setenv(key, value)
	}
	err := run(context.Background(), []string{"worker"}, slog.New(slog.NewJSONHandler(io.Discard, nil)))
	if err == nil || err.Error() != "pilot-dash has no ingestion worker" {
		t.Fatal("worker started or tried dependencies outside profile")
	}
}

func TestInvalidMode(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	if err := run(context.Background(), []string{"unknown"}, logger); err == nil {
		t.Fatal("expected error")
	}
}
