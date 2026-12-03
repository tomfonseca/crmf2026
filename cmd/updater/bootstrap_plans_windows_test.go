//go:build windows

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/installer/serviceproof"
	"github.com/crmf/crmf/internal/shared/installprotocol"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/crmf/crmf/internal/updater/bootstrap"
	"github.com/google/uuid"
)

func TestWorkerPlanBindingRoundtripIsDurableAndDestinationRemainsCentral(t *testing.T) {
	ctx := context.Background()
	identity := rawprotocol.Identity{DeviceID: uuid.New(), TenantID: uuid.New(), StoreID: uuid.New()}
	now := time.Date(2026, 12, 1, 1, 0, 0, 0, time.UTC)
	p := bootstrap.Profile{Origin: "https://central.example", Identity: identity, Destination: &installprotocol.Destination{Protocol: installprotocol.PreflightProtocol, Identity: identity, NetworkName: "Synthetic network", StoreName: "Synthetic store", DeviceName: "Synthetic device", ERP: "linx_big", Timezone: "America/Sao_Paulo", SourceStore: 4, HotInterval: 5400, ServerTime: now, ExpiresAt: now.Add(time.Hour)}}
	root := filepath.Join(t.TempDir(), "worker-plan-root")
	s, e := bootstrap.Create(ctx, root, p)
	if e != nil {
		t.Fatal(e)
	}
	if s.Close() != nil {
		t.Fatal("close")
	}
	plan := serviceproof.Plan{Service: serviceproof.Updater, Executable: `C:\Program Files\CRMF\updater.exe`, StateRoot: root, ExecutableSHA256: strings.Repeat("a", 64)}
	raw, _ := json.Marshal(plan)
	file := filepath.Join(t.TempDir(), "public-plan.json")
	if e = os.WriteFile(file, raw, 0600); e != nil {
		t.Fatal(e)
	}
	var out bytes.Buffer
	if code := managedBootstrap(ctx, "bootstrap-plan-bind-updater", []string{"--state", root, "--plan", file}, &out); code != 0 {
		t.Fatal("real worker dispatcher bind failed", code)
	}
	var result bootstrap.Inspection
	if json.Unmarshal(out.Bytes(), &result) != nil || result.JourneyPlans == nil || result.Destination == nil || result.Destination.SourceStore != 4 || result.Destination.Identity != identity {
		t.Fatal("original public context missing from worker response")
	}
	out.Reset()
	if code := managedBootstrap(ctx, "bootstrap-status", []string{"--state", root}, &out); code != 0 {
		t.Fatal("reopen failed")
	}
	var reopened bootstrap.Inspection
	if json.Unmarshal(out.Bytes(), &reopened) != nil || reopened.JourneyPlans == nil {
		t.Fatal("reopen lost plan")
	}
	hash, _ := reopened.JourneyPlans.Updater.Digest()
	expected, _ := plan.Digest()
	if hash != expected {
		t.Fatal("wrong recovered target")
	}
	// No installed service/binary access, pairing, ERP or central request.
}
