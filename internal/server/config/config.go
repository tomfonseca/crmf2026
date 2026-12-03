// Package config loads process configuration without logging credentials.
package config

import (
	"fmt"
	"net/url"
	"path/filepath"
)

const (
	ProfileFoundation   = "foundation"
	ProfilePilotDash    = "pilot-dash"
	ProfilePilotControl = "pilot-control"
)

type Config struct {
	RuntimeProfile       string
	DashCredentialsFile  string
	Auth                 Auth
	Address              string
	ControlURL           string
	AnalyticsURL         string
	BlobConnectionString string
}

func Load(lookup func(string) string) (Config, error) {
	for _, k := range deviceSigningVariables {
		if lookup(k) != "" {
			return Config{}, ErrDeviceSigning
		}
	}
	c := Config{RuntimeProfile: lookup("RUNTIME_PROFILE"), DashCredentialsFile: lookup("DASH_CREDENTIALS_FILE"), Address: lookup("HTTP_ADDR"), ControlURL: lookup("CONTROL_DATABASE_URL"),
		AnalyticsURL: lookup("ANALYTICS_DATABASE_URL"), BlobConnectionString: lookup("BLOB_CONNECTION_STRING")}
	if c.Address == "" {
		c.Address = ":8080"
	}
	if c.RuntimeProfile == "" {
		c.RuntimeProfile = ProfileFoundation
	}
	if c.RuntimeProfile != ProfileFoundation && c.RuntimeProfile != ProfilePilotDash && c.RuntimeProfile != ProfilePilotControl {
		return Config{}, fmt.Errorf("invalid runtime profile")
	}
	required := []struct{ name, value string }{{"CONTROL_DATABASE_URL", c.ControlURL}, {"ANALYTICS_DATABASE_URL", c.AnalyticsURL}}
	if c.RuntimeProfile == ProfileFoundation {
		required = append(required, struct{ name, value string }{"BLOB_CONNECTION_STRING", c.BlobConnectionString})
	}
	for _, value := range required {
		if value.value == "" {
			return Config{}, fmt.Errorf("required environment variable %s is missing", value.name)
		}
	}
	for _, raw := range []string{c.ControlURL, c.AnalyticsURL} {
		u, err := url.Parse(raw)
		if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || u.Host == "" {
			return Config{}, fmt.Errorf("invalid PostgreSQL connection URL")
		}
	}
	auth, err := LoadAuth(lookup)
	if err != nil {
		return Config{}, err
	}
	c.Auth = auth
	if c.RuntimeProfile == ProfilePilotDash && (lookup("APP_ENV") != "production" || !auth.Enabled || auth.Development || auth.KeyProjectionFile == "" || !filepath.IsAbs(c.DashCredentialsFile) || c.BlobConnectionString != "") {
		return Config{}, fmt.Errorf("pilot-dash requires production authentication and explicit runtime projections; Blob is not part of this profile")
	}
	if c.RuntimeProfile == ProfilePilotControl && (lookup("APP_ENV") != "production" || !auth.Enabled || auth.Development || auth.KeyProjectionFile == "" || c.DashCredentialsFile != "" || c.BlobConnectionString != "") {
		return Config{}, fmt.Errorf("pilot-control requires production authentication without dashboard projection or Blob")
	}
	if c.DashCredentialsFile != "" && !auth.Enabled {
		return Config{}, fmt.Errorf("dashboard projection requires authentication")
	}
	return c, nil
}
