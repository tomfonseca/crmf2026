package main

import (
	"context"
	"encoding/base64"
	"testing"

	"github.com/crmf/crmf/internal/server/config"
)

func TestBlobDependencyIsProfileSpecific(t *testing.T) {
	probe, err := configuredBlobProbe(config.Config{RuntimeProfile: config.ProfilePilotDash})
	if err != nil || probe != nil {
		t.Fatal("non-applicable storage must not produce a fake probe")
	}
	for _, cfg := range []config.Config{{RuntimeProfile: config.ProfileFoundation}, {RuntimeProfile: "unknown"}, {RuntimeProfile: config.ProfilePilotDash, BlobConnectionString: "secret-invalid"}, {RuntimeProfile: config.ProfilePilotControl, BlobConnectionString: "secret-invalid"}} {
		if _, err := configuredBlobProbe(cfg); err == nil {
			t.Fatal("missing/ambiguous dependency accepted")
		}
	}
	probe, err = configuredBlobProbe(config.Config{RuntimeProfile: config.ProfilePilotControl})
	if err != nil || probe != nil {
		t.Fatal("control-only profile gained object storage")
	}
	synthetic := "DefaultEndpointsProtocol=https;AccountName=synthetic;AccountKey=" + base64.StdEncoding.EncodeToString(make([]byte, 32)) + ";EndpointSuffix=core.windows.net"
	probe, err = configuredBlobProbe(config.Config{RuntimeProfile: config.ProfileFoundation, BlobConnectionString: synthetic})
	if err != nil || probe == nil {
		t.Fatal("foundation lost its actual storage probe")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err = probe(ctx); err == nil {
		t.Fatal("actual unavailable dependency returned successful readiness")
	}
}
