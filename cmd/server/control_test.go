package main

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
)

func TestPilotControlRejectsWorkerBeforeDatabaseOpen(t *testing.T) {
	values := map[string]string{"APP_ENV": "production", "RUNTIME_PROFILE": "pilot-control", "AUTH_ENABLED": "true", "CONTROL_DATABASE_URL": "postgres://synthetic@127.0.0.1:1/control", "ANALYTICS_DATABASE_URL": "postgres://synthetic@127.0.0.1:1/analytics", "AUTH_DATABASE_URL": "postgres://synthetic@127.0.0.1:1/control", "AUTH_TENANT_ORIGIN": "https://dash.example.invalid", "AUTH_PLATFORM_ORIGIN": "https://qg.example.invalid", "AUTH_KEY_PROJECTION_FILE": filepath.Join(t.TempDir(), "key.json"), "AUTH_KEY_VERSION": "018f0000-0000-7000-8000-000000000001", "AUTH_KEY_SHA256": strings.Repeat("a", 64), "DASH_CREDENTIALS_FILE": "", "BLOB_CONNECTION_STRING": "", "AUTH_KEY_FILE": "", "AUTH_KEYVAULT_SECRET_URL": "", "AUTH_RECOVERY_MAILPIT_URL": ""}
	for k, v := range values {
		t.Setenv(k, v)
	}
	err := run(context.Background(), []string{"worker"}, slog.New(slog.NewJSONHandler(io.Discard, nil)))
	if err == nil || err.Error() != "pilot-control has no ingestion worker" {
		t.Fatal("control-only worker opened dependencies")
	}
}
