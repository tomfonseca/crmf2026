package config

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestPilotControlRequiresNativeProductionWithoutTenantProjection(t *testing.T) {
	values := map[string]string{"APP_ENV": "production", "RUNTIME_PROFILE": ProfilePilotControl, "AUTH_ENABLED": "true", "CONTROL_DATABASE_URL": "postgres://synthetic@localhost/control", "ANALYTICS_DATABASE_URL": "postgres://synthetic@localhost/analytics", "AUTH_DATABASE_URL": "postgres://synthetic@localhost/control", "AUTH_TENANT_ORIGIN": "https://dash.example.invalid", "AUTH_PLATFORM_ORIGIN": "https://qg.example.invalid", "AUTH_KEY_PROJECTION_FILE": filepath.Join(t.TempDir(), "key.json"), "AUTH_KEY_VERSION": "018f0000-0000-7000-8000-000000000001", "AUTH_KEY_SHA256": strings.Repeat("a", 64)}
	load := func() (Config, error) { return Load(func(k string) string { return values[k] }) }
	if cfg, err := load(); err != nil || cfg.DashCredentialsFile != "" {
		t.Fatal("valid control-only configuration rejected")
	}
	for _, change := range []struct{ key, value string }{{"APP_ENV", "development"}, {"AUTH_ENABLED", "false"}, {"AUTH_KEY_PROJECTION_FILE", ""}, {"AUTH_KEY_VERSION", ""}, {"AUTH_KEY_SHA256", ""}, {"AUTH_KEY_FILE", "forbidden"}, {"AUTH_KEYVAULT_SECRET_URL", "forbidden"}, {"DASH_CREDENTIALS_FILE", filepath.Join(t.TempDir(), "forbidden.json")}, {"BLOB_CONNECTION_STRING", "never-print"}, {"RUNTIME_PROFILE", ProfilePilotDash}, {"RUNTIME_PROFILE", ProfileFoundation}} {
		old := values[change.key]
		values[change.key] = change.value
		if _, err := load(); err == nil || strings.Contains(err.Error(), "never-print") {
			t.Fatal("ambiguous/unsafe control-only profile accepted")
		}
		values[change.key] = old
	}
}
