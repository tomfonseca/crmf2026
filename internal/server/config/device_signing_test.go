package config

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestDeviceSigningProjectionIsExplicitAndCannotActivateExistingProfiles(t *testing.T) {
	values := map[string]string{"APP_ENV": "production", "DEVICE_SIGNING_PROJECTION_FILE": filepath.Join(t.TempDir(), "device-signing.json"), "DEVICE_SIGNING_VERSION": "018f0000-0000-7000-8000-000000000001", "DEVICE_SIGNING_PUBLIC_SHA256": strings.Repeat("a", 64)}
	load := func() (DeviceSigning, error) { return LoadDeviceSigning(func(k string) string { return values[k] }) }
	cfg, e := load()
	if e != nil || !ValidDeviceSigning(cfg) {
		t.Fatal("valid explicit projection rejected")
	}
	for _, bad := range []struct{ k, v string }{{"APP_ENV", "development"}, {"DEVICE_SIGNING_PROJECTION_FILE", "relative"}, {"DEVICE_SIGNING_VERSION", "latest"}, {"DEVICE_SIGNING_VERSION", "00000000-0000-0000-0000-000000000000"}, {"DEVICE_SIGNING_PUBLIC_SHA256", strings.Repeat("A", 64)}, {"DEVICE_SIGNING_SEED", "secret-marker"}, {"DEVICE_SIGNING_KEY_FILE", "/dev-key"}, {"DEVICE_SIGNING_VAULT_URL", "https://example.invalid/latest"}} {
		old := values[bad.k]
		values[bad.k] = bad.v
		if _, e = load(); e == nil || strings.Contains(e.Error(), "secret-marker") {
			t.Fatal("unsafe or leaking configuration")
		}
		values[bad.k] = old
	}
	delete(values, "DEVICE_SIGNING_VERSION")
	if _, e = load(); e == nil {
		t.Fatal("partial projection accepted")
	}
}
func TestAllExistingProfilesRefuseReservedDeviceSigningVariables(t *testing.T) {
	for _, profile := range []string{ProfileFoundation, ProfilePilotControl, ProfilePilotDash} {
		for _, variable := range deviceSigningVariables {
			t.Run(profile+"/"+variable, func(t *testing.T) {
				_, e := Load(func(k string) string {
					if k == "RUNTIME_PROFILE" {
						return profile
					}
					if k == variable {
						return "secret-marker"
					}
					return ""
				})
				if !errors.Is(e, ErrDeviceSigning) || strings.Contains(e.Error(), "secret-marker") {
					t.Fatal("reserved device configuration ignored or leaked")
				}
			})
		}
	}
}
