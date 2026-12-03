package config

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestPilotDashProfileIsExplicitProductionReadOnly(t *testing.T) {
	values := map[string]string{"APP_ENV": "production", "RUNTIME_PROFILE": "pilot-dash", "AUTH_ENABLED": "true", "CONTROL_DATABASE_URL": "postgres://synthetic:synthetic@localhost/control", "ANALYTICS_DATABASE_URL": "postgres://synthetic:synthetic@localhost/analytics", "AUTH_DATABASE_URL": "postgres://synthetic:synthetic@localhost/control", "AUTH_TENANT_ORIGIN": "https://dash.example.invalid", "AUTH_PLATFORM_ORIGIN": "https://qg.example.invalid", "AUTH_KEY_PROJECTION_FILE": filepath.Join(t.TempDir(), "key.json"), "AUTH_KEY_VERSION": "018f0000-0000-7000-8000-000000000001", "AUTH_KEY_SHA256": strings.Repeat("a", 64), "DASH_CREDENTIALS_FILE": filepath.Join(t.TempDir(), "runtime.json")}
	load := func() (Config, error) { return Load(func(k string) string { return values[k] }) }
	cfg, err := load()
	if err != nil || cfg.RuntimeProfile != ProfilePilotDash || cfg.BlobConnectionString != "" {
		t.Fatal("valid read-only pilot configuration rejected")
	}
	for _, change := range []struct{ key, value string }{{"DEVICE_SIGNING_PROJECTION_FILE", "secret-invalid"}, {"DEVICE_SIGNING_VERSION", "secret-invalid"}, {"DEVICE_SIGNING_PUBLIC_SHA256", "secret-invalid"}, {"DEVICE_AUTH_ENABLED", "true"}, {"DEVICE_SIGNING_KEY_FILE", "secret-invalid"}, {"APP_ENV", "development"}, {"AUTH_ENABLED", "false"}, {"AUTH_KEY_PROJECTION_FILE", ""}, {"DASH_CREDENTIALS_FILE", ""}, {"DASH_CREDENTIALS_FILE", "relative.json"}, {"RUNTIME_PROFILE", ""}, {"RUNTIME_PROFILE", "unknown"}, {"BLOB_CONNECTION_STRING", "secret-invalid"}} {
		old := values[change.key]
		values[change.key] = change.value
		if _, err := load(); err == nil || strings.Contains(err.Error(), "secret-invalid") {
			t.Fatal("unsafe profile or leaking error")
		}
		values[change.key] = old
	}
}
