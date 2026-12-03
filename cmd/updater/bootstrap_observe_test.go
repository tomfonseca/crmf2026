package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/installer/serviceproof"
)

func TestBootstrapServiceObservationStatelessUsageBeforeAnyNativeAccess(t *testing.T) {
	if !bootstrapAction("bootstrap-service-observe") {
		t.Fatal("observer not dispatched")
	}
	for _, args := range [][]string{
		{}, {"--plan", "must-not-open"},
		{"--plan", "must-not-open", "--effect-id", "invalid"},
		{"--plan", "must-not-open", "--effect-id", "00000000-0000-0000-0000-000000000000"},
		{"--plan", "must-not-open", "--effect-id", "11111111-1111-4111-8111-111111111111", "--state", "must-not-open"},
		{"--plan", "must-not-open", "--effect-id", "11111111-1111-4111-8111-111111111111", "--password", "sensitive-fixture"},
		{"--plan", "must-not-open", "--effect-id", "11111111-1111-4111-8111-111111111111", "--code", "sensitive-fixture"},
	} {
		var out bytes.Buffer
		if code := managedBootstrap(context.Background(), "bootstrap-service-observe", args, &out); code != 2 || out.Len() != 0 {
			t.Fatal("stateless usage not rejected before reading plan/native state", code)
		}
	}
}
func TestBootstrapServiceObservationSanitizesMalformedPlanAndHonorsCancellation(t *testing.T) {
	plan := filepath.Join(t.TempDir(), "public-plan.json")
	secret := "synthetic-sensitive-plan-fixture"
	raw := []byte(`{"password":"` + secret + `"}`)
	if e := os.WriteFile(plan, raw, 0600); e != nil {
		t.Fatal(e)
	}
	args := []string{"--plan", plan, "--effect-id", "11111111-1111-4111-8111-111111111111"}
	var out bytes.Buffer
	if code := managedBootstrap(context.Background(), "bootstrap-service-observe", args, &out); code != 1 || bytes.Contains(out.Bytes(), []byte(secret)) {
		t.Fatal("invalid plan echoed or accepted")
	}
	after, _ := os.ReadFile(plan)
	if !bytes.Equal(after, raw) {
		t.Fatal("observer changed input plan")
	}
	p := serviceproof.Plan{Service: serviceproof.Agent, Executable: `C:\CRMF-Fixture\agent.exe`, StateRoot: `C:\CRMF-Fixture\state`, ExecutableSHA256: strings.Repeat("a", 64), ServiceSIDType: 1}
	raw, _ = json.Marshal(p)
	if e := os.WriteFile(plan, raw, 0600); e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	out.Reset()
	if code := managedBootstrap(ctx, "bootstrap-service-observe", args, &out); code != 1 {
		t.Fatal("cancelled native observation accepted")
	}
	if !bytes.Contains(out.Bytes(), []byte(`"reason":"unconfirmed"`)) {
		t.Fatal("cancelled observation not conservatively blocked")
	}
}
