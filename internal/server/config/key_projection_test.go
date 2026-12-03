package config

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestProductionKeyProjectionConfiguration(t *testing.T) {
	values := map[string]string{"APP_ENV": "production", "AUTH_ENABLED": "true", "AUTH_DATABASE_URL": "postgres://crmf_auth:synthetic@localhost/control", "AUTH_TENANT_ORIGIN": "https://dash.example.invalid", "AUTH_PLATFORM_ORIGIN": "https://qg.example.invalid", "AUTH_KEY_PROJECTION_FILE": filepath.Join(t.TempDir(), "projection.json"), "AUTH_KEY_VERSION": "018f0000-0000-7000-8000-000000000001", "AUTH_KEY_SHA256": strings.Repeat("a", 64)}
	load := func() (Auth, error) { return LoadAuth(func(k string) string { return values[k] }) }
	cfg, err := load()
	if err != nil || cfg.KeyProjectionFile != values["AUTH_KEY_PROJECTION_FILE"] {
		t.Fatal("explicit production projection rejected")
	}
	for _, mutation := range []struct{ key, value string }{
		{"APP_ENV", "development"}, {"APP_ENV", ""}, {"APP_ENV", "prod"}, {"AUTH_KEY_PROJECTION_FILE", "relative.json"}, {"AUTH_KEY_VERSION", ""}, {"AUTH_KEY_VERSION", "latest"}, {"AUTH_KEY_VERSION", "00000000-0000-0000-0000-000000000000"}, {"AUTH_KEY_SHA256", ""}, {"AUTH_KEY_SHA256", strings.Repeat("A", 64)}, {"AUTH_KEY_SHA256", "secret-invalid-digest"}, {"AUTH_KEY_FILE", "/private/key"}, {"AUTH_KEYVAULT_SECRET_URL", "https://testvault.vault.azure.net/secrets/mfa/0123456789abcdef0123456789abcdef"}, {"AUTH_TENANT_ORIGIN", "http://localhost:5174"}, {"AUTH_RECOVERY_MAILPIT_URL", "http://localhost:18025"},
	} {
		old := values[mutation.key]
		values[mutation.key] = mutation.value
		if _, err := load(); err == nil || strings.Contains(err.Error(), "secret-invalid-digest") {
			t.Fatal("unsafe projection configuration or error")
		}
		values[mutation.key] = old
	}
	delete(values, "AUTH_KEY_PROJECTION_FILE")
	if _, err := load(); err == nil {
		t.Fatal("orphaned version/digest accepted")
	}
}
