package config

import (
	"errors"
	"path/filepath"
	"regexp"

	"github.com/google/uuid"
)

type DeviceSigning struct{ ProjectionFile, Version, PublicSHA256 string }

var ErrDeviceSigning = errors.New("device signing configuration unavailable")
var deviceSigningVariables = []string{"DEVICE_SIGNING_PROJECTION_FILE", "DEVICE_SIGNING_VERSION", "DEVICE_SIGNING_PUBLIC_SHA256", "DEVICE_SIGNING_SEED", "DEVICE_SIGNING_KEY", "DEVICE_SIGNING_KEY_FILE", "DEVICE_SIGNING_VAULT_URL", "DEVICE_AUTH_ENABLED"}

func ValidDeviceSigning(c DeviceSigning) bool {
	u, e := uuid.Parse(c.Version)
	return e == nil && u != uuid.Nil && u.String() == c.Version && filepath.IsAbs(c.ProjectionFile) && filepath.Clean(c.ProjectionFile) == c.ProjectionFile && regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(c.PublicSHA256)
}

// LoadDeviceSigning validates only the standalone explicit capability. It does
// not enable routes; Config.Load refuses these variables in existing profiles.
func LoadDeviceSigning(lookup func(string) string) (DeviceSigning, error) {
	c := DeviceSigning{lookup("DEVICE_SIGNING_PROJECTION_FILE"), lookup("DEVICE_SIGNING_VERSION"), lookup("DEVICE_SIGNING_PUBLIC_SHA256")}
	if lookup("APP_ENV") != "production" || !ValidDeviceSigning(c) {
		return DeviceSigning{}, ErrDeviceSigning
	}
	for _, k := range deviceSigningVariables[3:] {
		if lookup(k) != "" {
			return DeviceSigning{}, ErrDeviceSigning
		}
	}
	return c, nil
}
